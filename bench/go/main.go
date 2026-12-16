// The nested module path lets this benchmark exercise OpenFGA's internal
// resolver directly. This harness is independent of the OpenFGA project.
package main

import (
	"context"
	"fmt"
	"github.com/ivanyugueros/relgate/go"
	pb "github.com/openfga/api/proto/openfga/v1"
	"github.com/openfga/language/pkg/go/transformer"
	"github.com/openfga/openfga/internal/graph"
	"github.com/openfga/openfga/pkg/storage"
	"github.com/openfga/openfga/pkg/storage/memory"
	"github.com/openfga/openfga/pkg/tuple"
	"github.com/openfga/openfga/pkg/typesystem"
	"os"
	"time"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func measure(name, scenario string, check func(int) bool) {
	n := 20000
	if scenario == "deep" {
		n = 500
	}
	for round := 0; round < 10; round++ {
		start := time.Now()
		for i := 0; i < n; i++ {
			if check(i&1) != (i&1 == 0) {
				panic("wrong decision")
			}
		}
		ns := float64(time.Since(start).Nanoseconds()) / float64(n)
		if round > 0 {
			fmt.Printf("%s,%s,%d,%.2f\n", name, scenario, round, ns)
		}
	}
}
func run(scenario, allowed string, writes ...*pb.TupleKey) {
	const store = "01JZ2NW5ET0NWKN9ZVW8NNXQ8X"
	members := "user"
	if scenario == "deep" {
		members += ", group#member"
	}
	model := transformer.MustTransformDSLToProto(`model
 schema 1.1
type user
type group
 relations
  define member: [` + members + `]
type doc
 relations
  define viewer: [` + allowed + `]`)
	ts, err := typesystem.NewAndValidate(context.Background(), model)
	must(err)
	ds := memory.New()
	defer ds.Close()
	ctx := storage.ContextWithRelationshipTupleReader(typesystem.ContextWithTypesystem(context.Background(), ts), ds)
	must(ds.Write(ctx, store, nil, writes))
	checker := graph.NewLocalChecker(graph.WithMaxResolutionDepth(100))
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
	policy, err := os.ReadFile("build/prepared.rg")
	must(err)
	edges, err := os.ReadFile("build/" + scenario + ".tuples")
	must(err)
	e, err = relgate.Compile(string(policy), string(edges))
	must(err)
	measure("Prepared Go", scenario, func(i int) bool {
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
	if os.Getenv("RELGATE_MIGRATION") == "1" {
		migration()
		return
	}
	if mode := os.Getenv("RELGATE_CHURN"); mode != "" {
		churn(mode)
		return
	}
	if os.Getenv("RELGATE_SCALE") == "1" {
		scale()
		return
	}
	run("direct", "user", tuple.NewTupleKey("doc:plan", "viewer", "user:alice"))
	run("group", "group#member", tuple.NewTupleKey("group:staff", "member", "user:alice"), tuple.NewTupleKey("doc:plan", "viewer", "group:staff#member"))
	writes := []*pb.TupleKey{tuple.NewTupleKey("group:g0", "member", "user:alice")}
	for i := 1; i < 50; i++ {
		writes = append(writes, tuple.NewTupleKey(fmt.Sprintf("group:g%d", i), "member", fmt.Sprintf("group:g%d#member", i-1)))
	}
	run("deep", "group#member", append(writes, tuple.NewTupleKey("doc:plan", "viewer", "group:g49#member"))...)
}
