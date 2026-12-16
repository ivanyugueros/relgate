// Local resolver benchmark over the same grants as the native evaluators.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	relgate "github.com/ivanyugueros/relgate/go"
	pb "github.com/openfga/api/proto/openfga/v1"
	"github.com/openfga/language/pkg/go/transformer"
	"github.com/openfga/openfga/internal/graph"
	"github.com/openfga/openfga/pkg/storage"
	"github.com/openfga/openfga/pkg/storage/memory"
	"github.com/openfga/openfga/pkg/storage/migrate"
	"github.com/openfga/openfga/pkg/storage/sqlcommon"
	"github.com/openfga/openfga/pkg/storage/sqlite"
	"github.com/openfga/openfga/pkg/tuple"
	"github.com/openfga/openfga/pkg/typesystem"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func read(name string) string {
	data, err := os.ReadFile(name)
	must(err)
	return strings.TrimSpace(string(data))
}
func main() {
	const store = "01JZ2NW5ET0NWKN9ZVW8NNXQ8X"
	ctx := context.Background()
	model := transformer.MustTransformDSLToProto(`model
 schema 1.1
type user
type doc
 relations
  define viewer: [user]
  define blocked: [user]
  define read: viewer but not blocked`)
	ts, err := typesystem.NewAndValidate(ctx, model)
	must(err)
	var keys, writes []*pb.TupleKey
	var expected []bool
	grants := read("grants.tuples")
	for _, line := range strings.Split(grants, "\n") {
		f := strings.Fields(line)
		writes = append(writes, tuple.NewTupleKey(f[2], f[1], f[0]))
	}
	for _, line := range strings.Split(read("requests.tsv"), "\n") {
		f := strings.Fields(line)
		keys = append(keys, tuple.NewTupleKey(f[1], "read", f[0]))
		expected = append(expected, f[2] == "allow")
	}
	run := func(name string, check func(*pb.TupleKey) bool) {
		// The full first pass is untimed preflight and warmup.
		for trial := 0; trial <= 5; trial++ {
			samples := make([]int64, len(keys))
			for i, key := range keys {
				start := time.Now()
				allowed := check(key)
				samples[i] = time.Since(start).Nanoseconds()
				if allowed != expected[i] {
					panic(fmt.Sprintf("%s mismatch at %v", name, key))
				}
			}
			if trial == 0 {
				continue
			}
			sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
			n := len(samples)
			fmt.Printf("%s,%d,%d,%d,%d,%d\n", name, trial, n, samples[n/2-1], samples[(95*n-1)/100], samples[(99*n-1)/100])
		}
	}
	engine, err := relgate.Compile(read("policy.rg"), grants)
	must(err)
	run("Relgate Go", func(k *pb.TupleKey) bool {
		d := engine.Check(k.User, k.Relation, k.Object, nil)
		if d.Error != "" {
			panic(d.Error)
		}
		return d.Allowed
	})
	dir, err := os.MkdirTemp(".", "sqlite-")
	must(err)
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "auth.db")
	must(migrate.RunMigrations(migrate.MigrationConfig{Engine: "sqlite", URI: path, Timeout: time.Minute}))
	open := func() storage.OpenFGADatastore {
		ds, err := sqlite.New(path, sqlcommon.NewConfig())
		must(err)
		return ds
	}
	for _, name := range []string{"OpenFGA memory", "OpenFGA SQLite"} {
		var ds storage.OpenFGADatastore
		if name == "OpenFGA memory" {
			ds = memory.New()
		} else {
			ds = open()
		}
		for i := 0; i < len(writes); i += 100 {
			must(ds.Write(ctx, store, nil, writes[i:min(i+100, len(writes))]))
		}
		if name == "OpenFGA SQLite" {
			// Prove the tuples persisted across close and reopen before any checks.
			ds.Close()
			ds = open()
		}
		bound := storage.ContextWithRelationshipTupleReader(typesystem.ContextWithTypesystem(ctx, ts), ds)
		checker := graph.NewLocalChecker()
		run(name, func(k *pb.TupleKey) bool {
			r, err := checker.ResolveCheck(bound, &graph.ResolveCheckRequest{StoreID: store, TupleKey: k, RequestMetadata: graph.NewCheckRequestMetadata()})
			must(err)
			if r == nil {
				panic("nil resolution")
			}
			return r.GetAllowed()
		})
		checker.Close()
		ds.Close()
	}
}
