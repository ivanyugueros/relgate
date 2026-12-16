use std::{
    collections::{hash_map::RandomState, HashMap},
    hash::BuildHasher,
    sync::Arc,
};

type Key = (String, String);
type Bucket = HashMap<Key, Arc<Vec<String>>>;

// Clone the directory on publication. Only the buckets and lists touched by
// this batch are copied. The hash seed is shared across snapshot generations.
#[derive(Clone)]
pub(super) struct Edges {
    seed: RandomState,
    buckets: Vec<Arc<Bucket>>,
}
impl Default for Edges {
    fn default() -> Self {
        Self {
            seed: RandomState::new(),
            buckets: vec![Arc::new(HashMap::new()); 256],
        }
    }
}
impl Edges {
    fn slot(&self, key: &Key) -> usize {
        self.seed.hash_one(key) as u8 as usize
    }
    pub fn get(&self, key: &Key) -> Option<&Arc<Vec<String>>> {
        self.buckets[self.slot(key)].get(key)
    }
    pub fn edit(&mut self, key: &Key) -> &mut Bucket {
        let slot = self.slot(key);
        Arc::make_mut(&mut self.buckets[slot])
    }
}
