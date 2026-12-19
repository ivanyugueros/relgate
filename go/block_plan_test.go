package relgate

import (
	"os"
	"strings"
	"testing"
)

func TestBlockBindingsAndRevocation(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile("../examples/documents." + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	cache := NewPolicyCache(1)
	plan, err := cache.GetOrCompile(read("rg"))
	if err != nil {
		t.Fatal(err)
	}
	hit, err := cache.GetOrCompile(read("rg"))
	if err != nil || hit != plan {
		t.Fatal("cache miss")
	}
	full, err := plan.Bind(read("tuples"))
	if err != nil {
		t.Fatal(err)
	}
	empty, err := plan.Bind("")
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore(full)
	q := Request{Principal: "User:1042", Action: "read", Resource: "Document:plan"}
	if !full.Evaluate(q).Allowed || empty.Evaluate(q).Allowed {
		t.Fatal("bindings crossed snapshots")
	}
	if err := store.Update("User:1042 member Group:research", "User:1042 read Document:plan"); err == nil || store.Snapshot() != full {
		t.Fatal("computed grant partially applied")
	}
	if err := store.Update("User:1042 member Group:research", ""); err != nil {
		t.Fatal(err)
	}
	if store.Snapshot().Evaluate(q).Allowed || !full.Evaluate(q).Allowed {
		t.Fatal("revocation or pinned snapshot failed")
	}
}

func TestBlockTypeOrder(t *testing.T) {
	src := "schema Demo { principal Employee {} resource Invoice { amount: Decimal } actions Invoice { read } tenant org }"
	e, err := Compile(src, "")
	if err != nil {
		t.Fatal(err)
	}
	if d := e.Check("Employee:1", "read", "Invoice:1", map[string]string{"resource.amount": "NaN"}); d.Error != "tenant mismatch" {
		t.Fatal(d)
	}
	for _, bad := range []string{"schema Demo {", strings.Repeat("x ", 4), "schema Demo { resource R { relations { a: } } }"} {
		if _, err := CompilePolicy(bad); err == nil {
			t.Fatal("accepted malformed schema")
		}
	}
}

func BenchmarkBilling(b *testing.B) {
	p, _ := os.ReadFile("../examples/billing.rg")
	data, _ := os.ReadFile("../examples/billing.tuples")
	src, tuples := string(p), string(data)
	plan, err := CompilePolicy(src)
	if err != nil {
		b.Fatal(err)
	}
	e, err := plan.Bind(tuples)
	if err != nil {
		b.Fatal(err)
	}
	q := Request{"Employee:1042", "approve", "Invoice:2026-001", map[string]string{"principal.department": "finance", "resource.department": "finance", "resource.amount": "8500.75", "principal.suspended": "false", "context.mfa": "true"}}
	b.Run("Compile", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := CompilePolicy(src); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Bind", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := plan.Bind(tuples); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Evaluate", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if !e.Evaluate(q).Allowed {
				b.Fatal("unexpected denial")
			}
		}
	})
}
