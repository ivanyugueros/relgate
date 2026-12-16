package main

import (
	"os"
	"strings"
	"testing"

	relgate "github.com/ivanyugueros/relgate/go"
	"google.golang.org/protobuf/encoding/protojson"
)

func TestProjection(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile("../../../../examples/migration/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	model, tuples := read("conditional.fga"), read("conditional.json")
	dsl, err := compile(model, tuples, "user", "doc")
	if err != nil {
		t.Fatal(err)
	}
	proto, err := modelFrom(model)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := protojson.Marshal(proto)
	if err != nil {
		t.Fatal(err)
	}
	converted, err := compile(raw, tuples, "user", "doc")
	if err != nil || converted != dsl {
		t.Fatal("model JSON mismatch", err)
	}
	e, err := relgate.Compile(dsl, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id, doc, flag string
		want          bool
	}{
		{"unlisted", "one", "true", true}, {"2087", "one", "true", false}, {"2087", "two", "false", false}, {"2087", "two", "true", true}, {"1042", "two", "false", true}, {"new", "two", "true", false}, {"new", "missing", "true", false},
	} {
		d := e.Check("user:"+c.id, "read", "doc:"+c.doc, map[string]string{"context.mfa": c.flag})
		if d.Error != "" || d.Allowed != c.want {
			t.Fatal(c, d)
		}
	}
	for _, bad := range []string{"{}", strings.Replace(string(tuples), "user:*", "user:x", 1), strings.Replace(string(tuples), "verified", "missing", 1)} {
		if out, err := compile(model, []byte(bad), "user", "doc"); err == nil || out != "" {
			t.Fatal("accepted bad tuple input", bad)
		}
	}
}
