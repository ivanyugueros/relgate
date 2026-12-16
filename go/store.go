package relgate

import "sync/atomic"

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
		next.edges = make(map[key][]string, len(old.edges))
		for k, v := range old.edges {
			next.edges[k] = v
		}
		touched := map[key]bool{}
		edit := func(k key) []string {
			if !touched[k] {
				next.edges[k] = append([]string(nil), old.edges[k]...)
				touched[k] = true
			}
			return next.edges[k]
		}
		if err := old.eachTuple(remove, func(k key, v string) {
			current := edit(k)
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
				delete(next.edges, k)
			} else {
				next.edges[k] = out
			}
		}); err != nil {
			return err
		}
		if err := old.eachTuple(add, func(k key, v string) {
			current := edit(k)
			for _, a := range current {
				if a == v {
					return
				}
			}
			next.edges[k] = append(current, v)
		}); err != nil {
			return err
		}
		if s.current.CompareAndSwap(old, &next) {
			return nil
		}
	}
}
