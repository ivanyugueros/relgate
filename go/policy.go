package relgate

import (
	"container/list"
	"sync"
)

// Request supplies the identity, operation, object and trusted facts for one decision.
type Request struct {
	Principal string            `json:"principal"`
	Action    string            `json:"action"`
	Resource  string            `json:"resource"`
	Attrs     map[string]string `json:"attributes"`
}

// Evaluate applies the same semantics as Check.
func (e *Engine) Evaluate(r Request) Decision {
	return e.Check(r.Principal, r.Action, r.Resource, r.Attrs)
}

// EvaluateBatch evaluates in input order on this snapshot. Each item starts
// with its own evaluation budget and may fail independently.
func (e *Engine) EvaluateBatch(requests []Request) []Decision {
	out := make([]Decision, len(requests))
	for i, r := range requests {
		out[i] = e.Evaluate(r)
	}
	return out
}

type policyEntry struct {
	source string
	policy *Policy
}

// PolicyCache retains compiled policies by exact source text in least-recently-used
// order. It is safe for concurrent calls and must not be copied after first use.
type PolicyCache struct {
	mu       sync.Mutex
	capacity int
	order    list.List
	entries  map[string]*list.Element
}

// NewPolicyCache bounds the number of entries. Zero disables caching.
// A negative capacity is a programming error.
func NewPolicyCache(capacity int) *PolicyCache {
	if capacity < 0 {
		panic("negative policy cache capacity")
	}
	return &PolicyCache{capacity: capacity, entries: make(map[string]*list.Element)}
}

func (c *PolicyCache) lookup(source string) *Policy {
	if elem := c.entries[source]; elem != nil {
		c.order.MoveToFront(elem)
		return elem.Value.(policyEntry).policy
	}
	return nil
}

// GetOrCompile returns a shared, read-only policy. Never overwrite the returned value.
// Cache only successful compilations and compile outside the lock
// so unrelated hits can proceed. Concurrent misses may do duplicate work.
func (c *PolicyCache) GetOrCompile(source string) (*Policy, error) {
	if c.capacity == 0 {
		return CompilePolicy(source)
	}
	c.mu.Lock()
	hit := c.lookup(source)
	c.mu.Unlock()
	if hit != nil {
		return hit, nil
	}
	p, err := CompilePolicy(source)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if hit := c.lookup(source); hit != nil {
		return hit, nil
	}
	if c.order.Len() == c.capacity {
		old := c.order.Remove(c.order.Back()).(policyEntry)
		delete(c.entries, old.source)
	}
	c.entries[source] = c.order.PushFront(policyEntry{source, p})
	return p, nil
}
