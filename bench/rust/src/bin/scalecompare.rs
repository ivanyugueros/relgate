use cedar_policy::{Authorizer, Context, Decision, Entities, PolicySet, Request};
use relgate::Engine;
use std::{collections::HashMap, fs, time::Instant};

fn measure(name: &str, expected: &[bool], check: impl Fn(usize) -> bool) {
    let n = expected.len();
    for trial in 0..=5 {
        let mut samples = Vec::with_capacity(n);
        for (i, &allow) in expected.iter().enumerate() {
            let start = Instant::now();
            let result = check(i);
            samples.push(start.elapsed().as_nanos());
            assert_eq!(result, allow, "{name} mismatch at index {i}");
        }
        if trial == 0 {
            continue;
        }
        samples.sort_unstable();
        println!(
            "{name},{trial},{n},{},{},{}",
            samples[(50 * n - 1) / 100],
            samples[(95 * n - 1) / 100],
            samples[(99 * n - 1) / 100]
        );
    }
}

fn main() {
    let read = |path| fs::read_to_string(path).unwrap();
    let rows = read("requests.tsv");
    let mut keys = vec![];
    let mut requests = vec![];
    let mut expected = vec![];
    for line in rows.lines() {
        let mut fields = line.split_whitespace();
        let user = fields.next().unwrap();
        let doc = fields.next().unwrap();
        keys.push((user, doc));
        expected.push(fields.next().unwrap() == "allow");
        requests.push(
            Request::new(
                format!(r#"User::"{}""#, user.strip_prefix("user:").unwrap())
                    .parse()
                    .unwrap(),
                r#"Action::"read""#.parse().unwrap(),
                format!(r#"Doc::"{}""#, doc.strip_prefix("doc:").unwrap())
                    .parse()
                    .unwrap(),
                Context::empty(),
                None,
            )
            .unwrap(),
        );
    }
    let engine = Engine::compile(&read("policy.rg"), &read("grants.tuples")).unwrap();
    let attrs = HashMap::new();
    measure("Relgate Rust", &expected, |i| {
        let (user, doc) = keys[i];
        let d = engine.check(user, "read", doc, &attrs);
        assert!(d.error.is_none());
        d.allowed
    });
    let policies: PolicySet = read("policy.cedar").parse().unwrap();
    let entities = Entities::empty();
    let auth = Authorizer::new();
    measure("Cedar", &expected, |i| {
        let d = auth.is_authorized(&requests[i], &policies, &entities);
        assert!(d.diagnostics().errors().next().is_none());
        d.decision() == Decision::Allow
    });
}
