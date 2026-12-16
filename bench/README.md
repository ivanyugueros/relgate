# In-process authorization benchmark

A single caller alternates Alice (allowed) and Bob (denied) reading the same document. In [direct](direct.json), Alice has a viewer grant. In [group](group.json), staff has a viewer grant and Alice belongs to staff. Each implementation checks the expected answer and fails on unexpected errors. There is no network, external database, or cross-request decision cache.

## Observed time per check

Median of nine batch averages, in microseconds. Brackets show the range of those averages. This measures steady-state work per check. Individual latency percentiles cannot be inferred.

| Engine | Direct | Group |
| --- | ---: | ---: |
| Relgate Rust | 0.266 [0.255–0.290] | 0.438 [0.393–0.516] |
| Relgate Go | 0.194 [0.172–0.255] | 0.263 [0.244–0.322] |
| Relgate JVM | 0.400 [0.321–0.448] | 0.404 [0.377–0.480] |
| Cedar 4.4.2 | 1.599 [1.458–2.038] | 1.939 [1.786–4.779] |
| OpenFGA 1.8.16 | 16.268 [14.326–29.124] | 31.708 [28.155–40.176] |

[Raw timings in nanoseconds](results.csv) include all 90 measured batches. The recorded host was a Linux x86-64 VM with AMD EPYC 9V74, a four-CPU quota and 16 GiB memory limit. Toolchains were Rust 1.85.1 in release mode, Go 1.24.4 with GOMAXPROCS=4, and OpenJDK 21.0.13 with a 256 MiB heap.

## What differs

- Relgate loads the same JSON files in all three engines. It evaluates a single permit rule and looks up a relation in an indexed immutable snapshot. The JVM result covers the engine called from both Java and Kotlin.
- [Cedar](rust/src/main.rs) uses the official cedar-policy crate with default features disabled. A permit rule names the exact action and document and tests principal equality or membership. The group hierarchy is available through Cedar's prebuilt Entities. Requests are preconstructed. The timed call includes authorization and checking diagnostics.
- [OpenFGA](go/main.go) uses the official Go module's LocalChecker with a validated model, memory datastore, and direct or userset relation. The timed call includes fresh per-request metadata and resolver work, including datastore reads and internal concurrency. Tuple keys are preconstructed. The benchmark module uses a nested import path to access the pinned internal Go API. It is an independent harness and does not ship with the Go engine.

Each engine and scenario runs 20,000 untimed warmup checks (200,000 on the JVM for JIT compilation), then nine batches of 20,000 sequential checks each. Input parsing, model validation, writes, authorizer construction and JSON loading occur outside the timer. The fixed run order is Rust/Cedar, Go/OpenFGA, JVM. Shared host scheduling and GC can affect batches.

Relgate's simpler evaluation path took less time here. The other engines provide different features and perform different work per call. This tiny hot data set cannot predict performance under concurrency, large policy sets, deep groups, updates, or service traffic. It also says nothing about JSON versus YAML parsing speed.

## Reproduce

Run `make benchmark` from the repository root with the toolchains above, Make, curl, sha256sum and Python 3. First builds require network access for dependencies. The target writes `build/results.csv`. To inspect the checked-in run, use `python3 bench/summary.py bench/results.csv`.
