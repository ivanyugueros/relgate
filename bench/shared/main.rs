use relgate::{Decision, Engine, Store};
use std::{
    collections::{HashMap, HashSet},
    env, fs,
    sync::atomic::{AtomicBool, AtomicUsize, Ordering},
    sync::{Arc, RwLock},
    thread,
    time::Instant,
};

const GRANT: &str = "user:1042 member group:staff";

fn check(engine: &Engine, user: &str, doc: &str) -> Decision {
    let d = engine.check(user, "read", doc, &HashMap::new());
    assert_eq!(d.error, None);
    d
}

// Single writer. Only the inherited (user, doc) pairs can change.
#[derive(Clone)]
struct View {
    engine: Arc<Engine>,
    inherited: Option<Arc<HashSet<(String, String)>>>,
}
impl View {
    fn repair(&self, fanout: &[&str], tuple: &str, add: bool) -> Self {
        let user = tuple.strip_suffix(" member group:staff").unwrap();
        let mut edges = (**self.inherited.as_ref().unwrap()).clone();
        for doc in fanout {
            let key = (user.to_owned(), doc.to_string());
            if add {
                edges.insert(key);
            } else {
                edges.remove(&key);
            }
        }
        Self {
            engine: self.engine.clone(),
            inherited: Some(Arc::new(edges)),
        }
    }
    fn decision(&self, user: &str, doc: &str) -> Decision {
        let mut d = check(&self.engine, user, doc);
        if !d.allowed
            && self
                .inherited
                .as_ref()
                .is_some_and(|edges| edges.contains(&(user.to_owned(), doc.to_owned())))
        {
            d.allowed = true;
            d.permits.push("p".into());
        }
        d
    }
}
fn main() {
    let mode = env::args().nth(1).unwrap();
    let policy = fs::read_to_string(format!("{mode}.rg")).unwrap();
    let oracle = fs::read_to_string("oracle.rg").unwrap();
    let tuples = fs::read_to_string("data.tuples").unwrap();
    let objects = fs::read_to_string("docs").unwrap();
    let docs: Vec<_> = objects.split_whitespace().collect();
    let initial = if mode == "incremental" { "" } else { GRANT };
    let store = Store::new(Engine::compile(&policy, &format!("{tuples}{initial}")).unwrap());
    let mut fanout = Vec::new();
    let latest = if mode == "incremental" {
        let probe =
            Engine::compile(&oracle, &format!("{tuples}user:probe member group:staff")).unwrap();
        for &doc in &docs {
            if check(&probe, "user:probe", doc).allowed {
                fanout.push(doc);
            }
        }
        let base = View {
            engine: store.snapshot(),
            inherited: Some(Arc::default()),
        };
        Some(RwLock::new(base.repair(&fanout, GRANT, true)))
    } else {
        None
    };
    let snapshot = || match &latest {
        Some(current) => current.read().unwrap().clone(),
        None => View {
            engine: store.snapshot(),
            inherited: None,
        },
    };
    let observed = AtomicUsize::new(0);
    let stop = AtomicBool::new(false);
    thread::scope(|s| {
        s.spawn(|| {
            let mut epoch = 0;
            while !stop.load(Ordering::Acquire) {
                let pinned = snapshot();
                let allowed = pinned.decision("user:1042", docs[0]).allowed;
                for doc in &docs[1..] {
                    assert_eq!(pinned.decision("user:1042", doc).allowed, allowed);
                }
                if allowed == (epoch % 2 == 0) {
                    epoch += 1;
                    observed.store(epoch, Ordering::Release);
                }
            }
        });
        let wait = |epoch| {
            while observed.load(Ordering::Acquire) != epoch {
                thread::yield_now()
            }
        };
        wait(1);
        for i in 0..110 {
            let allow = i % 2 == 1;
            let (remove, add) = if allow { ("", GRANT) } else { (GRANT, "") };
            let data = format!("{tuples}{add}");
            let old = snapshot();
            let start = Instant::now();
            if let Some(current) = &latest {
                let next = old.repair(&fanout, GRANT, allow);
                *current.write().unwrap() = next;
            } else if mode == "recompile" {
                store.replace(Engine::compile(&policy, &data).unwrap())
            } else {
                store.update(remove, add).unwrap()
            }
            let write = start.elapsed();
            wait(i + 2);
            let visible = start.elapsed();
            let current = snapshot();
            let fresh = Engine::compile(&oracle, &data).unwrap();
            for doc in &docs {
                assert_ne!(old.decision("user:1042", doc).allowed, allow);
                assert_eq!(current.decision("user:1042", doc).allowed, allow);
                for user in ["user:1042", "user:u0", "user:none"] {
                    assert_eq!(current.decision(user, doc), check(&fresh, user, doc));
                }
            }
            if i >= 10 {
                println!("{},{}", write.as_nanos(), visible.as_nanos());
            }
        }
        stop.store(true, Ordering::Release);
    });
    print!("{}", fs::read_to_string("/proc/self/status").unwrap());
}
