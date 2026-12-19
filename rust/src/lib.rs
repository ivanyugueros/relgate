//! Relgate authorization over an immutable relationship snapshot.
mod blocks;
mod cache;
mod edges;
pub use cache::PolicyCache;
pub use pool::Request;
mod json;
pub mod pool;
mod schema;
use std::sync::{Arc, RwLock};

#[derive(Debug)]
pub struct RuleResult {
    pub id: String,
    pub permit: bool,
    pub matched: bool,
    pub conditions: Vec<bool>,
}
#[derive(Debug)]
pub struct Explanation {
    pub decision: Decision,
    pub rules: Vec<RuleResult>,
}

/// Readers pin a complete snapshot while writers validate a new version.
pub struct Store(RwLock<Arc<Engine>>);
impl Store {
    pub fn new(e: Engine) -> Self {
        Self(RwLock::new(Arc::new(e)))
    }
    pub fn snapshot(&self) -> Arc<Engine> {
        self.0.read().unwrap().clone()
    }
    pub fn replace(&self, e: Engine) {
        *self.0.write().unwrap() = Arc::new(e)
    }
    pub fn update(&self, remove: &str, add: &str) -> Result<(), String> {
        loop {
            let old = self.snapshot();
            let next = old.with_updates(remove, add)?;
            let mut current = self.0.write().unwrap();
            if Arc::ptr_eq(&current, &old) {
                *current = Arc::new(next);
                return Ok(());
            }
        }
    }
}
use std::collections::VecDeque;
use std::collections::{HashMap, HashSet};

#[derive(Debug, PartialEq, Eq)]
pub struct Decision {
    pub allowed: bool,
    pub permits: Vec<String>,
    pub forbids: Vec<String>,
    pub error: Option<String>,
}
#[derive(Default)]
struct Plan {
    derives: HashMap<EdgeKey, Vec<(String, Option<String>)>>,
    scope: Scope,
    // Block programs bind one shared relationship graph. Each typed pair
    // selects its field declarations and rule index before evaluating it.
    pairs: HashMap<EdgeKey, Scope>,
    limit: Option<usize>,
    plans: HashMap<EdgeKey, usize>,
}

#[derive(Default)]
struct Scope {
    rules: Vec<Rule>,
    index: HashMap<EdgeKey, Vec<usize>>,
    model: schema::Schema,
}
impl Scope {
    fn insert(&mut self, rule: Rule) {
        self.index
            .entry((rule.action.clone(), rule.kind.clone()))
            .or_default()
            .push(self.rules.len());
        self.rules.push(rule);
    }
}

/// Reusable compiled policy without grants, prepared memberships or decisions.
#[derive(Clone)]
pub struct Policy(Arc<Plan>);

#[derive(Default, Clone)]
pub struct Engine {
    plan: Arc<Plan>,
    edges: edges::Edges,
    prepared: Arc<HashMap<EdgeKey, Arc<Closure>>>,
    dependents: Arc<HashMap<EdgeKey, Vec<EdgeKey>>>,
}
type EdgeKey = (String, String);
struct Closure {
    deps: HashSet<EdgeKey>,
    first: HashMap<String, usize>,
    miss: usize,
}
#[derive(Clone)]
struct Rule {
    permit: bool,
    id: String,
    action: String,
    kind: String,
    tests: Vec<Test>,
}
#[derive(Clone)]
enum Test {
    Role(Arc<HashSet<String>>),
    Boolean(String),
    Rel(String),
    Or,
    Compare(String, String, String),
}

fn atom(s: &str) -> bool {
    !s.is_empty()
        && s.bytes()
            .all(|c| c.is_ascii_alphanumeric() || b"_-".contains(&c))
}
fn entity(s: &str) -> bool {
    s.split_once(':').is_some_and(|(k, id)| atom(k) && atom(id))
}
fn field(s: &str) -> bool {
    matches!(s, "principal" | "resource")
        || s.split_once('.')
            .is_some_and(|(k, n)| matches!(k, "principal" | "resource" | "context") && atom(n))
}
fn lines(src: &str) -> impl Iterator<Item = (usize, Vec<&str>)> {
    src.split('\n')
        .enumerate()
        .map(|(i, l)| {
            (
                i + 1,
                l.split(|c| matches!(c, ' ' | '\t' | '\r'))
                    .filter(|s| !s.is_empty())
                    .collect::<Vec<_>>(),
            )
        })
        .filter(|(_, w)| !w.is_empty() && !w[0].starts_with("//"))
}
fn tests(mut w: &[&str], typed: bool) -> Option<Vec<Test>> {
    let mut out = vec![];
    while !w.is_empty() {
        if typed && !out.is_empty() && w[0] == "or" {
            out.push(Test::Or)
        } else if w[0] != if out.is_empty() { "when" } else { "and" } {
            return None;
        }
        match &w[1..] {
            ["rel", r, tail @ ..] if atom(r) => {
                out.push(Test::Rel(r.to_string()));
                w = tail
            }
            [a, op, b, tail @ ..]
                if field(a)
                    && (typed || matches!(*op, "==" | "!="))
                    && (atom(b)
                        || entity(b)
                        || field(b)
                        || typed && matches!(*op, "in" | "notin")) =>
            {
                out.push(Test::Compare(a.to_string(), op.to_string(), b.to_string()));
                w = tail
            }
            _ => return None,
        }
    }
    Some(out)
}
impl Policy {
    /// Compile and validate the static declarations, derivations and rules.
    pub fn compile(policy: &str) -> Result<Self, String> {
        if blocks::is_block(policy) {
            return blocks::compile(policy);
        }
        Self::compile_lines(policy)
    }

    fn compile_lines(policy: &str) -> Result<Self, String> {
        let mut e = Plan::default();
        let mut ids = HashSet::new();
        let mut body = false;
        for (i, w) in lines(policy) {
            let err = format!("invalid policy line {i}");
            if !body {
                match w.as_slice() {
                    ["prepare", obj, rel, n] if entity(obj) && atom(rel) => {
                        let cap = n
                            .parse::<usize>()
                            .ok()
                            .filter(|v| (1..=1_000_000).contains(v) && v.to_string() == *n)
                            .ok_or_else(|| err.clone())?;
                        if e.plans
                            .insert((obj.to_string(), rel.to_string()), cap)
                            .is_some()
                        {
                            return Err(err);
                        }
                        continue;
                    }
                    ["limit", n] if e.limit.is_none() => {
                        e.limit = n
                            .parse::<usize>()
                            .ok()
                            .filter(|v| (1..=1_000_000_000).contains(v) && v.to_string() == *n);
                        if e.limit.is_none() {
                            return Err(err);
                        }
                        continue;
                    }
                    ["schema" | "tenant" | "relation" | "computed" | "field", ..] => {
                        if !e.scope.model.declare(&w) {
                            return Err(err);
                        }
                        continue;
                    }
                    _ => {}
                }
            }
            body = true;
            match w.as_slice() {
                ["derive", kind, r, target] | ["derive", kind, r, target, "from", _]
                    if w.iter().all(|s| atom(s)) && e.scope.model.derivation(&w) =>
                {
                    e.derives
                        .entry((kind.to_string(), r.to_string()))
                        .or_default()
                        .push((target.to_string(), w.get(5).map(|p| p.to_string())));
                }
                [effect, id, action, kind, tail @ ..]
                    if matches!(*effect, "permit" | "forbid")
                        && atom(id)
                        && ids.insert(*id)
                        && [action, kind].iter().all(|s| **s == "*" || atom(s)) =>
                {
                    let rule = Rule {
                        permit: *effect == "permit",
                        id: id.to_string(),
                        action: action.to_string(),
                        kind: kind.to_string(),
                        tests: tests(tail, e.scope.model.typed()).ok_or_else(|| err.clone())?,
                    };
                    if !e.scope.model.rule(&rule) {
                        return Err(err);
                    }
                    e.scope.insert(rule)
                }
                _ => return Err(err),
            }
        }
        if !e.scope.model.graph(|k| e.derives.contains_key(k)) {
            return Err("invalid schema".into());
        }
        if e.plans
            .keys()
            .any(|(obj, rel)| !e.scope.model.preparable(obj, rel))
        {
            return Err("invalid preparation".into());
        }
        Ok(Self(Arc::new(e)))
    }

    /// Build a fresh immutable snapshot, preparing declared indexes on its grants.
    pub fn bind(&self, tuples: &str) -> Result<Engine, String> {
        let mut e = Engine {
            plan: Arc::clone(&self.0),
            edges: edges::Edges::default(),
            prepared: Arc::default(),
            dependents: Arc::default(),
        };
        e.apply(tuples, false, None)?;
        e.prepare(None);
        Ok(e)
    }
}

impl Engine {
    pub fn compile(policy: &str, tuples: &str) -> Result<Self, String> {
        Policy::compile(policy)?.bind(tuples)
    }

    pub fn with_updates(&self, remove: &str, add: &str) -> Result<Self, String> {
        let mut next = self.clone();
        let mut touched = HashSet::new();
        next.apply(remove, true, Some(&mut touched))?;
        next.apply(add, false, Some(&mut touched))?;
        let mut dirty = HashSet::new();
        for k in touched {
            if let Some(roots) = self.dependents.get(&k) {
                if self.edges.get(&k) != next.edges.get(&k) {
                    dirty.extend(roots.iter().cloned());
                }
            }
        }
        if !dirty.is_empty() {
            next.prepare(Some(&dirty));
        }
        Ok(next)
    }
    fn apply(
        &mut self,
        tuples: &str,
        remove: bool,
        mut touched: Option<&mut HashSet<EdgeKey>>,
    ) -> Result<(), String> {
        for (i, w) in lines(tuples) {
            if w.len() != 3
                || !entity(w[2])
                || !self.plan.scope.model.tuple(&w)
                || !atom(w[1])
                || !(entity(w[0])
                    || w[0]
                        .split_once('#')
                        .is_some_and(|(s, r)| entity(s) && atom(r)))
            {
                return Err(format!("invalid tuple line {i}"));
            }
            let key = (w[2].into(), w[1].into());
            if let Some(ref mut keys) = touched {
                keys.insert(key.clone());
            }
            let bucket = self.edges.edit(&key);
            if remove {
                if let Some(list) = bucket.get_mut(&key) {
                    Arc::make_mut(list).retain(|v| v != w[0]);
                    if list.is_empty() {
                        bucket.remove(&key);
                    }
                }
            } else {
                let list = Arc::make_mut(bucket.entry(key).or_default());
                if touched.is_none() || !list.iter().any(|v| v == w[0]) {
                    list.push(w[0].into())
                }
            }
        }
        Ok(())
    }
    fn prepare(&mut self, dirty: Option<&HashSet<EdgeKey>>) {
        if self.plan.plans.is_empty() {
            return;
        }
        let mut table = (*self.prepared).clone();
        let mut reverse = (*self.dependents).clone();
        if let Some(dirty) = dirty {
            reverse.retain(|_, roots| {
                roots.retain(|k| !dirty.contains(k));
                !roots.is_empty()
            });
        }
        for (key, &cap) in &self.plan.plans {
            if dirty.is_some_and(|set| !set.contains(key)) {
                continue;
            }
            table.remove(key);
            let mut remaining = cap;
            let mut c = Closure {
                deps: HashSet::new(),
                first: HashMap::new(),
                miss: cap,
            };
            let complete = self
                .walk("", &key.1, &key.0, &mut remaining, Some(&mut c))
                .is_some();
            for dep in std::mem::take(&mut c.deps) {
                reverse.entry(dep).or_default().push(key.clone());
            }
            if complete {
                c.miss -= remaining;
                table.insert(key.clone(), Arc::new(c));
            }
        }
        self.prepared = Arc::new(table);
        self.dependents = Arc::new(reverse);
    }
    fn related(&self, p: &str, r: &str, obj: &str, remaining: &mut usize) -> Option<bool> {
        if !self.prepared.is_empty() {
            if let Some(c) = self.prepared.get(&(obj.into(), r.into())) {
                let first = c.first.get(p);
                *remaining = remaining.checked_sub(*first.unwrap_or(&c.miss))?;
                return Some(first.is_some());
            }
        }
        self.walk(p, r, obj, remaining, None)
    }
    fn walk(
        &self,
        p: &str,
        r: &str,
        obj: &str,
        remaining: &mut usize,
        mut collect: Option<&mut Closure>,
    ) -> Option<bool> {
        let mut pending = VecDeque::from([(obj.to_owned(), r.to_owned())]);
        let mut seen = HashSet::new();
        while let Some(key) = pending.pop_front() {
            if !seen.insert(key.clone()) {
                continue;
            }
            if let Some(ref mut c) = collect {
                c.deps.insert(key.clone());
            }
            for subject in self.edges.get(&key).into_iter().flat_map(|v| v.iter()) {
                *remaining = remaining.checked_sub(1)?;
                if subject == p {
                    return Some(true);
                }
                if let Some((o, rel)) = subject.split_once('#') {
                    pending.push_back((o.into(), rel.into()))
                } else if let Some(ref mut c) = collect {
                    c.first
                        .entry(subject.clone())
                        .or_insert(c.miss - *remaining);
                }
            }
            let kind = key.0.split_once(':').unwrap().0;
            for (target, parent) in self
                .plan
                .derives
                .get(&(kind.into(), key.1))
                .into_iter()
                .flatten()
            {
                *remaining = remaining.checked_sub(1)?;
                if let Some(link) = parent {
                    if let Some(ref mut c) = collect {
                        c.deps.insert((key.0.clone(), link.clone()));
                    }
                    for o in self
                        .edges
                        .get(&(key.0.clone(), link.clone()))
                        .into_iter()
                        .flat_map(|v| v.iter())
                    {
                        *remaining = remaining.checked_sub(1)?;
                        if !o.contains('#') {
                            pending.push_back((o.clone(), target.clone()))
                        }
                    }
                } else {
                    pending.push_back((key.0.clone(), target.clone()))
                }
            }
        }
        Some(false)
    }
    /// Evaluate a request on this snapshot, using the same semantics as check.
    pub fn evaluate(&self, request: &Request) -> Decision {
        self.check(
            &request.principal,
            &request.action,
            &request.resource,
            &request.attrs,
        )
    }

    /// Return one decision per request, in input order. Each check has an
    /// independent evaluation budget and errors do not stop the batch.
    pub fn evaluate_batch(&self, requests: &[Request]) -> Vec<Decision> {
        requests
            .iter()
            .map(|request| self.evaluate(request))
            .collect()
    }

    pub fn check(
        &self,
        principal: &str,
        action: &str,
        resource: &str,
        attrs: &HashMap<String, String>,
    ) -> Decision {
        self.evaluate_inner(principal, action, resource, attrs, None)
    }
    pub fn explain(
        &self,
        p: &str,
        a: &str,
        r: &str,
        attrs: &HashMap<String, String>,
    ) -> Explanation {
        let mut rules = vec![];
        let decision = self.evaluate_inner(p, a, r, attrs, Some(&mut rules));
        Explanation { decision, rules }
    }
    fn evaluate_inner(
        &self,
        principal: &str,
        action: &str,
        resource: &str,
        attrs: &HashMap<String, String>,
        mut trace: Option<&mut Vec<RuleResult>>,
    ) -> Decision {
        let mut d = Decision {
            allowed: false,
            permits: vec![],
            forbids: vec![],
            error: None,
        };
        if !entity(principal) || !entity(resource) || !atom(action) {
            d.error = Some("invalid request".into());
            return d;
        }
        let kind = resource.split_once(':').unwrap().0;
        let scope = if self.plan.pairs.is_empty() {
            &self.plan.scope
        } else {
            let pair = (
                principal.split_once(':').unwrap().0.to_owned(),
                kind.to_owned(),
            );
            let Some(scope) = self.plan.pairs.get(&pair) else {
                d.error = Some("invalid request".into());
                return d;
            };
            scope
        };
        d.error = scope.model.request(principal, action, resource, attrs);
        if d.error.is_some() {
            return d;
        }
        let exhausted = || Decision {
            allowed: false,
            permits: vec![],
            forbids: vec![],
            error: Some("evaluation limit".into()),
        };
        let mut remaining = self.plan.limit.unwrap_or(usize::MAX);
        let value = |s: &String| match s.as_str() {
            "principal" => Some(principal.to_owned()),
            "resource" => Some(resource.to_owned()),
            _ if field(s) => attrs.get(s).cloned(),
            _ => Some(s.clone()),
        };
        let mut cache = HashMap::new();
        let mut candidates = Vec::new();
        for (a, k) in [(action, kind), (action, "*"), ("*", kind), ("*", "*")] {
            if let Some(indices) = scope.index.get(&(a.into(), k.into())) {
                if candidates.len() + indices.len() > remaining {
                    return exhausted();
                }
                candidates.extend_from_slice(indices);
            }
        }
        candidates.sort_unstable();
        for idx in candidates {
            if remaining == 0 {
                return exhausted();
            }
            remaining -= 1;
            let rule = &scope.rules[idx];
            let mut matched = true;
            let mut any = false;
            let mut conditions = vec![];
            for t in &rule.tests {
                if remaining == 0 {
                    return exhausted();
                }
                remaining -= 1;
                if matches!(t, Test::Or) {
                    any |= matched;
                    matched = true;
                    continue;
                }
                let pass = match t {
                    Test::Or => unreachable!(),
                    Test::Boolean(name) => match attrs.get(name) {
                        Some(value) => value == "true",
                        None => {
                            d.error = Some("missing attribute".into());
                            false
                        }
                    },
                    Test::Role(roles) => attrs
                        .get("principal.role")
                        .is_some_and(|role| roles.contains(role)),
                    Test::Rel(r) => match *cache
                        .entry(r)
                        .or_insert_with(|| self.related(principal, r, resource, &mut remaining))
                    {
                        Some(v) => v,
                        None => return exhausted(),
                    },
                    Test::Compare(a, op, b) => match (
                        value(a),
                        if matches!(op.as_str(), "in" | "notin") {
                            Some(b.clone())
                        } else {
                            value(b)
                        },
                    ) {
                        (Some(x), Some(y)) => {
                            if !self.plan.pairs.is_empty() && scope.model.is_decimal(a) {
                                blocks::compare_decimal(&x, op, &y)
                            } else {
                                schema::compare(&x, op, &y)
                            }
                        }
                        _ => {
                            d.error = Some("missing attribute".into());
                            false
                        }
                    },
                };
                if trace.is_some() {
                    conditions.push(pass)
                }
                matched &= pass;
            }
            matched |= any;
            if let Some(ref mut out) = trace {
                out.push(RuleResult {
                    id: rule.id.clone(),
                    permit: rule.permit,
                    matched,
                    conditions,
                })
            }
            if matched {
                if rule.permit {
                    &mut d.permits
                } else {
                    &mut d.forbids
                }
                .push(rule.id.clone())
            }
        }
        d.allowed = d.error.is_none() && !d.permits.is_empty() && d.forbids.is_empty();
        d
    }
}
