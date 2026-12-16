package main

import (
	"fmt"
	"github.com/ivanyugueros/relgate/go"
	"os"
	"sort"
	"sync"
	"time"
)

func scale() {
	policy, err := os.ReadFile("build/scale.rg")
	must(err)
	tuples, err := os.ReadFile("build/scale.tuples")
	must(err)
	start := time.Now()
	e, err := relgate.Compile(string(policy), string(tuples))
	must(err)
	compile := time.Since(start)
	users := []string{"user:alice", "user:bob"}
	for _, workers := range []int{1, 4, 1000} {
		const n = 100000
		samples := make([]int64, n)
		var ready, done sync.WaitGroup
		ready.Add(workers)
		done.Add(workers)
		gate := make(chan struct{})
		for worker := 0; worker < workers; worker++ {
			go func() {
				defer done.Done()
				ready.Done()
				<-gate
				for j := 0; j < n/workers; j++ {
					i := worker*n/workers + j
					t := time.Now()
					d := e.Check(users[i%2], "read", "doc:plan", nil)
					samples[i] = time.Since(t).Nanoseconds()
					if d.Error != "" || d.Allowed != (i%2 == 0) {
						panic(d)
					}
				}
			}()
		}
		ready.Wait()
		start := time.Now()
		close(gate)
		done.Wait()
		elapsed := time.Since(start)
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		fmt.Printf("Go,%d,%d,%.0f,%d,%d,%d,%d,%d\n", workers, compile.Milliseconds(), n/elapsed.Seconds(), samples[n/2-1], samples[n*95/100-1], samples[n*99/100-1], samples[n*999/1000-1], samples[n-1])
	}
}
