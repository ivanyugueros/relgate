package relgate

import (
	"fmt"
	"sync"
	"testing"
)

func TestUpdate(t *testing.T) {
	old, err := Compile("schema user doc read\nrelation doc v user\nprepare doc:d v 100\npermit p read doc when rel v", "user:a v doc:d")
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(old)
	if s.Update("user:a v doc:d", "bot:b v doc:d") == nil || s.Snapshot() != old {
		t.Fatal("partial publication")
	}
	if err = s.Update("user:a v doc:d", "user:b v doc:d"); err != nil {
		t.Fatal(err)
	}
	if !old.Check("user:a", "read", "doc:d", nil).Allowed || s.Snapshot().Check("user:a", "read", "doc:d", nil).Allowed {
		t.Fatal("revocation")
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := s.Update("", fmt.Sprintf("user:u%d v doc:d", i)); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	for i := 0; i < 32; i++ {
		if !s.Snapshot().Check(fmt.Sprintf("user:u%d", i), "read", "doc:d", nil).Allowed {
			t.Fatal("lost update", i)
		}
	}
}

func TestPreparedRevocationAcrossFallback(t *testing.T) {
	const policy = "schema user doc read\nrelation group member user\nrelation doc v group#member\ncomputed doc read\nprepare doc:d read 3\nderive doc read v\npermit p read doc when rel read"
	e, err := Compile(policy, "group:g#member v doc:d\nuser:a member group:g")
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(e)
	check := func(wantPrepared, alice, bob bool) {
		t.Helper()
		snapshot := s.Snapshot()
		if (len(snapshot.prepared) == 1) != wantPrepared {
			t.Fatal("wrong preparation mode")
		}
		for user, want := range map[string]bool{"user:a": alice, "user:b": bob} {
			if d := snapshot.Check(user, "read", "doc:d", nil); d.Error != "" || d.Allowed != want {
				t.Fatal(user, d)
			}
		}
	}
	check(true, true, false)
	if err := s.Update("", "user:b member group:g"); err != nil {
		t.Fatal(err)
	}
	check(false, true, true)
	if err := s.Update("user:a member group:g", ""); err != nil {
		t.Fatal(err)
	}
	check(true, false, true)
	if err := s.Update("user:b member group:g", "user:a read doc:d"); err == nil {
		t.Fatal("computed grant")
	}
	check(true, false, true)
}
