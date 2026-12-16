use relgate::{Engine, Request};
use std::fs;

fn main() {
    let engine = Engine::compile_json(&fs::read_to_string("docs.json").unwrap()).unwrap();
    let read = |id: &str| Request {
        principal: id.into(),
        action: "read".into(),
        resource: "doc:plan".into(),
        attrs: [
            ("principal.tenant".into(), "x".into()),
            ("resource.tenant".into(), "x".into()),
            ("context.mfa".into(), "true".into()),
        ]
        .into(),
    };
    let ds = engine.evaluate_batch(&[read("user:1042"), read("user:2087")]);
    assert_eq!(ds.len(), 2);
    assert!(ds[0].allowed && ds[0].error.is_none());
    assert!(!ds[1].allowed && ds[1].error.is_none());
    assert_eq!(ds[1].forbids, ["blocked"]);
}
