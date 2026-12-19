package relgate

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestConformance(t *testing.T) {
	file := os.Getenv("RELGATE_CASES")
	if file == "" {
		file = "../tests/cases.txt"
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.HasPrefix(line, "//") {
			continue
		}
		w := strings.Split(strings.TrimSuffix(line, "\r"), "|")
		var e *Engine
		var err error
		if doc, ok := strings.CutPrefix(w[0], "json:"); ok {
			e, err = CompileJSON(doc)
		} else {
			e, err = Compile(strings.NewReplacer(";", "\n", "~", "|").Replace(w[0]), strings.ReplaceAll(w[1], ";", "\n"))
		}
		var got string
		if err != nil {
			got = "reject|||" + err.Error()
		} else {
			q := strings.Fields(w[2])
			attrs := map[string]string{}
			for _, a := range strings.Fields(w[3]) {
				k, v, _ := strings.Cut(a, "=")
				attrs[k] = v
			}
			d := e.Check(q[0], q[1], q[2], attrs)
			if !reflect.DeepEqual(d, e.Explain(q[0], q[1], q[2], attrs).Decision) {
				t.Fatalf("line %d: check and explanation disagree", i+1)
			}
			r := Request{q[0], q[1], q[2], attrs}
			if !reflect.DeepEqual(d, e.Evaluate(r)) || !reflect.DeepEqual([]Decision{d, d}, e.EvaluateBatch([]Request{r, r})) {
				t.Fatalf("line %d: check and batch disagree", i+1)
			}
			result := "deny"
			if d.Allowed {
				result = "allow"
			}
			got = strings.Join([]string{result, strings.Join(d.Permits, ","), strings.Join(d.Forbids, ","), d.Error}, "|")
		}
		if want := strings.Join(w[4:], "|"); got != want {
			t.Errorf("line %d: got %s want %s", i+1, got, want)
		}
	}
}

func TestJSON(t *testing.T) {
	read := func(file string) string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	e, err := CompileJSON(read("../examples/docs.json"))
	if err != nil {
		t.Fatal(err)
	}
	attrs := map[string]string{"principal.tenant": "acme", "resource.tenant": "acme", "context.mfa": "true"}
	if !e.Check("user:1042", "read", "doc:plan", attrs).Allowed {
		t.Fatal("expected inherited viewer")
	}
	d := e.Check("user:2087", "read", "doc:plan", attrs)
	if d.Allowed || strings.Join(d.Permits, ",") != "read_docs" || strings.Join(d.Forbids, ",") != "blocked" {
		t.Fatal(d)
	}
	for _, line := range strings.Split(strings.TrimSpace(read("../tests/invalid-json.txt")), "\n") {
		if _, err := CompileJSON(line); err == nil {
			t.Errorf("accepted %s", line)
		}
	}
}

func TestTypedJSON(t *testing.T) {
	read := func(file string) string {
		b, err := os.ReadFile("../examples/" + file)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	doc, err := TypedJSON(read("typed.rg"), read("docs.tuples"))
	if err != nil {
		t.Fatal(err)
	}
	p, tu, err := SnapshotText(doc)
	if err != nil {
		t.Fatal(err)
	}
	again, err := TypedJSON(p, tu)
	if err != nil || doc != again {
		t.Fatal("unstable round trip", err)
	}
	e, err := CompileJSON(read("typed-v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	attrs := map[string]string{"principal.tenant": "a", "resource.tenant": "a", "context.mfa": "false", "context.level": "5"}
	if !e.Check("user:1042", "read", "doc:plan", attrs).Allowed || e.Check("user:2087", "read", "doc:plan", attrs).Allowed {
		t.Fatal("v2 disjunction or forbid")
	}
}

func TestPreparedUpdates(t *testing.T) {
	data, err := os.ReadFile("../tests/updates.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, cap := range []string{"1", "100"} {
		for _, limit := range []string{"4", "100"} {
			policy := "limit " + limit + "\nderive doc v member from parent\npermit p read doc when rel v"
			e, err := Compile("prepare doc:a v "+cap+"\nprepare doc:b v "+cap+"\n"+policy, "")
			if err != nil {
				t.Fatal(err)
			}
			store := NewStore(e)
			var tuples []string
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				remove, add, _ := strings.Cut(line, "|")
				found := false
				for i, t := range tuples {
					if t == remove {
						tuples = append(tuples[:i], tuples[i+1:]...)
						break
					}
				}
				for _, t := range tuples {
					if t == add {
						found = true
					}
				}
				if add != "" && !found {
					tuples = append(tuples, add)
				}
				if err := store.Update(remove, add); err != nil {
					t.Fatal(err)
				}
				fresh, err := Compile(policy, strings.Join(tuples, "\n"))
				if err != nil {
					t.Fatal(err)
				}
				for _, doc := range []string{"doc:a", "doc:b"} {
					for _, user := range []string{"user:a", "user:b", "user:c"} {
						got := store.Snapshot().Check(user, "read", doc, nil)
						want := fresh.Check(user, "read", doc, nil)
						if !reflect.DeepEqual(got, want) {
							t.Fatalf("%s %s %s: %+v want %+v", line, doc, user, got, want)
						}
					}
				}
			}
		}
	}
}

func TestPinnedReaders(t *testing.T) {
	const grant = "user:a member group:g"
	e, err := Compile("prepare doc:a v 100\nprepare doc:b v 100\npermit p read doc when rel v", grant+"\ngroup:g#member v doc:a")
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore(e)
	cold := key{"doc:b", "v"}
	for i := 0; i < 100; i++ {
		pinned := store.Snapshot()
		done := make(chan error, 1)
		go func() { done <- store.Update(grant, "") }()
		for j := 0; j < 20; j++ {
			store.Snapshot().Check("user:a", "read", "doc:a", nil)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		next := store.Snapshot()
		if next.prepared[cold] == nil || next.prepared[cold] != pinned.prepared[cold] || !pinned.Check("user:a", "read", "doc:a", nil).Allowed || next.Check("user:a", "read", "doc:a", nil).Allowed {
			t.Fatal("incorrect snapshot after revocation")
		}
		if err := store.Update("", grant); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInvalidBlocks(t *testing.T) {
	data, err := os.ReadFile("../tests/invalid-blocks.txt")
	if err != nil {
		t.Fatal(err)
	}
	for i, src := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if _, err := CompilePolicy(src); err == nil {
			t.Errorf("accepted invalid block line %d: %s", i+1, src)
		}
	}
}
