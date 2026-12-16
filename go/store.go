package relgate

import (
	"hash/maphash"
	"sync/atomic"
)

// Copying an Engine copies this fixed-size directory. Each update clones
// affected maps and lists only once before mutating them.
type edgeTable struct {
	seed    maphash.Seed
	buckets [256]map[key][]string
}

func newEdges() edgeTable               { return edgeTable{seed: maphash.MakeSeed()} }
func (t *edgeTable) slot(k key) byte    { return byte(maphash.String(t.seed, k.object)) }
func (t *edgeTable) get(k key) []string { return t.buckets[t.slot(k)][k] }
func (t *edgeTable) bucket(k key) map[key][]string {
	slot := t.slot(k)
	if t.buckets[slot] == nil {
		t.buckets[slot] = make(map[key][]string)
	}
	return t.buckets[slot]
}

// Store publishes whole immutable snapshots. A Store must not be copied.
type Store struct{ current atomic.Pointer[Engine] }

func NewStore(e *Engine) *Store {
	s := &Store{}
	s.Replace(e)
	return s
}
func (s *Store) Snapshot() *Engine { return s.current.Load() }
func (s *Store) Replace(e *Engine) {
	if e == nil {
		panic("nil snapshot")
	}
	s.current.Store(e)
}

// Update removes grants first, then adds grants, using tuple file syntax.
// The immutable policy index and untouched subject slices are shared.
// Concurrent writers retry against the most recent snapshot.
func (s *Store) Update(remove, add string) error {
	for {
		old := s.Snapshot()
		next := *old
		var copied [256]bool
		touched := map[key]bool{}
		edit := func(k key) map[key][]string {
			i := old.edges.slot(k)
			if !copied[i] {
				orig := old.edges.buckets[i]
				dst := make(map[key][]string, len(orig))
				for k, v := range orig {
					dst[k] = v
				}
				next.edges.buckets[i] = dst
				copied[i] = true
			}
			bucket := next.edges.buckets[i]
			if !touched[k] {
				bucket[k] = append([]string(nil), bucket[k]...)
				touched[k] = true
			}
			return bucket
		}
		if err := old.eachTuple(remove, func(k key, v string) {
			bucket := edit(k)
			current := bucket[k]
			out := current[:0]
			for _, a := range current {
				if a != v {
					out = append(out, a)
				}
			}
			for i := len(out); i < len(current); i++ {
				current[i] = ""
			}
			if len(out) == 0 {
				delete(bucket, k)
			} else {
				bucket[k] = out
			}
		}); err != nil {
			return err
		}
		if err := old.eachTuple(add, func(k key, v string) {
			bucket := edit(k)
			current := bucket[k]
			for _, a := range current {
				if a == v {
					return
				}
			}
			bucket[k] = append(current, v)
		}); err != nil {
			return err
		}
		next.prepare()
		if s.current.CompareAndSwap(old, &next) {
			return nil
		}
	}
}
