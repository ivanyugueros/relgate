# Authorization measurements

These local runs use Linux x86-64 on a shared AMD EPYC 9V74 VM with a four-CPU quota and 16 GiB memory limit. Toolchains were Rust 1.85.1 in release mode, Go 1.26.12 with GOMAXPROCS=4 and OpenJDK 21.0.13. Every check verifies its decision and aborts on unexpected errors. There is no network, external database or cross-request decision cache. Compilation and fixture loading are outside the check timer.

## Comparison with Cedar and OpenFGA

One caller alternates allowed and denied read requests for the same document. The authorized account receives access [directly](direct.json), via [one group](group.json), or via a [chain of 50 groups](deep.json). The table shows medians of nine batch means in **microseconds per check**. These means do not yield individual request percentiles.

| Engine | Direct | One group | 50 groups |
| --- | ---: | ---: | ---: |
| Relgate Rust | 0.591 | 0.824 | 17.495 |
| Relgate Go | 0.335 | 0.455 | 8.425 |
| Relgate JVM | 0.401 | 0.448 | 4.382 |
| Prepared Rust | 0.439 | 0.385 | 0.343 |
| Prepared Go | 0.266 | 0.319 | 0.232 |
| Prepared JVM | 0.348 | 0.348 | 0.374 |
| Cedar 4.4.2 | 1.527 | 1.761 | 1.676 |
| OpenFGA 1.8.16 | 14.024 | 33.333 | 621.217 |

Cedar's prebuilt hierarchy outperformed all three on-demand walks on the deep fixture. Preparing one specific Relgate lookup reduced check time further. Both optimizations move work outside the timer. The selected resource stays fixed across every request, which favors preparation. These are local API costs for one access pattern.

- Relgate loads the same JSON snapshot into each native engine and evaluates one permit rule. Prepared rows use [equivalent text generated from the same data](prepare.py) with `prepare doc:plan viewer 100000`. Kotlin uses the JVM implementation.
- [Cedar](rust/src/main.rs) uses the official cedar-policy crate with default features disabled. A rule names the action and document and tests principal equality or membership. Requests and entity data are prebuilt. The call checks diagnostics.
- [OpenFGA](go/main.go) uses the official Go module's LocalChecker, a validated model, memory datastore, prebuilt tuple keys and a maximum resolution depth of 100 to accommodate this workload. Timings include request metadata creation, resolver concurrency and store reads. The benchmark module uses a nested path to import the pinned internal Go API. It is an independent harness and does not ship with the engine.

Direct and one-group batches have 20,000 calls each. Deep batches use 500. Rust and Go discard one warmup batch. The JVM warms up with 200,000 calls per scenario and a 256 MiB heap. The order is Rust/Cedar, Go/OpenFGA, JVM. [Raw nanosecond measurements](results.csv) include all 216 batches. Some batches vary substantially with scheduling and GC.

## Revocations and queued checks

Run `make churn` on Linux. [Raw measurements](churn.csv) include compile time, peak process RSS in KiB, throughput and individual operation latency in ns. Each configuration runs once in a fresh process with 100,000 rules and one million tuples. Deep uses the 50-group path. Wide replaces 10,000 unrelated tuples with direct subjects ahead of that path. Prepared mode indexes the document viewer relation with a 100,000-unit cap.

Each process alternates 500 revocations and 500 restorations of the account’s membership in the innermost group. A fresh snapshot must return the expected decision after every update. The update timer excludes verification while cycles/s includes it. A separate phase measures 20,000 alternating allow and deny checks. No warmup is discarded here. JVM compilation, GC, hash distribution and scheduler noise can affect these single runs.

| Graph and runtime | Median check µs, walk | Prepared | Median update µs, walk | Prepared |
| --- | ---: | ---: | ---: | ---: |
| Deep Rust | 13.08 | 0.37 | 23.37 | 46.43 |
| Deep Go | 4.89 | 0.26 | 180.54 | 183.69 |
| Deep JVM | 7.84 | 1.40 | 58.81 | 53.90 |
| Wide Rust | 94.14 | 0.37 | 26.26 | 1,209.06 |
| Wide Go | 92.94 | 0.27 | 23.36 | 871.68 |
| Wide JVM | 103.11 | 1.43 | 44.06 | 383.36 |

Preparation suits repeated reads of a small number of stable relations. These measurements predate selective invalidation. Every write in this benchmark affects the single prepared index. Wide Go peak RSS rose from 178 to 239 MiB. Whole-process peak RSS includes fixture data and runtime allocation.

The deep Rust run also sends 100,000 checks through four workers. One producer keeps 4 or 1,000 requests outstanding with a queue of the same capacity. Latency includes request creation, queueing and waiting for earlier replies in submission order. At 4 outstanding, p99 fell from 270 to 75 µs with preparation. At 1,000 outstanding it fell from 19.44 to 1.50 ms. Use a small queue when tail latency matters.

## Selective invalidation

We compared [rebuilding every index](https://github.com/ivanyugueros/relgate/commit/6eb5c6d) with [tracking dependencies](https://github.com/ivanyugueros/relgate/commit/8f3f9fd) using identical churn drivers. Both snapshots contain 100,000 rules, one million tuples and two prepared viewer indexes with a 100,000-unit cap. A membership change affects the first document via 50 groups. The second document has 10,000 direct viewers. In the shared scenario, the second document also inherits from the same group.

Each process alternates 500 revocations with 500 restorations, verifies the first document after every write and measures 20,000 checks separately. Shared conformance tests compare both documents against fresh traversal after each update on a smaller graph. We alternate binary order between trials. The table shows the median of three process medians in µs. Lower is faster.

| Runtime | Independent, rebuild all | Independent, selective | Shared, rebuild all | Shared, selective |
| --- | ---: | ---: | ---: | ---: |
| Rust | 1,250.508 | 70.955 | 1,360.976 | 1,467.048 |
| Go | 978.176 | 42.833 | 989.333 | 1,111.232 |
| JVM | 429.755 | 110.564 | 734.216 | 630.191 |

[All three trials](invalidation.csv) include compile time, peak RSS (KiB), throughput and latency in ns. No warmup was discarded. This Linux container had a four-CPU quota on AMD EPYC 9V74, Rust 1.85.1, Go 1.26.12 with GOMAXPROCS=4 and OpenJDK 21 with a 4 GiB heap limit. Runtime startup, GC, hash distribution and host load vary. Read the distributions before choosing an index.

To reproduce on Linux, run these commands from the repository root with the benchmark dependencies installed. Use a fresh directory for the baseline.

```sh
git worktree add --detach ../relgate-before 6eb5c6d
make -C ../relgate-before -f "$PWD/Makefile" churn-tools
make invalidation BASELINE=../relgate-before
```

The runner writes `build/invalidation.csv`. Review the results before replacing the published CSV and regenerating the figures with `python3 bench/charts.py`.

## Large Relgate snapshot

This earlier baseline at `8559377` predates the partitioned tuple index and prepared lookups.

[The fixture generator](scale.py) writes 100,000 rules and one million tuples. 99,999 rules use distinct unrelated actions. Only the last rule applies. Of the tuples, 999,949 belong to unrelated documents, and 51 form a 50-group grant to the same hot document. This tests indexed lookup and deep traversal. It does not characterize high fan-out, many matching rules, changing resources, or mixed writes. Cedar and OpenFGA were measured separately on the small fixtures above.

For each concurrency setting, 100,000 checks alternate allow and deny. A start gate releases 1, 4 or 1,000 workers in that order. The JVM performs 20,000 additional warmup checks. These are closed-loop workers. Per-check timing starts when the worker actually runs and excludes prior scheduling delay. Throughput includes dispatch and joining workers. Rust uses OS threads, Go uses goroutines and the JVM uses virtual threads. High concurrency numbers are sensitive to these differences and should not be used to predict server latency.

| Runtime | Callers | Checks/s | p50 µs | p95 µs | p99 µs | p99.9 µs |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Rust | 1 | 69,455 | 11.2 | 15.0 | 69.6 | 255.6 |
| Rust | 4 | 214,188 | 11.6 | 18.6 | 40.3 | 133.0 |
| Rust | 1,000 | 197,095 | 18.2 | 32.6 | 269.2 | 159,464 |
| Go | 1 | 170,596 | 4.5 | 5.1 | 25.9 | 173.3 |
| Go | 4 | 309,680 | 8.3 | 15.5 | 34.6 | 155.8 |
| Go | 1,000 | 502,374 | 7.0 | 9.4 | 26.4 | 107.0 |
| JVM | 1 | 53,694 | 4.2 | 57.4 | 196.2 | 1,028.2 |
| JVM | 4 | 260,664 | 6.8 | 11.7 | 88.6 | 841.7 |
| JVM | 1,000 | 396,825 | 6.7 | 7.3 | 29.4 | 193.7 |

[Full results](scale.csv) include maxima, compilation and peak process RSS. Rust compiled in 591 ms and peaked at 210 MiB. Go took 721 ms and 159 MiB. JVM took 4,733 ms and 1,809 MiB with a 4 GiB heap ceiling. RSS covers the whole runtime and inputs across all three settings. Go compilation includes converting input bytes to strings. These are single-run observations.

On this four-CPU machine, four Rust workers sustained higher throughput and a much lower p99.9 than 1,000 native threads. Prefer a bounded pool and measure queuing at the application boundary. Short runs, JVM compilation and scheduling can shift the tail markedly.

## Reproduce

From the repository root run `make benchmark` and `make scale` with the toolchains above, Make, curl, sha256sum and Python 3. First builds need network access. The scale target requires Linux, JDK 21, adequate memory and permission to start 1,000 threads. It writes large local fixtures under build/. All targets write new results under build/ and leave checked-in measurements intact. Use `python3 bench/summary.py bench/results.csv` to print the original batch medians and ranges.

Run `python3 bench/charts.py` from the repository root to regenerate the [README charts](../README.md#performance) from the checked-in `bench/results.csv` and `bench/churn.csv`. The generator uses only the Python standard library.
