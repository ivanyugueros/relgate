// Run from the Go module via bench/shared/run.py.
package main

import (
	"fmt"
	"os"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ivanyugueros/relgate/go"
)

const grant = "user:1042 member group:staff"

func read(file string) string {
	data, err := os.ReadFile(file)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func compile(policy, tuples string) *relgate.Engine {
	e, err := relgate.Compile(policy, tuples)
	if err != nil {
		panic(err)
	}
	return e
}

func check(e *relgate.Engine, user, doc string) relgate.Decision {
	d := e.Check(user, "read", doc, nil)
	if d.Error != "" {
		panic(d)
	}
	return d
}

// Single-writer experiment for one positive rule and a fixed staff fanout.
type edge struct{ user, doc string }
type view struct {
	engine    *relgate.Engine
	inherited map[edge]bool
}

func (v view) repair(fanout []string, tuple string, add bool) view {
	user, tail, ok := strings.Cut(tuple, " ")
	if !ok || tail != "member group:staff" {
		panic("unsupported delta")
	}
	next := make(map[edge]bool, len(v.inherited))
	for k := range v.inherited {
		next[k] = true
	}
	v.inherited = next
	for _, doc := range fanout {
		k := edge{user, doc}
		if add {
			v.inherited[k] = true
		} else {
			delete(v.inherited, k)
		}
	}
	return v
}

func (v view) decision(user, doc string) relgate.Decision {
	d := check(v.engine, user, doc)
	if !d.Allowed && v.inherited[edge{user, doc}] {
		return relgate.Decision{Allowed: true, Permits: []string{"p"}}
	}
	return d
}

func main() {
	mode := os.Args[1]
	policy, oracle := read(mode+".rg"), read("oracle.rg")
	tuples := read("data.tuples")
	docs := strings.Fields(read("docs"))
	var store *relgate.Store
	var latest atomic.Pointer[view]
	var fanout []string
	if mode == "incremental" {
		probe := compile(oracle, tuples+"user:probe member group:staff")
		for _, doc := range docs {
			if check(probe, "user:probe", doc).Allowed {
				fanout = append(fanout, doc)
			}
		}
		base := view{compile(policy, tuples), make(map[edge]bool)}
		initial := base.repair(fanout, grant, true)
		latest.Store(&initial)
	} else {
		store = relgate.NewStore(compile(policy, tuples+grant))
	}
	snapshot := func() view {
		if store == nil {
			return *latest.Load()
		}
		return view{engine: store.Snapshot()}
	}
	var observed atomic.Int64
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		var epoch int64
		for {
			select {
			case <-stop:
				return
			default:
			}
			pinned := snapshot()
			allowed := pinned.decision("user:1042", docs[0]).Allowed
			for _, doc := range docs[1:] {
				if pinned.decision("user:1042", doc).Allowed != allowed {
					panic("mixed snapshot")
				}
			}
			if allowed == (epoch%2 == 0) {
				epoch++
				observed.Store(epoch)
			}
		}
	}()
	wait := func(epoch int64) {
		for observed.Load() != epoch {
			runtime.Gosched()
		}
	}
	wait(1)
	for i := 0; i < 110; i++ {
		allow := i%2 == 1
		remove, add := grant, ""
		if allow {
			remove, add = add, remove
		}
		data := tuples + add
		old := snapshot()
		start := time.Now()
		if mode == "incremental" {
			next := old.repair(fanout, grant, allow)
			latest.Store(&next)
		} else if mode == "recompile" {
			store.Replace(compile(policy, data))
		} else if err := store.Update(remove, add); err != nil {
			panic(err)
		}
		write := time.Since(start)
		wait(int64(i) + 2)
		visible := time.Since(start)
		current, fresh := snapshot(), compile(oracle, data)
		for _, doc := range docs {
			if old.decision("user:1042", doc).Allowed == allow || current.decision("user:1042", doc).Allowed != allow {
				panic("stale grant")
			}
			for _, user := range []string{"user:1042", "user:u0", "user:none"} {
				if !reflect.DeepEqual(current.decision(user, doc), check(fresh, user, doc)) {
					panic("oracle mismatch")
				}
			}
		}
		if i >= 10 {
			fmt.Printf("%d,%d\n", write.Nanoseconds(), visible.Nanoseconds())
		}
	}
	close(stop)
	<-done
	fmt.Print(read("/proc/self/status"))
}
