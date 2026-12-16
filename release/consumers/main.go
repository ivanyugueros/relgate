package main

import (
	"os"

	"github.com/ivanyugueros/relgate/go"
)

func main() {
	data, err := os.ReadFile("docs.json")
	if err != nil {
		panic(err)
	}
	engine, err := relgate.CompileJSON(string(data))
	if err != nil {
		panic(err)
	}
	read := func(id string) relgate.Request {
		return relgate.Request{
			Principal: id, Action: "read", Resource: "doc:plan",
			Attrs: map[string]string{"principal.tenant": "x", "resource.tenant": "x", "context.mfa": "true"},
		}
	}
	ds := engine.EvaluateBatch([]relgate.Request{read("user:1042"), read("user:2087")})
	if len(ds) != 2 || !ds[0].Allowed || ds[0].Error != "" || ds[1].Allowed ||
		ds[1].Error != "" || len(ds[1].Forbids) != 1 || ds[1].Forbids[0] != "blocked" {
		panic("unexpected decisions")
	}
}
