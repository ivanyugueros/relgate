package main

import (
	"context"
	"encoding/json"
	"fmt"
	pb "github.com/openfga/api/proto/openfga/v1"
	"github.com/openfga/language/pkg/go/transformer"
	"github.com/openfga/openfga/internal/graph"
	"github.com/openfga/openfga/pkg/storage"
	"github.com/openfga/openfga/pkg/storage/memory"
	"github.com/openfga/openfga/pkg/tuple"
	"github.com/openfga/openfga/pkg/typesystem"
	"os"
)

func migration() {
	const store = "01JZ2NW5ET0NWKN9ZVW8NNXQ8X"
	dsl, err := os.ReadFile("examples/migration/docs.fga")
	must(err)
	model := transformer.MustTransformDSLToProto(string(dsl))
	data, err := os.ReadFile("examples/migration/grants.json")
	must(err)
	var grants struct {
		TupleKeys []*pb.TupleKey `json:"tuple_keys"`
	}
	must(json.Unmarshal(data, &grants))
	writes := grants.TupleKeys
	ts, err := typesystem.NewAndValidate(context.Background(), model)
	must(err)
	ds := memory.New()
	defer ds.Close()
	ctx := storage.ContextWithRelationshipTupleReader(typesystem.ContextWithTypesystem(context.Background(), ts), ds)
	must(ds.Write(ctx, store, nil, writes))
	checker := graph.NewLocalChecker(graph.WithMaxResolutionDepth(100))
	defer checker.Close()

	for _, user := range []string{"user:1042", "user:2087", "user:3091", "user:outsider"} {
		for _, action := range []string{"read", "viewer", "editor"} {
			for _, doc := range []string{"doc:one", "doc:two", "doc:three"} {
				resp, err := checker.ResolveCheck(ctx, &graph.ResolveCheckRequest{StoreID: store, TupleKey: tuple.NewTupleKey(doc, action, user), RequestMetadata: graph.NewCheckRequestMetadata()})
				must(err)
				decision := "deny"
				if resp.GetAllowed() {
					decision = "allow"
				}
				fmt.Printf("%s %s %s|%s\n", user, action, doc, decision)
			}
		}
	}
}
