# Document access with explicit blocks

A single caller checks 1,024 documents. For each document two viewers can read it, one viewer is explicitly blocked, and an unrelated account has no grant. This yields 2,048 allows and 2,048 denials per trial. [The generator](run.py) shuffles the requests once with seed 42, then every implementation reads the same ordered file and expected decisions.

![Median trial percentiles for document reads, with a separate zero-based scale for each panel](latency.svg)

Each cell is the median of five trial percentiles in **microseconds per check**. [Trial results](results.csv) record nanoseconds.

| Engine | p50 | p95 | p99 |
| --- | ---: | ---: | ---: |
| Relgate Rust | 0.801 | 1.091 | 1.512 |
| Relgate Go | 0.861 | 1.102 | 1.312 |
| OpenFGA memory | 114.238 | 227.115 | 342.156 |
| OpenFGA SQLite | 285.952 | 737.243 | 1,689.152 |
| Cedar | 1,973.783 | 4,503.077 | 6,817.975 |

## What the timer includes

- Relgate Rust and Go compile two rules and 4,096 tuples. Each check evaluates the viewer grant and explicit block on demand.
- [Cedar 4.4.2](../rust/src/bin/scalecompare.rs) uses one permit listing three principals and one forbid per document, each scoped to a resource and action. The authorizer receives the full set of 2,048 policies, a prebuilt request and empty entities. The call checks diagnostics. A service that partitions policies before evaluation or models grants through entities can have different costs.
- [OpenFGA 1.8.16](../go/cmd/scalecompare/main.go) resolves `viewer but not blocked` via its local checker against either the memory store or the upstream SQLite store. The SQLite run migrates a fresh database under `build/`, loads tuples, closes it and reopens it before verification. Timings include request metadata creation, resolver concurrency and store reads. File and database caches can be warm.

The representations implement the same decisions with different amounts of work. These results cover a direct-grant workload with explicit blocks. They do not predict service latency, cold disk access, concurrent throughput, or other policy shapes.

Each engine checks the entire fixture before recording trials. Every timed call also checks for errors and its result is compared with the expected decision after the timer stops. Per-call measurements include clock overhead. Percentiles use nearest rank. Compilation, request key construction, writes, migrations and remote calls are outside the measurement. Run order was Relgate Go, OpenFGA memory, OpenFGA SQLite, Relgate Rust and Cedar.

## Reproduce

From the repository root on Linux with Python 3, Rust and Go installed, run

```sh
mkdir -p build
(cd bench/go && go build -mod=readonly -o ../../build/scalecompare-go ./cmd/scalecompare)
cargo build --manifest-path bench/rust/Cargo.toml --release --locked --bin scalecompare
python3 bench/compare/run.py
cat build/compare.csv
```

The recorded run used a shared Linux x86-64 VM with AMD EPYC 9V74, a four-CPU quota and 16 GiB memory limit. Toolchains were Rust 1.85.1 and Go 1.26.12 with GOMAXPROCS=4. Other activity on the VM may affect the tails.

Run `python3 -B bench/compare/chart.py` to regenerate the SVG from the committed results. To publish a new run, review `build/compare.csv`, copy it to `bench/compare/results.csv`, refresh the table and environment details, then regenerate the chart.
