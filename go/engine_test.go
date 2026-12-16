package relgate

import (
	"os"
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
		e, err := Compile(strings.ReplaceAll(w[0], ";", "\n"), strings.ReplaceAll(w[1], ";", "\n"))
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
