# Authorization measurements

These local runs use Linux x86-64 on a shared AMD EPYC 9V74 VM with a four-CPU quota and 16 GiB memory limit. Toolchains were Rust 1.85.1 in release mode, Go 1.26.12 with GOMAXPROCS=4 and OpenJDK 21.0.13. Every check verifies its decision and aborts on unexpected errors. There is no network, external database or cross-request decision cache. Compilation and fixture loading are outside the check timer.

## Comparison with Cedar and OpenFGA

One caller alternates Alice (allowed) and Bob (denied) reading the same document. Alice receives access [directly](direct.json), via [one group](group.json), or via a [chain of 50 groups](deep.json). The table shows medians of nine batch means in **microseconds per check**. These means do not yield individual request percentiles.

| Engine | Direct | One group | 50 groups |
| --- | ---: | ---: | ---: |
| Relgate Rust | 0.516 | 0.679 | 12.402 |
| Relgate Go | 0.431 | 0.800 | 4.742 |
| Relgate JVM | 0.427 | 0.524 | 4.224 |
| Cedar 4.4.2 | 1.683 | 1.804 | 1.612 |
| OpenFGA 1.8.16 | 15.962 | 40.750 | 538.884 |

Relgate took less time on the simpler checks. Cedar was fastest on the deep hierarchy. Its prebuilt entity hierarchy moves work outside the timed check. Relgate walks the relationship path during each request. Evaluate precomputation alongside update latency, revocation correctness and memory before adopting it.

- Relgate loads the same JSON snapshot into each native engine and evaluates one permit rule. Kotlin uses the JVM implementation.
- [Cedar](rust/src/main.rs) uses the official cedar-policy crate with default features disabled. A rule names the action and document and tests principal equality or membership. Requests and entity data are prebuilt. The call checks diagnostics.
- [OpenFGA](go/main.go) uses the official Go module's LocalChecker, a validated model, memory datastore, prebuilt tuple keys and a maximum resolution depth of 100 to accommodate this workload. Timings include request metadata creation, resolver concurrency and store reads. The benchmark module uses a nested path to import the pinned internal Go API. It is an independent harness and does not ship with the engine.

Direct and one-group batches have 20,000 calls each. Deep batches use 500. Rust and Go discard one warmup batch. The JVM warms up with 200,000 calls per scenario and a 256 MiB heap. The order is Rust/Cedar, Go/OpenFGA, JVM. [Raw nanosecond measurements](results.csv) include all 135 batches. Some batches vary substantially with scheduling and GC.

## Large Relgate snapshot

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

From the repository root run `make benchmark` and `make scale` with the toolchains above, Make, curl, sha256sum and Python 3. First builds need network access. The scale target requires Linux, JDK 21, adequate memory and permission to start 1,000 threads. It writes large local fixtures under build/. Both targets write new results under build/ and leave checked-in measurements intact. Use `python3 bench/summary.py bench/results.csv` to print the original batch medians and ranges.
