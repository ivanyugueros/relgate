use relgate::{Engine, Policy, PolicyCache, Request, Store};
use std::sync::{Arc, Barrier};

const POLICY: &str = "schema user doc read
relation group member user
relation doc viewer group#member
relation doc blocked user
prepare doc:plan viewer 100
permit p read doc when rel viewer
forbid b read doc when rel blocked";
const GROUP: &str = "group:g#member viewer doc:plan";
const GRANT: &str = "user:1042 member group:g";

fn read(id: &str) -> Request {
    Request {
        principal: id.into(),
        action: "read".into(),
        resource: "doc:plan".into(),
        attrs: Default::default(),
    }
}

#[test]
fn separate_bindings_and_pinned_batches() {
    let cache = PolicyCache::new(1);
    let p = cache.get_or_compile(POLICY).unwrap();
    let grants = format!("{GROUP}\n{GRANT}\nuser:2087 member group:g\nuser:2087 blocked doc:plan");
    let store = Store::new(p.bind(&grants).unwrap());
    assert!(p.bind("user:1042 viewer doc:plan").is_err());
    let other = cache.get_or_compile(POLICY).unwrap().bind(GROUP).unwrap();
    let requests = [
        read("user:1042"),
        read("invalid"),
        read("user:2087"),
        read("user:1042"),
    ];
    let pinned = store.snapshot();
    store.update(GRANT, "").unwrap();
    assert!(!store.snapshot().evaluate(&requests[0]).allowed);
    assert!(!other.evaluate(&requests[0]).allowed);
    let batch = pinned.evaluate_batch(&requests);
    assert_eq!(batch.len(), 4);
    assert!(batch[0].allowed);
    assert_eq!(batch[1].error.as_deref(), Some("invalid request"));
    assert!(!batch[1].allowed);
    assert!(!batch[2].allowed);
    assert_eq!(batch[2].permits, ["p"]);
    assert_eq!(batch[2].forbids, ["b"]);
    assert_eq!(batch[3], batch[0]);
    assert!(pinned.evaluate_batch(&[]).is_empty());
    let direct = Engine::compile(POLICY, &grants).unwrap();
    for (q, d) in requests.iter().zip(&batch) {
        assert_eq!(
            &direct.check(&q.principal, &q.action, &q.resource, &q.attrs),
            d
        );
    }
}

#[test]
fn exact_lru_and_bypass() {
    let cache = PolicyCache::new(2);
    let a = cache.get_or_compile(POLICY).unwrap();
    let spaced = format!("{POLICY} ");
    let b = cache.get_or_compile(&spaced).unwrap();
    assert!(!Arc::ptr_eq(&a, &b));
    assert!(cache.get_or_compile("bad policy").is_err());
    assert!(Arc::ptr_eq(&b, &cache.get_or_compile(&spaced).unwrap()));
    assert!(Arc::ptr_eq(&a, &cache.get_or_compile(POLICY).unwrap()));
    cache.get_or_compile("permit all * *").unwrap();
    assert!(Arc::ptr_eq(&a, &cache.get_or_compile(POLICY).unwrap()));
    assert!(!Arc::ptr_eq(&b, &cache.get_or_compile(&spaced).unwrap()));
    assert!(b.bind(GROUP).is_ok());
    let bypass = PolicyCache::new(0);
    assert!(!Arc::ptr_eq(
        &bypass.get_or_compile(POLICY).unwrap(),
        &bypass.get_or_compile(POLICY).unwrap()
    ));
}

#[test]
fn preparation_preserves_initial_order_duplicates_and_request_budgets() {
    let q = read("user:1042");
    for prefix in [
        "",
        "prepare doc:plan viewer 1\n",
        "prepare doc:plan viewer 100\n",
    ] {
        let p = Policy::compile(&format!(
            "{prefix}limit 4\npermit p read doc when rel viewer"
        ))
        .unwrap();
        let first = "user:2087 viewer doc:plan";
        let last = "user:1042 viewer doc:plan";
        let e = p.bind(&format!("{first}\n{first}\n{last}")).unwrap();
        assert_eq!(e.evaluate(&q).error.as_deref(), Some("evaluation limit"));
        let e = p.bind(&format!("{first}\n{last}\n{first}")).unwrap();
        assert!(e
            .evaluate_batch(&[q.clone(), q.clone()])
            .iter()
            .all(|d| d.allowed));
    }
}

#[test]
fn concurrent_cache_misses_and_grants_are_isolated() {
    let cache = PolicyCache::new(1);
    let barrier = &Barrier::new(8);
    let cache = &cache;
    std::thread::scope(|s| {
        let handles: Vec<_> = (0..8)
            .map(|i| {
                s.spawn(move || {
                    barrier.wait();
                    let p = cache.get_or_compile(POLICY).unwrap();
                    let e = p
                        .bind(&format!("{GROUP}\nuser:{i} member group:g"))
                        .unwrap();
                    assert!(e.evaluate(&read(&format!("user:{i}"))).allowed);
                    assert!(!e.evaluate(&read(&format!("user:{}", i + 1))).allowed);
                    p
                })
            })
            .collect();
        for handle in handles {
            let p = handle.join().unwrap();
            assert!(Arc::ptr_eq(&p, &cache.get_or_compile(POLICY).unwrap()));
        }
    })
}
