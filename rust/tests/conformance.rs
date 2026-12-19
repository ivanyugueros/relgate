use relgate::Engine;
#[test]
fn conformance() {
    let file = std::env::var("RELGATE_CASES").unwrap_or_else(|_| "../tests/cases.txt".into());
    for (i, line) in std::fs::read_to_string(file).unwrap().lines().enumerate() {
        if line.starts_with("//") {
            continue;
        }
        let w: Vec<_> = line.split('|').collect();
        let compiled = if let Some(doc) = w[0].strip_prefix("json:") {
            Engine::compile_json(doc)
        } else {
            Engine::compile(
                &w[0].replace('~', "|").replace(';', "\n"),
                &w[1].replace(';', "\n"),
            )
        };
        let got = match compiled {
            Err(e) => format!("reject|||{e}"),
            Ok(engine) => {
                let q: Vec<_> = w[2].split_whitespace().collect();
                let attrs = w[3]
                    .split_whitespace()
                    .map(|a| {
                        let (k, v) = a.split_once('=').unwrap();
                        (k.into(), v.into())
                    })
                    .collect();
                let d = engine.check(q[0], q[1], q[2], &attrs);
                assert_eq!(
                    d,
                    engine.explain(q[0], q[1], q[2], &attrs).decision,
                    "line {}",
                    i + 1
                );
                let request = relgate::Request {
                    principal: q[0].into(),
                    action: q[1].into(),
                    resource: q[2].into(),
                    attrs,
                };
                assert_eq!(d, engine.evaluate(&request));
                let batch = engine.evaluate_batch(&[request.clone(), request]);
                assert_eq!(batch.len(), 2);
                assert_eq!(batch[0], d);
                assert_eq!(batch[1], d);
                format!(
                    "{}|{}|{}|{}",
                    if d.allowed { "allow" } else { "deny" },
                    d.permits.join(","),
                    d.forbids.join(","),
                    d.error.unwrap_or_default()
                )
            }
        };
        assert_eq!(got, w[4..].join("|"), "line {}", i + 1);
    }
}

#[test]
fn json_snapshot() {
    let e =
        Engine::compile_json(&std::fs::read_to_string("../examples/docs.json").unwrap()).unwrap();
    let attrs = ["principal.tenant", "resource.tenant", "context.mfa"]
        .into_iter()
        .map(|k| {
            (
                k.into(),
                if k == "context.mfa" { "true" } else { "acme" }.into(),
            )
        })
        .collect();
    let check = |p| e.check(p, "read", "doc:plan", &attrs);
    assert!(check("user:1042").allowed);
    let blocked = check("user:2087");
    assert!(!blocked.allowed);
    assert_eq!(blocked.permits, ["read_docs"]);
    assert_eq!(blocked.forbids, ["blocked"]);
    for line in std::fs::read_to_string("../tests/invalid-json.txt")
        .unwrap()
        .lines()
    {
        assert!(Engine::compile_json(line).is_err(), "accepted {line}");
    }
}

#[test]
fn update_and_explain() {
    let store = relgate::Store::new(
        Engine::compile(
            "prepare doc:d v 100\npermit p read doc when rel v",
            "user:a v doc:d",
        )
        .unwrap(),
    );
    let old = store.snapshot();
    assert!(store.update("user:a v doc:d", "bad").is_err());
    assert!(std::sync::Arc::ptr_eq(&store.snapshot(), &old));
    store.update("user:a v doc:d", "user:b v doc:d").unwrap();
    let attrs = Default::default();
    assert!(old.check("user:a", "read", "doc:d", &attrs).allowed);
    let new = store.snapshot();
    assert!(!new.check("user:a", "read", "doc:d", &attrs).allowed);
    let trace = new.explain("user:b", "read", "doc:d", &attrs);
    assert!(trace.decision.allowed);
    assert_eq!(trace.rules[0].conditions, [true]);
}

#[test]
fn typed_json() {
    let e = Engine::compile_json(&std::fs::read_to_string("../examples/typed-v2.json").unwrap())
        .unwrap();
    let a = [
        ("principal.tenant", "a"),
        ("resource.tenant", "a"),
        ("context.mfa", "false"),
        ("context.level", "5"),
    ]
    .map(|(k, v)| (k.to_owned(), v.to_owned()))
    .into();
    assert!(e.check("user:1042", "read", "doc:plan", &a).allowed);
    assert!(!e.check("user:2087", "read", "doc:plan", &a).allowed);
}

#[test]
fn prepared_updates() {
    for cap in [1, 100] {
        for limit in [4, 100] {
            let policy = format!(
                "limit {limit}\nderive doc v member from parent\npermit p read doc when rel v"
            );
            let indexed = format!("prepare doc:a v {cap}\nprepare doc:b v {cap}\n{policy}");
            let store = relgate::Store::new(Engine::compile(&indexed, "").unwrap());
            let mut tuples = Vec::new();
            for line in std::fs::read_to_string("../tests/updates.txt")
                .unwrap()
                .lines()
            {
                let (remove, add) = line.split_once('|').unwrap();
                tuples.retain(|s| *s != remove);
                if !add.is_empty() && !tuples.contains(&add) {
                    tuples.push(add)
                }
                store.update(remove, add).unwrap();
                let fresh = Engine::compile(&policy, &tuples.join("\n")).unwrap();
                for doc in ["doc:a", "doc:b"] {
                    for user in ["user:a", "user:b", "user:c"] {
                        let attrs = Default::default();
                        assert_eq!(
                            store.snapshot().check(user, "read", doc, &attrs),
                            fresh.check(user, "read", doc, &attrs),
                            "{line} {doc} {user}"
                        );
                    }
                }
            }
        }
    }
}

#[test]
fn invalid_blocks() {
    for (i, line) in std::fs::read_to_string("../tests/invalid-blocks.txt")
        .unwrap()
        .lines()
        .enumerate()
    {
        assert!(
            Engine::compile(line, "").is_err(),
            "accepted invalid block line {}: {line}",
            i + 1
        );
    }
}
