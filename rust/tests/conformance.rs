use relgate::Engine;
#[test]
fn conformance() {
    for (i, line) in include_str!("../../tests/cases.txt").lines().enumerate() {
        if line.starts_with("//") {
            continue;
        }
        let w: Vec<_> = line.split('|').collect();
        let got = match Engine::compile(&w[0].replace(';', "\n"), &w[1].replace(';', "\n")) {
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
    let e = Engine::compile_json(include_str!("../../examples/docs.json")).unwrap();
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
    assert!(check("user:alice").allowed);
    let bob = check("user:bob");
    assert!(!bob.allowed);
    assert_eq!(bob.permits, ["read_docs"]);
    assert_eq!(bob.forbids, ["blocked"]);
    for line in include_str!("../../tests/invalid-json.txt").lines() {
        assert!(Engine::compile_json(line).is_err(), "accepted {line}");
    }
}
