package relgate

import (
	"os"
	"reflect"
	"sync"
	"testing"
)

func TestPolicyLRU(t *testing.T) {
	const a = "permit a read doc"
	const b = "forbid b read doc"
	const c = "permit c read doc"
	cache := NewPolicyCache(2)
	get := func(source string) *Policy {
		t.Helper()
		p, err := cache.GetOrCompile(source)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	first, second := get(a), get(b)
	if get(a) != first {
		t.Fatal("cache hit replaced policy")
	}
	if p, err := cache.GetOrCompile("bad"); err == nil || p != nil || len(cache.entries) != 2 {
		t.Fatal("invalid source admitted")
	}
	get(c)
	if get(a) != first || get(b) == second {
		t.Fatal("wrong LRU eviction")
	}
	cache = NewPolicyCache(0)
	if get(a) == get(a) {
		t.Fatal("disabled cache reused policy")
	}
}

func TestPolicyBatch(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile("../examples/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	source := "prepare doc:plan viewer 100\n" + read("models.rg")
	grants := read("models.tuples")
	p, err := CompilePolicy(source)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := p.Bind(grants)
	if err != nil {
		t.Fatal(err)
	}
	if bad, err := p.Bind(grants + "bad"); err == nil || bad != nil {
		t.Fatal("accepted partial binding")
	}
	empty, err := p.Bind("")
	if err != nil {
		t.Fatal(err)
	}
	ok := Request{"user:1042", "publish", "doc:plan", map[string]string{"context.mfa": "true"}}
	blocked := ok
	blocked.Principal = "user:2087"
	missing := ok
	missing.Attrs = nil
	off := ok
	off.Attrs = map[string]string{"context.mfa": "false"}
	requests := []Request{ok, blocked, missing, {}, off, ok}
	got := bound.EvaluateBatch(requests)
	if len(got) != len(requests) || !got[0].Allowed || got[1].Allowed || len(got[1].Forbids) != 1 || got[2].Error != "missing attribute" || got[3].Error != "invalid request" || got[4].Allowed || !got[5].Allowed {
		t.Fatal(got)
	}
	for i, r := range requests {
		if !reflect.DeepEqual(got[i], bound.Check(r.Principal, r.Action, r.Resource, r.Attrs)) {
			t.Fatal(i)
		}
	}
	if len(bound.EvaluateBatch(nil)) != 0 || empty.Evaluate(ok).Allowed {
		t.Fatal("unexpected empty batch or leaked grants")
	}
	store := NewStore(bound)
	if err := store.Update("user:1042 member role:writer", ""); err != nil {
		t.Fatal(err)
	}
	if store.Snapshot().EvaluateBatch(requests)[0].Allowed || !bound.Evaluate(ok).Allowed {
		t.Fatal("revocation crossed snapshot boundary")
	}
}

func TestConcurrentPolicyBindings(t *testing.T) {
	cache := NewPolicyCache(1)
	const source = "limit 3\nprepare doc:p v 20\npermit a read doc when rel v"
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(allow bool) {
			defer wg.Done()
			p, err := cache.GetOrCompile(source)
			if err != nil {
				t.Error(err)
				return
			}
			data := "user:1 v doc:p"
			if !allow {
				data = ""
			}
			e, err := p.Bind(data)
			if err != nil {
				t.Error(err)
				return
			}
			r := Request{"user:1", "read", "doc:p", nil}
			for _, d := range e.EvaluateBatch([]Request{r, r}) {
				if d.Allowed != allow || d.Error != "" {
					t.Error(d)
				}
			}
		}(i%2 == 0)
	}
	wg.Wait()
}

// Compare policy compilation, cached reloads and hot requests independently.
func BenchmarkPolicyLifecycle(b *testing.B) {
	data, err := os.ReadFile("../examples/models.rg")
	if err != nil {
		b.Fatal(err)
	}
	source := string(data)
	data, err = os.ReadFile("../examples/models.tuples")
	if err != nil {
		b.Fatal(err)
	}
	tuples := string(data)
	cache := NewPolicyCache(1)
	policy, err := cache.GetOrCompile(source)
	if err != nil {
		b.Fatal(err)
	}
	engine, err := policy.Bind(tuples)
	if err != nil {
		b.Fatal(err)
	}
	r := Request{"user:1042", "publish", "doc:plan", map[string]string{"context.mfa": "true"}}
	b.Run("compile_and_bind", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := Compile(source, tuples); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("cache_hit_and_bind", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			p, err := cache.GetOrCompile(source)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := p.Bind(tuples); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("evaluate", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if !engine.Evaluate(r).Allowed {
				b.Fatal("unexpected deny")
			}
		}
	})
	requests := make([]Request, 64)
	for i := range requests {
		requests[i] = r
	}
	b.Run("batch_64", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			results := engine.EvaluateBatch(requests)
			if len(results) != 64 || !results[63].Allowed {
				b.Fatal("unexpected batch")
			}
		}
	})
}
