use super::*;

#[derive(Default, Clone)]
pub(super) struct Schema {
    principal: String,
    resource: String,
    actions: HashSet<String>,
    fields: HashMap<String, String>,
    tenant: String,
    relations: Arc<HashMap<EdgeKey, HashSet<String>>>,
}
fn kind(v: &str) -> &str {
    v.split(':').next().unwrap()
}
fn valid(t: &str, v: &str) -> bool {
    match t {
        "decimal" => blocks::decimal(v).is_some(),
        "bool" => matches!(v, "true" | "false"),
        "int" | "time" => v.parse::<i64>().is_ok_and(|n| n.to_string() == v),
        "string" | "" => true,
        _ => entity(v) && Some(kind(v)) == t.strip_prefix('@'),
    }
}
impl Schema {
    // A block plan validates tuples against all declared relations, while
    // request validation always uses one concrete principal/resource pair.
    pub fn graph_only(tenant: String) -> Self {
        Self {
            principal: "*".into(),
            resource: "*".into(),
            tenant,
            ..Self::default()
        }
    }

    pub fn pair(&self, principal: &str, resource: &str, actions: &HashSet<String>) -> Self {
        Self {
            principal: principal.to_owned(),
            resource: resource.to_owned(),
            actions: actions.clone(),
            relations: Arc::clone(&self.relations),
            tenant: self.tenant.clone(),
            ..Self::default()
        }
    }

    pub fn add_fields(&mut self, prefix: &str, fields: &HashMap<String, String>) {
        for (name, ty) in fields {
            self.fields.insert(format!("{prefix}.{name}"), ty.clone());
        }
    }

    pub fn is_decimal(&self, name: &str) -> bool {
        self.fields.get(name).is_some_and(|ty| ty == "decimal")
    }

    pub fn typed(&self) -> bool {
        !self.principal.is_empty()
    }
    pub fn declare(&mut self, w: &[&str]) -> bool {
        match w {
            ["schema", p, r, actions @ ..]
                if !self.typed() && !actions.is_empty() && w.iter().all(|v| atom(v)) =>
            {
                self.principal = p.to_string();
                self.resource = r.to_string();
                actions.iter().all(|v| self.actions.insert(v.to_string()))
            }
            _ if !self.typed() => false,
            ["tenant", name] if atom(name) && self.tenant.is_empty() => {
                self.tenant = name.to_string();
                true
            }
            ["field", name, t]
                if field(name)
                    && name.contains('.')
                    && matches!(*t, "int" | "time" | "bool" | "string") =>
            {
                self.fields
                    .insert(name.to_string(), t.to_string())
                    .is_none()
            }
            ["computed", k, r] if atom(k) && atom(r) => Arc::make_mut(&mut self.relations)
                .insert((k.to_string(), r.to_string()), HashSet::new())
                .is_none(),
            ["relation", k, r, types @ ..] if atom(k) && atom(r) && !types.is_empty() => {
                let mut set = HashSet::new();
                types.iter().all(|s| {
                    (atom(s) || s.split_once('#').is_some_and(|(a, b)| atom(a) && atom(b)))
                        && set.insert(s.to_string())
                }) && Arc::make_mut(&mut self.relations)
                    .insert((k.to_string(), r.to_string()), set)
                    .is_none()
            }
            _ => false,
        }
    }
    fn types(&self, k: &str, r: &str) -> Option<&HashSet<String>> {
        self.relations.get(&(k.into(), r.into()))
    }
    pub fn has_relation(&self, kind: &str, name: &str) -> bool {
        self.types(kind, name).is_some()
    }
    pub fn preparable(&self, obj: &str, r: &str) -> bool {
        !self.typed() || kind(obj) == self.resource && self.types(&self.resource, r).is_some()
    }
    pub fn graph(&self, has_derive: impl Fn(&(String, String)) -> bool) -> bool {
        if self
            .relations
            .iter()
            .any(|(k, types)| types.is_empty() && !has_derive(k))
        {
            return false;
        }
        self.relations.values().flatten().all(|s| {
            s.split_once('#')
                .is_none_or(|(t, r)| self.types(t, r).is_some())
        })
    }
    pub fn derivation(&self, w: &[&str]) -> bool {
        !self.typed()
            || self.types(w[1], w[2]).is_some()
                && if w.len() == 4 {
                    self.types(w[1], w[3]).is_some()
                } else {
                    self.types(w[1], w[5]).is_some_and(|parents| {
                        !parents.is_empty() && parents.iter().all(|p| self.types(p, w[3]).is_some())
                    })
                }
    }
    pub fn tuple(&self, w: &[&str]) -> bool {
        !self.typed()
            || self.types(kind(w[2]), w[1]).is_some_and(|set| {
                let subject = w[0].split_once('#').map_or_else(
                    || kind(w[0]).to_string(),
                    |(s, r)| format!("{}#{r}", kind(s)),
                );
                set.contains(&subject)
            })
    }
    fn typ(&self, f: &str) -> String {
        match f {
            "principal" => format!("@{}", self.principal),
            "resource" => format!("@{}", self.resource),
            _ => self.fields.get(f).cloned().unwrap_or_default(),
        }
    }
    pub fn rule(&self, r: &Rule) -> bool {
        if !self.typed() {
            return true;
        }
        (r.action == "*" || self.actions.contains(&r.action))
            && (r.kind == "*" || r.kind == self.resource)
            && r.tests.iter().all(|c| match c {
                Test::Or | Test::Role(_) => true,
                Test::Boolean(name) => self.typ(name) == "bool",
                Test::Rel(rel) => self.types(&self.resource, rel).is_some(),
                Test::Compare(a, op, b) => {
                    let t = self.typ(a);
                    if t.is_empty() {
                        return false;
                    }
                    match op.as_str() {
                        "in" | "notin" => {
                            t != "decimal"
                                && b.split(',').all(|v| (atom(v) || entity(v)) && valid(&t, v))
                        }
                        "==" | "!=" | "<" | "<=" | ">" | ">=" => {
                            (matches!(op.as_str(), "==" | "!=")
                                || matches!(t.as_str(), "int" | "time" | "decimal"))
                                && if field(b) {
                                    self.typ(b) == t
                                } else {
                                    (t == "decimal" || atom(b) || entity(b)) && valid(&t, b)
                                }
                        }
                        _ => false,
                    }
                }
            })
    }
    pub fn request(
        &self,
        p: &str,
        a: &str,
        r: &str,
        attrs: &HashMap<String, String>,
    ) -> Option<String> {
        if !self.typed() {
            return None;
        }
        if kind(p) != self.principal || kind(r) != self.resource || !self.actions.contains(a) {
            return Some("invalid request".into());
        }
        if !self.tenant.is_empty() {
            let x = attrs.get(&format!("principal.{}", self.tenant));
            if x.is_none_or(String::is_empty)
                || x != attrs.get(&format!("resource.{}", self.tenant))
            {
                return Some("tenant mismatch".into());
            }
        }
        if attrs
            .iter()
            .any(|(k, v)| self.fields.get(k).is_some_and(|t| !valid(t, v)))
        {
            return Some("invalid attribute".into());
        }
        None
    }
}
pub(super) fn compare(a: &str, op: &str, b: &str) -> bool {
    match op {
        "==" => a == b,
        "!=" => a != b,
        "in" | "notin" => b.split(',').any(|v| v == a) == (op == "in"),
        _ => {
            let (Ok(x), Ok(y)) = (a.parse::<i64>(), b.parse::<i64>()) else {
                return false;
            };
            match op {
                "<" => x < y,
                "<=" => x <= y,
                ">" => x > y,
                ">=" => x >= y,
                _ => false,
            }
        }
    }
}
