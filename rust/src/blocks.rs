//! Parser for named block schemas. The typed plan and evaluation path are
//! shared with the line syntax, including explanation and update behavior.
use super::*;

type Result<T> = std::result::Result<T, String>;

struct Parser<'s> {
    tokens: VecDeque<(usize, &'s str)>,
    end: usize,
}

impl<'s> Parser<'s> {
    fn new(source: &'s str) -> Result<Self> {
        let mut tokens = VecDeque::new();
        let mut end = 1;
        for (i, line) in source.split('\n').enumerate() {
            end = i + 1;
            let mut rest = line.split_once("//").map_or(line, |(s, _)| s);
            while !rest.is_empty() {
                rest = rest.trim_start_matches([' ', '\r', '\t']);
                if rest.is_empty() {
                    break;
                }
                let n = token_len(rest);
                if n == 0 {
                    return Err(format!("invalid character on line {end}"));
                }
                tokens.push_back((end, &rest[..n]));
                rest = &rest[n..];
            }
        }
        Ok(Self { tokens, end })
    }

    fn line(&self) -> usize {
        self.tokens.front().map_or(self.end, |token| token.0)
    }
    fn error(&self, message: &str) -> String {
        format!("line {}: {message}", self.line())
    }
    fn peek(&self) -> &'s str {
        self.tokens.front().map_or("", |token| token.1)
    }
    fn eat(&mut self, word: &str) -> bool {
        if self.peek() != word {
            return false;
        }
        self.tokens.pop_front();
        true
    }
    fn expect(&mut self, word: &str) -> Result<()> {
        self.eat(word)
            .then_some(())
            .ok_or_else(|| self.error(&format!("expected '{word}'")))
    }
    fn take(&mut self) -> Result<&'s str> {
        self.tokens
            .pop_front()
            .map(|t| t.1)
            .ok_or_else(|| self.error("unexpected end of policy"))
    }
    fn name(&mut self) -> Result<String> {
        if !atom(self.peek()) {
            return Err(self.error("expected a name"));
        }
        Ok(self.take()?.to_owned())
    }
    fn scope(&mut self) -> Result<String> {
        if self.eat("*") {
            Ok("*".into())
        } else {
            self.name()
        }
    }
}

// A legacy line can have a comment containing braces. Only the initial
// schema declaration selects the block parser.
pub(super) fn is_block(source: &str) -> bool {
    if !source.contains('{') {
        return false;
    }
    let mut parts = source
        .split('\n')
        .map(|l| l.split_once("//").map_or(l, |(s, _)| s))
        .flat_map(str::split_ascii_whitespace);
    if parts.next() != Some("schema") {
        return false;
    }
    parts.next().is_some_and(|v| v.contains('{'))
        || parts.next().is_some_and(|v| v.starts_with('{'))
}

fn token_len(rest: &str) -> usize {
    let bytes = rest.as_bytes();
    match bytes.first() {
        Some(b'{' | b'}' | b'[' | b']' | b'|' | b':' | b',' | b'.' | b'*') => 1,
        Some(b'<' | b'>' | b'!' | b'=') if bytes.get(1) == Some(&b'=') => 2,
        Some(b'<' | b'>') => 1,
        _ => bytes
            .iter()
            .take_while(|c| c.is_ascii_alphanumeric() || b"_-".contains(c))
            .count(),
    }
}

// Convert to millionths using an extra-wide accumulator to include i64::MIN.
pub(super) fn decimal(s: &str) -> Option<i64> {
    let (sign, n) = s.strip_prefix('-').map_or((1, s), |v| (-1, v));
    let (whole, frac) = match n.split_once('.') {
        Some((a, b)) if (1..=6).contains(&b.len()) => (a, b),
        Some(_) => return None,
        None => (n, ""),
    };
    if (whole.starts_with('0') && whole.len() > 1)
        || !whole
            .bytes()
            .chain(frac.bytes())
            .all(|v| v.is_ascii_digit())
    {
        return None;
    }
    let mut millionths = i128::from(whole.parse::<i64>().ok()?) * 1_000_000;
    if !frac.is_empty() {
        millionths += frac.parse::<i128>().ok()? * 10i128.pow((6 - frac.len()) as u32);
    }
    (millionths * sign).try_into().ok()
}

pub(super) fn compare_decimal(a: &str, op: &str, b: &str) -> bool {
    let (Some(a), Some(b)) = (decimal(a), decimal(b)) else {
        return false;
    };
    match op {
        "==" => a == b,
        "!=" => a != b,
        "<" => a < b,
        "<=" => a <= b,
        ">" => a > b,
        ">=" => a >= b,
        _ => false,
    }
}

type Fields = HashMap<String, String>;

#[derive(Default)]
struct Resource {
    fields: Fields,
    actions: HashSet<String>,
}

struct Role {
    name: String,
    parent: Option<String>,
    grants: Vec<EdgeKey>,
}

struct PolicyRule {
    line: usize,
    principal: String,
    rule: Rule,
}

#[derive(Default)]
struct Program {
    principals: HashMap<String, Fields>,
    resources: HashMap<String, Resource>,
    actions: HashMap<String, HashSet<String>>,
    context: Option<Fields>,
    permissions: Vec<EdgeKey>,
    relations: Vec<(String, String, Vec<String>)>,
    derives: Vec<Vec<String>>,
    roles: Vec<Role>,
    policies: Vec<PolicyRule>,
    plan: Plan,
    tenant: Option<String>,
}

fn ty(s: &str) -> Option<&'static str> {
    Some(match s {
        "Integer" => "int",
        "Boolean" => "bool",
        "String" => "string",
        "DateTime" => "time",
        "Decimal" => "decimal",
        _ => return None,
    })
}

impl Parser<'_> {
    fn field(&mut self, fields: &mut Fields) -> Result<()> {
        let name = self.name()?;
        self.expect(":")?;
        let t = ty(self.peek()).ok_or_else(|| self.error("unknown field type"))?;
        if name == "__role" || fields.insert(name, t.to_owned()).is_some() {
            return Err(self.error("duplicate or reserved field"));
        }
        self.take()?;
        Ok(())
    }
    fn entity_type(&mut self, program: &mut Program, principal: bool) -> Result<()> {
        let name = self.name()?;
        if program.principals.contains_key(&name) || program.resources.contains_key(&name) {
            return Err(self.error("duplicate entity type"));
        }
        let mut data = Resource::default();
        let mut sections = HashSet::new();
        self.expect("{")?;
        while !self.eat("}") {
            let section = self.peek();
            if principal
                || !matches!(section, "permissions" | "computed" | "relations")
                || self.tokens.get(1).is_some_and(|t| t.1 == ":")
            {
                self.field(&mut data.fields)?;
                continue;
            }
            if !sections.insert(section) {
                return Err(self.error("duplicate resource section"));
            }
            self.take()?;
            self.expect("{")?;
            while !self.eat("}") {
                let relation = self.name()?;
                let mut subjects = vec![];
                if section == "relations" {
                    self.expect(":")?;
                    loop {
                        let mut subject = self.name()?;
                        if self.eat(".") {
                            subject.push('#');
                            subject.push_str(&self.name()?);
                        }
                        subjects.push(subject);
                        if !self.eat("|") {
                            break;
                        }
                    }
                } else if section == "permissions" {
                    self.expect(":")?;
                    program.permissions.push((name.clone(), relation.clone()));
                    data.actions.insert(relation.clone());
                    loop {
                        let first = self.name()?;
                        let mut row = vec!["derive".into(), name.clone(), relation.clone()];
                        if self.eat(".") {
                            row.extend([self.name()?, "from".into(), first]);
                        } else {
                            row.push(first);
                        }
                        program.derives.push(row);
                        if self.tokens.get(1).is_some_and(|t| t.1 == ":") || !self.eat("or") {
                            break;
                        }
                    }
                }
                program.relations.push((name.clone(), relation, subjects));
            }
        }
        if principal {
            program.principals.insert(name, data.fields);
        } else {
            program.resources.insert(name, data);
        }
        Ok(())
    }
    fn positive(&mut self, max: usize) -> Result<usize> {
        let s = self.take()?;
        s.parse::<usize>()
            .ok()
            .filter(|v| (1..=max).contains(v) && v.to_string() == s)
            .ok_or_else(|| self.error("invalid positive limit"))
    }
    fn schema(&mut self) -> Result<Program> {
        let mut p = Program::default();
        self.expect("schema")?;
        self.name()?;
        self.expect("{")?;
        while !self.eat("}") {
            match self.take()? {
                "principal" => self.entity_type(&mut p, true)?,
                "resource" => self.entity_type(&mut p, false)?,
                "actions" => {
                    let r = self.name()?;
                    self.expect("{")?;
                    let mut actions = HashSet::new();
                    while !self.eat("}") {
                        if !actions.insert(self.name()?) {
                            return Err(self.error("duplicate action"));
                        }
                    }
                    if actions.is_empty() || p.actions.insert(r, actions).is_some() {
                        return Err(self.error("empty or duplicate actions block"));
                    }
                }
                "context" if p.context.is_none() => {
                    let mut fields = Fields::new();
                    self.expect("{")?;
                    while !self.eat("}") {
                        self.field(&mut fields)?;
                    }
                    p.context = Some(fields);
                }
                "derive" => {
                    let mut row = vec!["derive".into(), self.name()?, self.name()?, self.name()?];
                    if self.eat("from") {
                        row.extend(["from".into(), self.name()?]);
                    }
                    p.derives.push(row);
                }
                "limit" if p.plan.limit.is_none() => {
                    p.plan.limit = Some(self.positive(1_000_000_000)?)
                }
                "tenant" if p.tenant.is_none() => p.tenant = Some(self.name()?),
                "prepare" => {
                    let kind = self.name()?;
                    self.expect(":")?;
                    let obj = format!("{kind}:{}", self.name()?);
                    let relation = self.name()?;
                    if p.plan
                        .plans
                        .insert((obj, relation), self.positive(1_000_000)?)
                        .is_some()
                    {
                        return Err(self.error("duplicate preparation"));
                    }
                }
                _ => return Err(self.error("unexpected or repeated declaration")),
            }
        }
        Ok(p)
    }
    fn list(&mut self, entities: bool) -> Result<Vec<String>> {
        self.expect("[")?;
        let mut values = vec![];
        loop {
            let mut item = self.name()?;
            if entities && self.eat(":") {
                item.push(':');
                item.push_str(&self.name()?);
            }
            values.push(item);
            if !self.eat(",") {
                break;
            }
        }
        self.expect("]")?;
        Ok(values)
    }
    fn role(&mut self) -> Result<Role> {
        let name = self.name()?;
        self.expect("{")?;
        let parent = if self.eat("inherits") {
            Some(self.name()?)
        } else {
            None
        };
        let mut grants = vec![];
        if self.eat("permissions") {
            self.expect("{")?;
            while !self.eat("}") {
                let resource = self.name()?;
                self.expect(":")?;
                for action in self.list(false)? {
                    grants.push((resource.clone(), action));
                }
            }
        }
        self.expect("}")?;
        Ok(Role {
            name,
            parent,
            grants,
        })
    }
    fn operand(&mut self) -> Result<String> {
        let mut value = self.name()?;
        if self.eat(".") {
            value.push('.');
            value.push_str(&self.name()?);
        } else if self.eat(":") {
            value.push(':');
            value.push_str(&self.name()?);
        }
        Ok(value)
    }
    fn condition(&mut self) -> Result<Test> {
        let left = self.operand()?;
        if !field(&left) {
            return Err(self.error("expected a field"));
        }
        let op = self.peek();
        let right = match op {
            "in" if left == "principal"
                && self.tokens.get(1).is_some_and(|t| t.1 == "resource") =>
            {
                self.take()?;
                self.expect("resource")?;
                self.expect(".")?;
                return Ok(Test::Rel(self.name()?));
            }
            "in" | "notin" => {
                self.take()?;
                self.list(true)?.join(",")
            }
            "==" | "!=" | "<" | "<=" | ">" | ">=" => {
                self.take()?;
                self.operand()?
            }
            _ => return Ok(Test::Boolean(left)),
        };
        Ok(Test::Compare(left, op.into(), right))
    }
    fn policy(&mut self) -> Result<PolicyRule> {
        let line = self.line();
        let id = self.name()?;
        if id.starts_with("perm_") || id.starts_with("role_") {
            return Err(self.error("reserved policy prefix"));
        }
        self.expect("{")?;
        let permit = match self.take()? {
            "permit" => true,
            "forbid" => false,
            _ => return Err(self.error("expected permit or forbid")),
        };
        let principal = self.scope()?;
        self.expect("to")?;
        let action = self.scope()?;
        self.expect("on")?;
        let kind = self.scope()?;
        let mut tests = vec![];
        if self.eat("when") {
            self.expect("{")?;
            loop {
                tests.push(self.condition()?);
                if self.eat("or") {
                    tests.push(Test::Or);
                } else if !self.eat("and") {
                    break;
                }
            }
            self.expect("}")?;
        }
        self.expect("}")?;
        Ok(PolicyRule {
            line,
            principal,
            rule: Rule {
                permit,
                id,
                action,
                kind,
                tests,
            },
        })
    }
}

impl Program {
    fn build_graph(&mut self) -> Result<()> {
        for (resource, actions) in self.actions.drain() {
            self.resources
                .get_mut(&resource)
                .ok_or_else(|| format!("unknown resource {resource}"))?
                .actions
                .extend(actions);
        }
        let count = self
            .resources
            .values()
            .filter(|r| !r.actions.is_empty())
            .count();
        if !(1..=256).contains(&self.principals.len().saturating_mul(count)) {
            return Err("expected 1 to 256 principal/resource pairs".into());
        }
        let graph = &mut self.plan.scope.model;
        *graph = schema::Schema::graph_only(self.tenant.take().unwrap_or_default());
        for (resource, name, subjects) in &self.relations {
            let mut declaration = vec![
                if subjects.is_empty() {
                    "computed"
                } else {
                    "relation"
                },
                resource,
                name,
            ];
            for subject in subjects {
                let entity = subject.split('#').next().unwrap();
                if !self.resources.contains_key(entity) && !self.principals.contains_key(entity) {
                    return Err(format!("unknown subject type {entity}"));
                }
                declaration.push(subject);
            }
            if !graph.declare(&declaration) {
                return Err(format!("invalid relation {resource}.{name}"));
            }
        }
        for row in &self.derives {
            if !graph.derivation(&row.iter().map(String::as_str).collect::<Vec<_>>()) {
                return Err(format!("invalid derivation for {}.{}", row[1], row[2]));
            }
            self.plan
                .derives
                .entry((row[1].clone(), row[2].clone()))
                .or_default()
                .push((row[3].clone(), row.get(5).cloned()));
        }
        if !graph.graph(|k| self.plan.derives.contains_key(k)) {
            return Err("invalid relation graph".into());
        }
        for (obj, rel) in self.plan.plans.keys() {
            let resource = obj.split_once(':').unwrap().0;
            if !self
                .resources
                .get(resource)
                .is_some_and(|r| !r.actions.is_empty())
                || !graph.has_relation(resource, rel)
            {
                return Err(format!("invalid preparation {obj} {rel}"));
            }
        }
        for (principal, fields) in &self.principals {
            for (resource, r) in &self.resources {
                if r.actions.is_empty() {
                    continue;
                }
                let mut model = graph.pair(principal, resource, &r.actions);
                model.add_fields("principal", fields);
                model.add_fields("resource", &r.fields);
                if let Some(c) = &self.context {
                    model.add_fields("context", c);
                }
                self.plan.pairs.insert(
                    (principal.clone(), resource.clone()),
                    Scope {
                        model,
                        ..Scope::default()
                    },
                );
            }
        }
        Ok(())
    }

    fn role_rules(&self) -> Result<Vec<Rule>> {
        let mut ancestors = HashMap::new();
        for role in &self.roles {
            if ancestors.insert(&role.name, role.parent.as_ref()).is_some() {
                return Err(format!("duplicate role {}", role.name));
            }
        }
        let mut descendants: HashMap<&String, HashSet<String>> = HashMap::new();
        for role in &self.roles {
            let mut next = Some(&role.name);
            while let Some(name) = next {
                if !descendants
                    .entry(name)
                    .or_default()
                    .insert(role.name.clone())
                {
                    return Err(format!("cycle through role {name}"));
                }
                next = *ancestors
                    .get(name)
                    .ok_or_else(|| format!("unknown role {name}"))?;
            }
        }
        let mut rules = vec![];
        for role in &self.roles {
            let members = Arc::new(descendants.remove(&role.name).unwrap());
            for (resource, action) in &role.grants {
                if !self
                    .resources
                    .get(resource)
                    .is_some_and(|r| r.actions.contains(action))
                {
                    return Err(format!("unknown role permission {resource}.{action}"));
                }
                rules.push(Rule {
                    permit: true,
                    id: format!("role_{}_{resource}_{action}", role.name),
                    kind: resource.clone(),
                    action: action.clone(),
                    tests: vec![Test::Role(members.clone())],
                });
            }
        }
        Ok(rules)
    }

    fn finish(mut self) -> Result<Policy> {
        self.build_graph()?;
        let mut ids = HashSet::new();
        let restricted = self.principals.values().any(|f| f.contains_key("role"));
        if !self.roles.is_empty()
            && self
                .principals
                .values()
                .any(|f| f.get("role").is_some_and(|t| t != "string"))
        {
            return Err("principal.role must be String".into());
        }
        let mut generated = vec![];
        for (resource, name) in &self.permissions {
            generated.push(Rule {
                permit: true,
                id: format!("perm_{resource}_{name}"),
                action: name.clone(),
                kind: resource.clone(),
                tests: vec![Test::Rel(name.clone())],
            });
        }
        generated.extend(self.role_rules()?);
        for rule in generated {
            if !ids.insert(rule.id.clone()) {
                return Err(format!("duplicate permission {}", rule.id));
            }
            for ((p, r), scope) in &mut self.plan.pairs {
                if r == &rule.kind
                    && !(restricted
                        && rule.id.starts_with("role_")
                        && !self.principals[p].contains_key("role"))
                {
                    scope.insert(rule.clone());
                }
            }
        }
        for PolicyRule {
            line,
            principal,
            rule,
        } in self.policies
        {
            if !ids.insert(rule.id.clone()) {
                return Err(format!("line {line}: duplicate policy {}", rule.id));
            }
            let mut matched = false;
            for ((p, r), scope) in &mut self.plan.pairs {
                if principal != "*" && p != &principal
                    || rule.kind != "*" && r != &rule.kind
                    || rule.action != "*" && !self.resources[r].actions.contains(&rule.action)
                {
                    continue;
                }
                matched = true;
                if !scope.model.rule(&rule) {
                    return Err(format!(
                        "line {line}: invalid conditions for {} ({p}, {r})",
                        rule.id
                    ));
                }
                scope.insert(rule.clone());
            }
            if !matched {
                return Err(format!("line {line}: unknown policy scope for {}", rule.id));
            }
        }
        Ok(Policy(Arc::new(self.plan)))
    }
}

pub(super) fn compile(source: &str) -> Result<Policy> {
    compile_parser(Parser::new(source)?)
}

// Use exactly the same lexeme boundaries in JSON v3 and in source text.
// Keep each token intact so a malformed value cannot become two tokens.
pub(super) fn compile_tokens<'s>(words: impl Iterator<Item = &'s str>) -> Result<Policy> {
    let mut tokens = VecDeque::new();
    for (i, word) in words.enumerate() {
        if word.is_empty() || token_len(word) != word.len() {
            return Err(format!("invalid snapshot token at index {i}"));
        }
        tokens.push_back((1, word));
    }
    compile_parser(Parser { tokens, end: 1 })
}

fn compile_parser(mut parser: Parser<'_>) -> Result<Policy> {
    let mut p = parser.schema()?;
    while !parser.tokens.is_empty() {
        match parser.take()? {
            "role" => p.roles.push(parser.role()?),
            "policy" => p.policies.push(parser.policy()?),
            _ => return Err(parser.error("expected a role or policy")),
        }
    }
    p.finish()
}
