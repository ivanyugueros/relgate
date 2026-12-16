//! Relgate v1 authorization over an immutable relationship snapshot.
mod json;
use std::collections::{HashMap, HashSet};

#[derive(Debug, PartialEq, Eq)]
pub struct Decision {
    pub allowed: bool,
    pub permits: Vec<String>,
    pub forbids: Vec<String>,
    pub error: Option<String>,
}
#[derive(Default)]
pub struct Engine {
    edges: HashMap<(String, String), Vec<String>>,
    derives: HashMap<(String, String), Vec<(String, Option<String>)>>,
    rules: Vec<Rule>,
}
struct Rule {
    permit: bool,
    id: String,
    action: String,
    kind: String,
    tests: Vec<Test>,
}
enum Test {
    Rel(String),
    Compare(String, bool, String),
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
fn tests(mut w: &[&str]) -> Option<Vec<Test>> {
    let mut out = vec![];
    while !w.is_empty() {
        if w[0] != if out.is_empty() { "when" } else { "and" } {
            return None;
        }
        match &w[1..] {
            ["rel", r, tail @ ..] if atom(r) => {
                out.push(Test::Rel(r.to_string()));
                w = tail
            }
            [a, op, b, tail @ ..]
                if field(a) && matches!(*op, "==" | "!=") && (atom(b) || entity(b) || field(b)) =>
            {
                out.push(Test::Compare(a.to_string(), *op == "==", b.to_string()));
                w = tail
            }
            _ => return None,
        }
    }
    Some(out)
}
impl Engine {
    pub fn compile(policy: &str, tuples: &str) -> Result<Self, String> {
        let mut e = Engine::default();
        let mut ids = HashSet::new();
        for (i, w) in lines(policy) {
            let err = format!("invalid policy line {i}");
            match w.as_slice() {
                ["derive", kind, r, target] | ["derive", kind, r, target, "from", _]
                    if w.iter().all(|s| atom(s)) =>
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
                    e.rules.push(Rule {
                        permit: *effect == "permit",
                        id: id.to_string(),
                        action: action.to_string(),
                        kind: kind.to_string(),
                        tests: tests(tail).ok_or(err)?,
                    })
                }
                _ => return Err(err),
            }
        }
        for (i, w) in lines(tuples) {
            if w.len() != 3
                || !entity(w[2])
                || !atom(w[1])
                || !(entity(w[0])
                    || w[0]
                        .split_once('#')
                        .is_some_and(|(s, r)| entity(s) && atom(r)))
            {
                return Err(format!("invalid tuple line {i}"));
            }
            e.edges
                .entry((w[2].into(), w[1].into()))
                .or_default()
                .push(w[0].into());
        }
        Ok(e)
    }
    fn related(&self, p: &str, r: &str, obj: &str) -> bool {
        let mut pending = vec![(obj.to_owned(), r.to_owned())];
        let mut seen = HashSet::new();
        while let Some(key) = pending.pop() {
            if !seen.insert(key.clone()) {
                continue;
            }
            for subject in self.edges.get(&key).into_iter().flatten() {
                if subject == p {
                    return true;
                }
                if let Some((o, rel)) = subject.split_once('#') {
                    pending.push((o.into(), rel.into()))
                }
            }
            let kind = key.0.split_once(':').unwrap().0;
            for (target, parent) in self
                .derives
                .get(&(kind.into(), key.1))
                .into_iter()
                .flatten()
            {
                if let Some(link) = parent {
                    for o in self
                        .edges
                        .get(&(key.0.clone(), link.clone()))
                        .into_iter()
                        .flatten()
                    {
                        if !o.contains('#') {
                            pending.push((o.clone(), target.clone()))
                        }
                    }
                } else {
                    pending.push((key.0.clone(), target.clone()))
                }
            }
        }
        false
    }
    pub fn check(
        &self,
        principal: &str,
        action: &str,
        resource: &str,
        attrs: &HashMap<String, String>,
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
        let value = |s: &String| match s.as_str() {
            "principal" => Some(principal.to_owned()),
            "resource" => Some(resource.to_owned()),
            _ if s.contains('.') => attrs.get(s).cloned(),
            _ => Some(s.clone()),
        };
        let mut cache = HashMap::new();
        for rule in &self.rules {
            if rule.action != "*" && rule.action != action
                || rule.kind != "*" && rule.kind != resource.split_once(':').unwrap().0
            {
                continue;
            }
            let mut matched = true;
            for t in &rule.tests {
                matched &= match t {
                    Test::Rel(r) => *cache
                        .entry(r)
                        .or_insert_with(|| self.related(principal, r, resource)),
                    Test::Compare(a, eq, b) => match (value(a), value(b)) {
                        (Some(x), Some(y)) => (x == y) == *eq,
                        _ => {
                            d.error = Some("missing attribute".into());
                            false
                        }
                    },
                }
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
