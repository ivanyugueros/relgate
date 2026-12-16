package main

import (
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/ivanyugueros/relgate/go"
)

func churn(mode string) {
	p, err := os.ReadFile("build/scale.rg")
	must(err)
	file := "build/scale.tuples"
	if os.Getenv("SHAPE") == "wide" {
		file = "build/wide.tuples"
	}
	t, err := os.ReadFile(file)
	must(err)
	policy, tuples := string(p), string(t)
	if mode == "prepared" {
		policy = "prepare doc:plan viewer 100000\n" + policy
	}
	start := time.Now()
	e, err := relgate.Compile(policy, tuples)
	must(err)
	store := relgate.NewStore(e)
	fmt.Println(time.Since(start).Milliseconds())
	users := []string{"user:alice", "user:bob"}
	const grant = "user:alice member group:g0"
	for _, op := range []string{"update", "check"} {
		n := 20000
		if op == "update" {
			n = 1000
		}
		samples := make([]int64, n)
		start = time.Now()
		for i := range samples {
			user, expected := users[i%2], i%2 == 0
			begin := time.Now()
			if op == "update" {
				if i%2 == 0 {
					must(store.Update(grant, ""))
				} else {
					must(store.Update("", grant))
				}
				samples[i] = time.Since(begin).Nanoseconds()
				user, expected = users[0], i%2 == 1
			}
			d := store.Snapshot().Check(user, "read", "doc:plan", nil)
			if op == "check" {
				samples[i] = time.Since(begin).Nanoseconds()
			}
			if d.Error != "" || d.Allowed != expected {
				panic(d)
			}
		}
		rate := float64(n) / time.Since(start).Seconds()
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		fmt.Printf("%s,%s,%d,%.0f,%d,%d,%d,%d\n", mode, op, n, rate, samples[n/2-1], samples[n*95/100-1], samples[n*99/100-1], samples[n-1])
	}
}
