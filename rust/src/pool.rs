//! Optional bounded executor for blocking authorization checks.
use crate::{Decision, Store};
use std::collections::HashMap;
use std::io;
use std::sync::{mpsc, Arc, Mutex};
use std::thread::{self, JoinHandle};

#[derive(Debug, Clone)]
pub struct Request {
    pub principal: String,
    pub action: String,
    pub resource: String,
    pub attrs: HashMap<String, String>,
}

#[derive(Debug, PartialEq, Eq)]
pub enum SubmitError {
    Full,
    Closed,
}

struct Job {
    request: Request,
    reply: mpsc::Sender<Decision>,
}

/// A fixed number of workers share a bounded request queue. Dropping the pool
/// closes admission, drains accepted jobs and joins workers.
pub struct CheckPool {
    queue: Option<mpsc::SyncSender<Job>>,
    handles: Vec<JoinHandle<()>>,
}

impl CheckPool {
    pub fn new(store: Arc<Store>, workers: usize, capacity: usize) -> io::Result<Self> {
        if workers == 0 || capacity == 0 {
            return Err(io::Error::new(
                io::ErrorKind::InvalidInput,
                "workers and capacity must be positive",
            ));
        }
        let (tx, rx) = mpsc::sync_channel::<Job>(capacity);
        let rx = Arc::new(Mutex::new(rx));
        let mut pool = Self {
            queue: Some(tx),
            handles: Vec::new(),
        };
        for _ in 0..workers {
            let store = store.clone();
            let rx = rx.clone();
            pool.handles
                .push(
                    thread::Builder::new()
                        .name("relgate-check".into())
                        .spawn(move || loop {
                            // Release the receiver lock before evaluating. Pin the snapshot
                            // at execution time so waiting jobs observe prior revocations.
                            let next = rx.lock().unwrap().recv();
                            let Ok(Job { request: r, reply }) = next else {
                                break;
                            };
                            let decision = store.snapshot().check(
                                &r.principal,
                                &r.action,
                                &r.resource,
                                &r.attrs,
                            );
                            let _ = reply.send(decision);
                        })?,
                );
        }
        Ok(pool)
    }

    /// Never blocks for queue capacity. Treat a full queue, disconnection or
    /// timeout as a failed check. Callers own their response deadlines.
    pub fn try_submit(&self, request: Request) -> Result<mpsc::Receiver<Decision>, SubmitError> {
        let (reply, rx) = mpsc::channel();
        self.queue
            .as_ref()
            .ok_or(SubmitError::Closed)?
            .try_send(Job { request, reply })
            .map_err(|e| match e {
                mpsc::TrySendError::Full(_) => SubmitError::Full,
                mpsc::TrySendError::Disconnected(_) => SubmitError::Closed,
            })?;
        Ok(rx)
    }
}
impl Drop for CheckPool {
    fn drop(&mut self) {
        drop(self.queue.take());
        for h in self.handles.drain(..) {
            let _ = h.join();
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::Engine;
    #[test]
    fn bounded_and_fresh() {
        let store = Arc::new(Store::new(
            Engine::compile(
                "prepare doc:d v 4\npermit x read doc when rel v",
                "user:a v doc:d",
            )
            .unwrap(),
        ));
        assert!(CheckPool::new(store.clone(), 0, 1).is_err());
        let pool = CheckPool::new(store.clone(), 1, 1).unwrap();
        let req = Request {
            principal: "user:a".into(),
            action: "read".into(),
            resource: "doc:d".into(),
            attrs: HashMap::new(),
        };
        assert!(
            pool.try_submit(req.clone())
                .unwrap()
                .recv()
                .unwrap()
                .allowed
        );
        let mut guard = store.0.write().unwrap();
        let first = pool.try_submit(req.clone()).unwrap();
        // Pin the only worker at snapshot acquisition and fill the last slot.
        let second = loop {
            match pool.try_submit(req.clone()) {
                Ok(rx) => break rx,
                Err(SubmitError::Full) => thread::yield_now(),
                Err(e) => panic!("{e:?}"),
            }
        };
        assert_eq!(pool.try_submit(req).unwrap_err(), SubmitError::Full);
        *guard = Arc::new(guard.with_updates("user:a v doc:d", "").unwrap());
        drop(guard);
        drop(pool);
        for rx in [first, second] {
            assert!(!rx.recv().unwrap().allowed)
        }
    }
}
