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
	"google.golang.org/protobuf/types/known/structpb"
	"os"
)

func migration() {
	const store = "01JZ2NW5ET0NWKN9ZVW8NNXQ8X"
	file, grantsFile := "docs.fga", "grants.json"
	conditional := os.Getenv("RELGATE_CONDITIONAL") != ""
	if conditional {
		file = "conditional.fga"
		grantsFile = "conditional.json"
	}
	dsl, err := os.ReadFile("examples/migration/" + file)
	must(err)
	model := transformer.MustTransformDSLToProto(string(dsl))
	data, err := os.ReadFile("examples/migration/" + grantsFile)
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

	if conditional {
		for _, user := range []string{"user:1042", "user:2087", "user:outsider"} {
			for _, doc := range []string{"doc:one", "doc:two", "doc:three"} {
				for _, flag := range []bool{false, true} {
					input, err := structpb.NewStruct(map[string]any{"mfa": flag})
					must(err)
					resp, err := checker.ResolveCheck(ctx, &graph.ResolveCheckRequest{StoreID: store, TupleKey: tuple.NewTupleKey(doc, "read", user), Context: input, RequestMetadata: graph.NewCheckRequestMetadata()})
					must(err)
					result := "deny"
					if resp.GetAllowed() {
						result = "allow"
					}
					fmt.Printf("%s read %s context.mfa=%t|%s\n", user, doc, flag, result)
				}
			}
		}
		return
	}
	for _, user := range []string{"user:1042", "user:2087", "user:3091", "user:outsider"} {
		for _, action := range []string{"read", "viewer", "editor", "download", "review"} {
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
