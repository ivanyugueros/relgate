package relgate

import (
	"fmt"
	"sync"
	"testing"
)

func TestUpdate(t *testing.T) {
	old, err := Compile("schema user doc read\nrelation doc v user\npermit p read doc when rel v", "user:a v doc:d")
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
