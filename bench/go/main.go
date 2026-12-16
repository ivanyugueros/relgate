// The nested module path lets this benchmark exercise OpenFGA's internal
// resolver directly. This harness is independent of the OpenFGA project.
package main

import (
	"context"
	"fmt"
	pb "github.com/openfga/api/proto/openfga/v1"
	"github.com/openfga/language/pkg/go/transformer"
	"github.com/openfga/openfga/internal/graph"
	"github.com/openfga/openfga/pkg/storage"
	"github.com/openfga/openfga/pkg/storage/memory"
	"github.com/openfga/openfga/pkg/tuple"
	"github.com/openfga/openfga/pkg/typesystem"
	"os"
	"relgate"
	"time"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func measure(name, scenario string, check func(int) bool) {
	for round := 0; round < 10; round++ {
		start := time.Now()
		for i := 0; i < 20000; i++ {
			if check(i&1) != (i&1 == 0) {
				panic("wrong decision")
			}
		}
		ns := float64(time.Since(start).Nanoseconds()) / 20000
		if round > 0 {
			fmt.Printf("%s,%s,%d,%.2f\n", name, scenario, round, ns)
		}
	}
}
func run(scenario, allowed string, writes ...*pb.TupleKey) {
	const store = "01JZ2NW5ET0NWKN9ZVW8NNXQ8X"
	model := transformer.MustTransformDSLToProto(`model
 schema 1.1
type user
type group
 relations
  define member: [user]
type doc
 relations
  define viewer: [` + allowed + `]`)
	ts, err := typesystem.NewAndValidate(context.Background(), model)
	must(err)
	ds := memory.New()
	defer ds.Close()
	ctx := storage.ContextWithRelationshipTupleReader(typesystem.ContextWithTypesystem(context.Background(), ts), ds)
	must(ds.Write(ctx, store, nil, writes))
	checker := graph.NewLocalChecker()
	defer checker.Close()
	users := []string{"user:alice", "user:bob"}
	keys := []*pb.TupleKey{tuple.NewTupleKey("doc:plan", "viewer", users[0]), tuple.NewTupleKey("doc:plan", "viewer", users[1])}
	doc, err := os.ReadFile("bench/" + scenario + ".json")
	must(err)
	e, err := relgate.CompileJSON(string(doc))
	must(err)
	measure("Relgate Go", scenario, func(i int) bool {
		d := e.Check(users[i], "read", "doc:plan", nil)
		if d.Error != "" {
			panic(d.Error)
		}
		return d.Allowed
	})
	measure("OpenFGA", scenario, func(i int) bool {
		resp, err := checker.ResolveCheck(ctx, &graph.ResolveCheckRequest{StoreID: store, TupleKey: keys[i], RequestMetadata: graph.NewCheckRequestMetadata()})
		must(err)
		return resp.GetAllowed()
	})
}
func main() {
	run("direct", "user", tuple.NewTupleKey("doc:plan", "viewer", "user:alice"))
	run("group", "group#member", tuple.NewTupleKey("group:staff", "member", "user:alice"), tuple.NewTupleKey("doc:plan", "viewer", "group:staff#member"))
}
