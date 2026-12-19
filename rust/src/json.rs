use super::Engine;
use serde::Deserialize;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct BlockSnapshot {
    version: String,
    tokens: Vec<Token>,
    tuples: Vec<Tuple>,
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Token {
    value: String,
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Snapshot {
    version: String,
    declarations: Option<Vec<Declaration>>,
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
    Separator {
        join: String,
    },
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

#[derive(Deserialize)]
#[serde(tag = "kind", rename_all = "lowercase", deny_unknown_fields)]
enum Declaration {
    Schema {
        principal: String,
        resource: String,
        actions: String,
    },
    Field {
        path: String,
        r#type: String,
    },
    Relation {
        r#type: String,
        name: String,
        subjects: String,
    },
    Computed {
        r#type: String,
        name: String,
    },
    Tenant {
        key: String,
    },
    Limit {
        max: String,
    },
    Prepare {
        object: String,
        relation: String,
        max: String,
    },
}
fn list(value: String) -> Result<String, String> {
    if value.split(',').any(str::is_empty) {
        return Err("invalid declaration list".into());
    }
    Ok(value.replace(',', " "))
}
impl Declaration {
    fn line(self) -> Result<String, String> {
        Ok(match self {
            Self::Schema {
                principal,
                resource,
                actions,
            } => format!("schema {principal} {resource} {}", list(actions)?),
            Self::Field { path, r#type } => format!("field {path} {}", r#type),
            Self::Relation {
                r#type,
                name,
                subjects,
            } => format!("relation {} {name} {}", r#type, list(subjects)?),
            Self::Computed { r#type, name } => format!("computed {} {name}", r#type),
            Self::Tenant { key } => format!("tenant {key}"),
            Self::Limit { max } => format!("limit {max}"),
            Self::Prepare {
                object,
                relation,
                max,
            } => format!("prepare {object} {relation} {max}"),
        })
    }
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
    /// Compile a legacy v1, typed v2 or tokenized block v3 snapshot.
    pub fn compile_json(source: &str) -> Result<Self, String> {
        let input: serde_json::Value = serde_json::from_str(source).map_err(|e| e.to_string())?;
        if !valid_object(&input) {
            return Err("expected objects with token strings or arrays of objects".into());
        }
        if input.get("version").and_then(|v| v.as_str()) == Some("3") {
            let doc: BlockSnapshot = serde_json::from_str(source).map_err(|e| e.to_string())?;
            if doc.version != "3" {
                return Err("unsupported version".into());
            }
            return super::blocks::compile_tokens(doc.tokens.iter().map(|t| t.value.as_str()))?
                .bind(&tuple_lines(doc.tuples));
        }
        let doc: Snapshot = serde_json::from_str(source).map_err(|e| e.to_string())?;
        let typed = doc.version == "2";
        if typed != doc.declarations.is_some() || !typed && doc.version != "1" {
            return Err("unsupported version".into());
        }
        let mut policy = String::new();

        if let Some(decl) = doc.declarations {
            if !decl.iter().any(|d| matches!(d, Declaration::Schema { .. })) {
                return Err("missing schema".into());
            }
            for d in decl {
                policy.push_str(&d.line()?);
                policy.push('\n');
            }
        }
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
            let mut sep = " when ";
            let n = r.when.len();
            for (i, c) in r.when.into_iter().enumerate() {
                if let Condition::Separator { join } = c {
                    if !typed || join != "or" || sep != " and " || i + 1 == n {
                        return Err("misplaced separator".into());
                    }
                    sep = " or ";
                    continue;
                }
                policy.push_str(sep);
                sep = " and ";
                match c {
                    Condition::Separator { .. } => unreachable!(),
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
        super::Policy::compile_lines(&policy)?.bind(&tuple_lines(doc.tuples))
    }
}

fn tuple_lines(rows: Vec<Tuple>) -> String {
    let mut tuples = String::new();
    for t in rows {
        tuples.push_str(&format!("{} {} {}\n", t.user, t.relation, t.object))
    }
    tuples
}
