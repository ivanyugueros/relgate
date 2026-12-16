use super::Engine;
use serde::Deserialize;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Snapshot {
    version: String,
    derivations: Vec<Derivation>,
    rules: Vec<Rule>,
    tuples: Vec<Tuple>,
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Derivation {
    r#type: String,
    relation: String,
    target: String,
    from: Option<String>,
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Rule {
    id: String,
    effect: String,
    action: String,
    resource: String,
    when: Vec<Condition>,
}
#[derive(Deserialize)]
#[serde(untagged, deny_unknown_fields)]
enum Condition {
    Relation {
        relation: String,
    },
    Comparison {
        left: String,
        op: String,
        right: String,
    },
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Tuple {
    user: String,
    relation: String,
    object: String,
}

// Serde accepts positional structs. Require objects and single tokens before
// lowering into the existing grammar. Parse the original again for duplicate keys.
fn valid_object(v: &serde_json::Value) -> bool {
    v.as_object().is_some_and(|obj| {
        obj.values().all(|v| match v {
            serde_json::Value::String(s) => {
                !s.is_empty() && s.bytes().all(|c| c.is_ascii_graphic() && c != b'/')
            }
            serde_json::Value::Array(a) => a.iter().all(valid_object),
            _ => false,
        })
    })
}
impl Engine {
    /// Compile one JSON document containing rules, derivations and tuples.
    pub fn compile_json(source: &str) -> Result<Self, String> {
        if !valid_object(&serde_json::from_str(source).map_err(|e| e.to_string())?) {
            return Err("expected objects with token strings or arrays of objects".into());
        }
        let doc: Snapshot = serde_json::from_str(source).map_err(|e| e.to_string())?;
        if doc.version != "1" {
            return Err("unsupported version".into());
        }
        let mut policy = String::new();
        let mut tuples = String::new();
        for d in doc.derivations {
            policy.push_str(&format!("derive {} {} {}", d.r#type, d.relation, d.target));
            if let Some(parent) = d.from {
                policy.push_str(&format!(" from {parent}"))
            }
            policy.push('\n');
        }
        for r in doc.rules {
            if !matches!(r.effect.as_str(), "permit" | "forbid") {
                return Err("invalid effect".into());
            }
            policy.push_str(&format!(
                "{} {} {} {}",
                r.effect, r.id, r.action, r.resource
            ));
            for (i, c) in r.when.into_iter().enumerate() {
                policy.push_str(if i == 0 { " when " } else { " and " });
                match c {
                    Condition::Relation { relation } => policy.push_str(&format!("rel {relation}")),
                    Condition::Comparison { left, op, right } => {
                        if !super::field(&left) {
                            return Err("invalid left field".into());
                        }
                        policy.push_str(&format!("{left} {op} {right}"))
                    }
                }
            }
            policy.push('\n');
        }
        for t in doc.tuples {
            tuples.push_str(&format!("{} {} {}\n", t.user, t.relation, t.object))
        }
        Self::compile(&policy, &tuples)
    }
}
