use crate::Policy;
use std::collections::HashMap;
use std::sync::{Arc, Mutex};

/// Thread-safe LRU of successfully compiled policies keyed by exact text.
/// Capacity counts entries, not bytes. Bound input sizes separately.
pub struct PolicyCache {
    capacity: usize,
    state: Mutex<State>,
}

#[derive(Default)]
struct State {
    // A logical clock distinguishes hits even at the same wall-clock instant.
    clock: u128,
    entries: HashMap<String, (Arc<Policy>, u128)>,
}

impl State {
    fn lookup(&mut self, source: &str) -> Option<Arc<Policy>> {
        let (policy, used) = self.entries.get_mut(source)?;
        self.clock += 1;
        *used = self.clock;
        Some(Arc::clone(policy))
    }
}

impl PolicyCache {
    /// A zero capacity disables caching.
    pub fn new(capacity: usize) -> Self {
        Self {
            capacity,
            state: Mutex::default(),
        }
    }

    /// Hits refresh recency. Concurrent misses may compile in parallel but
    /// share a single resident policy. Failed compilations never evict a hit.
    pub fn get_or_compile(&self, source: &str) -> Result<Arc<Policy>, String> {
        if self.capacity == 0 {
            return Policy::compile(source).map(Arc::new);
        }
        if let Some(policy) = self.state.lock().unwrap().lookup(source) {
            return Ok(policy);
        }
        let policy = Arc::new(Policy::compile(source)?);
        let mut state = self.state.lock().unwrap();
        if let Some(hit) = state.lookup(source) {
            return Ok(hit);
        }
        if state.entries.len() == self.capacity {
            let oldest = state
                .entries
                .iter()
                .min_by_key(|(_, (_, stamp))| *stamp)
                .map(|(key, _)| key.clone())
                .unwrap();
            state.entries.remove(&oldest);
        }
        state.clock += 1;
        let stamp = state.clock;
        state
            .entries
            .insert(source.to_owned(), (Arc::clone(&policy), stamp));
        Ok(policy)
    }
}
