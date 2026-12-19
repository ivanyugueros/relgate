use relgate::{Policy, PolicyCache, Request, Store};
use std::sync::Arc;

#[test]
fn cached_block_snapshot_updates_every_pair_atomically() {
    let source = include_str!("../../examples/documents.rg");
    let tuples = include_str!("../../examples/documents.tuples");
    let cache = PolicyCache::new(1);
    let policy = cache.get_or_compile(source).unwrap();
    let store = Store::new(policy.bind(tuples).unwrap());
    assert!(Arc::ptr_eq(&policy, &cache.get_or_compile(source).unwrap()));
    let reads = ["Document:plan", "Folder:reports"].map(|resource| Request {
        principal: "User:1042".into(),
        action: "read".into(),
        resource: resource.into(),
        attrs: Default::default(),
    });
    let pinned = store.snapshot();
    let revoke = "User:1042 member Group:research\nUser:2087 owner Document:plan";
    // A computed permission cannot be written directly. The attempted
    // grant must not publish the preceding batch of revocations either.
    assert!(store
        .update(revoke, "User:1042 read Document:plan")
        .is_err());
    assert!(Arc::ptr_eq(&pinned, &store.snapshot()));
    store
        .update(revoke, "User:2087 viewer Document:plan")
        .unwrap();
    let current = store.snapshot();
    let fresh = policy
        .bind(
            &tuples
                .replace("User:1042 member Group:research", "")
                .replace(
                    "User:2087 owner Document:plan",
                    "User:2087 viewer Document:plan",
                ),
        )
        .unwrap();
    assert_eq!(current.evaluate_batch(&reads), fresh.evaluate_batch(&reads));
    assert!(current
        .evaluate_batch(&reads)
        .iter()
        .all(|d| !d.allowed && d.error.is_none()));
    assert!(pinned.evaluate_batch(&reads).iter().all(|d| d.allowed));
    assert!(
        current
            .check("User:2087", "read", "Document:plan", &Default::default())
            .allowed
    );
    assert!(
        !current
            .check("User:2087", "edit", "Document:plan", &Default::default())
            .allowed
    );
}

#[test]
fn ambiguous_generated_ids_are_rejected() {
    // Atoms may contain underscores. Concatenating individually unique
    // names can produce identical policy IDs across different scopes.
    for source in [
        "schema S {
            principal P {}
            resource A_B { relations { owner: P } permissions { C: owner } }
            resource A { relations { owner: P } permissions { B_C: owner } }
        }",
        "schema S {
            principal P {}
            resource C {}
            resource B_C {}
            actions C { read }
            actions B_C { read }
        }
        role A_B { permissions { C: [read] } }
        role A { permissions { B_C: [read] } }",
    ] {
        assert!(Policy::compile(source).is_err());
    }
}

#[test]
fn typed_decimal_and_role_assignment() {
    let source = "schema S { principal Client { threshold: Decimal }
       resource Account { balance: Decimal } actions Account { withdraw read }
       tenant org
    }
    role Reader { permissions { Account: [read] } }
    policy Withdraw { permit Client to withdraw on Account when { resource.balance == principal.threshold } }";
    let engine = Policy::compile(source).unwrap().bind("").unwrap();
    let mut attrs = [
        ("principal.org", "a"),
        ("resource.org", "a"),
        ("resource.balance", "-0.00"),
        ("principal.threshold", "0"),
        ("principal.role", "Reader"),
    ]
    .map(|(k, v)| (k.to_owned(), v.to_owned()))
    .into();
    let check = |action, attrs: &std::collections::HashMap<String, String>| {
        engine.check("Client:1", action, "Account:2", attrs)
    };
    assert!(check("withdraw", &attrs).allowed);
    assert_eq!(check("read", &attrs).permits, ["role_Reader_Account_read"]);
    attrs.insert("principal.threshold".into(), "1.0000001".into());
    assert_eq!(
        check("withdraw", &attrs).error.as_deref(),
        Some("invalid attribute")
    );
    attrs.remove("resource.org");
    assert_eq!(
        check("withdraw", &attrs).error.as_deref(),
        Some("tenant mismatch")
    );
    assert_eq!(
        check("other", &attrs).error.as_deref(),
        Some("invalid request")
    );
}
