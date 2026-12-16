use std::{
    collections::HashMap,
    fs,
    sync::{mpsc, Arc, Condvar, Mutex},
    thread,
    time::Instant,
};

pub fn run() {
    let policy = fs::read_to_string("build/scale.rg").unwrap();
    let tuples = fs::read_to_string("build/scale.tuples").unwrap();
    let start = Instant::now();
    let engine = Arc::new(relgate::Engine::compile(&policy, &tuples).unwrap());
    let compile = start.elapsed().as_millis();
    for workers in [1, 4, 1000] {
        let gate = Arc::new((Mutex::new(false), Condvar::new()));
        let (ready, rx) = mpsc::channel();
        let mut jobs = vec![];
        for _ in 0..workers {
            let engine = engine.clone();
            let gate = gate.clone();
            let ready = ready.clone();
            jobs.push(
                thread::Builder::new()
                    .stack_size(256 * 1024)
                    .spawn(move || {
                        let attrs = HashMap::new();
                        let mut samples = Vec::with_capacity(100000 / workers);
                        let (lock, cv) = &*gate;
                        let guard = lock.lock().unwrap();
                        ready.send(()).unwrap();
                        drop(cv.wait_while(guard, |go| !*go).unwrap());
                        for i in 0..100000 / workers {
                            let t = Instant::now();
                            let d = engine.check(
                                ["user:alice", "user:bob"][i % 2],
                                "read",
                                "doc:plan",
                                &attrs,
                            );
                            samples.push(t.elapsed().as_nanos());
                            assert_eq!(d.allowed, i % 2 == 0);
                            assert!(d.error.is_none());
                        }
                        samples
                    })
                    .unwrap(),
            );
        }
        for _ in 0..workers {
            rx.recv().unwrap()
        }
        let start = Instant::now();
        *gate.0.lock().unwrap() = true;
        gate.1.notify_all();
        let mut samples: Vec<_> = jobs
            .into_iter()
            .flat_map(|job| job.join().unwrap())
            .collect();
        let throughput = 100000. / start.elapsed().as_secs_f64();
        samples.sort_unstable();
        println!(
            "Rust,{workers},{compile},{throughput:.0},{},{},{},{},{}",
            samples[49999], samples[94999], samples[98999], samples[99899], samples[99999]
        );
    }
}
