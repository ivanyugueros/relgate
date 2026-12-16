use relgate::{
    pool::{CheckPool, Request},
    Engine, Store,
};
use std::{
    collections::{HashMap, VecDeque},
    fs,
    sync::Arc,
    time::Instant,
};

fn report(mode: &str, case: &str, start: Instant, mut data: Vec<u128>) {
    let rate = data.len() as f64 / start.elapsed().as_secs_f64();
    data.sort_unstable();
    let n = data.len();
    println!(
        "{mode},{case},{n},{rate:.0},{},{},{},{}",
        data[n / 2 - 1],
        data[n * 95 / 100 - 1],
        data[n * 99 / 100 - 1],
        data[n - 1]
    );
}
pub fn run() {
    let mode = std::env::var("RELGATE_CHURN").unwrap();
    let p = fs::read_to_string("build/scale.rg").unwrap();
    let wide = std::env::var("SHAPE").unwrap() == "wide";
    let tuples = fs::read_to_string(if wide {
        "build/wide.tuples"
    } else {
        "build/scale.tuples"
    })
    .unwrap();
    let policy = if mode == "prepared" {
        format!("prepare doc:plan viewer 100000\n{p}")
    } else {
        p
    };
    let attrs = HashMap::new();
    let start = Instant::now();
    let store = Arc::new(Store::new(Engine::compile(&policy, &tuples).unwrap()));
    println!("{}", start.elapsed().as_millis());
    let grant = "user:alice member group:g0";
    let mut samples = vec![];
    let start = Instant::now();
    for i in 0..1000 {
        let t = Instant::now();
        if i % 2 == 0 {
            store.update(grant, "").unwrap()
        } else {
            store.update("", grant).unwrap()
        }
        samples.push(t.elapsed().as_nanos());
        let d = store
            .snapshot()
            .check("user:alice", "read", "doc:plan", &attrs);
        assert!(d.error.is_none());
        assert_eq!(d.allowed, i % 2 == 1);
    }
    report(&mode, "update", start, samples);
    let users = ["user:alice", "user:bob"];
    let mut samples = Vec::new();
    let start = Instant::now();
    for i in 0..20000 {
        let t = Instant::now();
        let d = store
            .snapshot()
            .check(users[i % 2], "read", "doc:plan", &attrs);
        samples.push(t.elapsed().as_nanos());
        assert_eq!(d.allowed, i % 2 == 0);
        assert!(d.error.is_none());
    }
    report(&mode, "check", start, samples);
    if wide {
        return;
    }
    for window in [4, 1000] {
        let pool = CheckPool::new(store.clone(), 4, window).unwrap();
        let mut samples = Vec::with_capacity(100000);
        let mut pending = VecDeque::new();
        let start = Instant::now();
        for i in 0..100000 + window - 1 {
            if i < 100000 {
                let t = Instant::now();
                let rx = pool
                    .try_submit(Request {
                        principal: users[i % 2].into(),
                        action: "read".into(),
                        resource: "doc:plan".into(),
                        attrs: HashMap::new(),
                    })
                    .unwrap();
                pending.push_back((t, i, rx));
            }
            if i >= window - 1 {
                let (t, j, rx) = pending.pop_front().unwrap();
                let d = rx.recv().unwrap();
                samples.push(t.elapsed().as_nanos());
                assert_eq!(d.allowed, j % 2 == 0);
                assert!(d.error.is_none());
            }
        }
        report(&mode, &format!("pool-{window}"), start, samples)
    }
}
