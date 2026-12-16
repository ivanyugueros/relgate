mod churn;
mod migration;
mod scale;
use cedar_policy::{Authorizer, Context, Decision, Entities, PolicySet, Request};
use relgate::Engine;
use std::{collections::HashMap, hint::black_box, time::Instant};

fn measure(name: &str, case: &str, mut check: impl FnMut(usize) -> bool) {
    let n = if case == "deep" { 500 } else { 20000 };
    for round in 0..10 {
        let start = Instant::now();
        for i in 0..n {
            let index = black_box(i & 1);
            assert_eq!(check(index), index == 0);
        }
        let ns = start.elapsed().as_nanos() as f64 / n as f64;
        if round > 0 {
            println!("{name},{case},{round},{ns:.2}");
        }
    }
}
fn main() {
    if std::env::var_os("RELGATE_SCOPED").is_some() {
        return migration::scoped();
    }
    if std::env::var_os("RELGATE_MIGRATION").is_some() {
        return migration::run();
    }
    if std::env::var_os("RELGATE_CHURN").is_some() {
        return churn::run();
    }
    if std::env::var("RELGATE_SCALE").as_deref() == Ok("1") {
        return scale::run();
    }
    let auth = Authorizer::new();
    let requests = ["alice", "bob"].map(|id| {
        Request::new(
            format!("User::\"{id}\"").parse().unwrap(),
            r#"Action::"read""#.parse().unwrap(),
            r#"Doc::"plan""#.parse().unwrap(),
            Context::empty(),
            None,
        )
        .unwrap()
    });
    for (case, subject, entities) in [
        ("direct", r#"== User::"alice""#, "[]"),
        (
            "group",
            r#"in Group::"staff""#,
            r#"[{"uid":{"type":"User","id":"alice"},"attrs":{},"parents":[{"type":"Group","id":"staff"}]},{"uid":{"type":"Group","id":"staff"},"attrs":{},"parents":[]}]"#,
        ),
        (
            "deep",
            r#"in Group::"g49""#,
            include_str!("../../cedar-deep.json"),
        ),
    ] {
        let policies: PolicySet = format!(
            r#"permit(principal {subject}, action == Action::"read", resource == Doc::"plan");"#
        )
        .parse()
        .unwrap();
        let data = Entities::from_json_str(entities, None).unwrap();
        let engine =
            Engine::compile_json(&std::fs::read_to_string(format!("bench/{case}.json")).unwrap())
                .unwrap();
        let attrs = HashMap::new();
        measure("Relgate Rust", case, |i| {
            let d = engine.check(["user:alice", "user:bob"][i], "read", "doc:plan", &attrs);
            assert!(d.error.is_none());
            d.allowed
        });
        let engine = Engine::compile(
            &std::fs::read_to_string("build/prepared.rg").unwrap(),
            &std::fs::read_to_string(format!("build/{case}.tuples")).unwrap(),
        )
        .unwrap();
        measure("Prepared Rust", case, |i| {
            let d = engine.check(["user:alice", "user:bob"][i], "read", "doc:plan", &attrs);
            assert!(d.error.is_none());
            d.allowed
        });
        measure("Cedar", case, |i| {
            let d = auth.is_authorized(&requests[i], &policies, &data);
            assert!(d.diagnostics().errors().next().is_none());
            d.decision() == Decision::Allow
        });
    }
}
