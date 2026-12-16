# Revoking access through a shared group

One membership change affects 16 prepared documents. Each document has 256 direct viewers and inherits access from the same division. The division includes the staff group. A writer alternately removes and restores `user:1042 member group:staff` while a concurrent reader checks all 16 documents.

Run from the repository root on Linux with Python 3.9+, Make and the repository's Rust, Go and JDK toolchains.

```sh
make rust go jvm
python3 bench/shared/run.py
```

The runner writes generated inputs, drivers and new measurements to `build/shared/`. To validate and summarize the [saved measurements](results.csv) without compiling anything, run `python3 bench/shared/run.py bench/shared/results.csv`.

## Strategies

- **Recompile** compiles the original prepared policy with the full updated tuple set and replaces the store snapshot.
- **Selective** applies the membership delta through the store. All 16 wide viewer indexes depend on this group, so all 16 need rebuilding.
- **Partitioned** uses the same store update on a manually rewritten policy. It prepares direct viewers and inherited members separately and permits either. Only the 16 narrower inherited indexes depend on group membership. The direct viewer indexes can be reused.
- **Incremental** is a benchmark-only index specialized to this fixture. Before timing, a fresh principal with only a staff membership reveals the documents reached through staff. A prepared engine holds the graph without that membership. The single writer copies a set of inherited `(user, document)` pairs, adds or removes one pair per affected document and publishes the new immutable view. Each reader checks the base engine and also recognizes a match in the set as permit `p`. The timer includes the set copy, fanout and publication. It excludes probe and base construction.

The incremental experiment requires a fixed topology, one changing group, a single positive rule and unlimited evaluation. It bypasses general tuple validation and dependency tracking. Copying costs grow with the number of inherited pairs, which never exceeds 16 here. Forbids, changed parents, changing paths through cycles, budgets and concurrent writers would require more logic. This is a feasibility measurement only. The production engine is unchanged.

Partitioning doubles the root count and can add a second relation check. It changes the meaning of `viewer` for other rules and can change evaluation budget consumption. This experiment checks read decisions on this fixture without an evaluation limit. General rewrite equivalence remains unproven.

## What the timers capture

Each process performs 10 warmup changes followed by 50 revocations and 50 restorations. The reader pins one snapshot per pass and rejects mixed decisions. The writer waits for the reader to see the initial grant and then each state transition before making another change.

- **Write** measures the update or compile-and-replace call, including publication. Tuple text construction precedes timing.
- **Revocation visibility** starts at the same instant and ends when the writer observes the reader's acknowledgment of a complete denied pass. This upper bound includes scheduling and synchronization within one process.
- **Peak RSS** comes from Linux `VmHWM` at the end of each run. It includes runtime, warmup, reader and correctness checks. It cannot isolate index memory.

After every update including warmup, the writer checks the old pinned grant, the new grant and the full decisions for three principals on every document against a fresh unprepared compilation of the original policy. These checks occur outside both timers and can affect later garbage collection. The separate `make rust go jvm` production conformance runs replay [cyclic memberships, parent changes and reordered subjects](../../tests/updates.txt) with varying preparation caps and evaluation limits. Those tests exercise the production store only.

## Sample run

Linux, AMD EPYC 9V74, four CPUs of quota, Rust 1.85.1 optimized, Go 1.26.12 with GOMAXPROCS=4, OpenJDK 21.0.13 with a 512 MiB heap maximum. One process per row on a shared host. Nearest-rank percentiles use 100 writes and 50 revocations per row, so revocation p99 is the slowest observed sample.

| Runtime | Mode | Write p50/p95/p99 (µs) | Revocation visibility p50/p95/p99 (µs) | Peak RSS (MiB) |
|---|---|---:|---:|---:|
| Rust | recompile | 1601.8/2532.9/2544.5 | 1631.9/2549.9/2564.3 | 3.3 |
| Rust | selective | 619.7/687.3/696.0 | 642.9/5466.3/13026.2 | 3.2 |
| Rust | partitioned | 82.7/107.2/117.4 | 100.4/4257.2/19151.7 | 2.7 |
| Rust | incremental | 2.8/4.9/5.8 | 1372.1/20508.5/26603.8 | 2.7 |
| Go | recompile | 3768.2/15253.8/29492.9 | 3999.2/22030.7/29571.4 | 9.5 |
| Go | selective | 542.4/2451.0/5897.3 | 691.8/2542.5/4064.8 | 8.7 |
| Go | partitioned | 45.9/150.8/870.7 | 61.3/279.8/3592.1 | 10.1 |
| Go | incremental | 3.8/10.1/284.0 | 19.3/290.7/3096.9 | 9.1 |
| JVM | recompile | 5367.9/20091.5/27499.8 | 6229.5/25883.8/39416.4 | 287.7 |
| JVM | selective | 482.4/942.4/2610.9 | 619.8/17606.3/21522.7 | 236.4 |
| JVM | partitioned | 195.0/407.1/532.2 | 342.7/2640.3/12067.1 | 236.1 |
| JVM | incremental | 49.0/362.1/900.2 | 102.0/19601.9/22376.3 | 221.9 |

The incremental experiment produced the lowest median write time in every runtime. Reader visibility varied substantially. Rust median revocation visibility rose from 642.9 µs with selective rebuilding to 1,372.1 µs with the experimental index, despite a 2.8 µs median write. The JVM's slowest observed revocation also took longer than with selective rebuilding. Repeated trials under representative read load and explicit read latency measurements are needed before adopting a default change.
