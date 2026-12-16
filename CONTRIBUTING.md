# Contributing

Start with the [language spec](SPEC.md). For semantic changes add shared examples to tests/cases.txt, implement the same behavior in Rust, Go and Java, and update the Kotlin example if the API changes. Cover allow, denial, malformed input, missing data and interactions with forbid rules. Keep unsupported imports explicit.

Run `make test properties service playground`, `node playground/smoke.cjs`, and `go test -race ./...` inside go/ and service/. Set RELGATE_SEED to vary the generated graph cases. Each generated graph is evaluated twice with shuffled edges, duplicate tuples and reversed policy order. The expected answers come from repeated set expansion independent of the evaluators. See [benchmarks](bench/README.md) for performance changes.

Format Rust with cargo fmt and Go with gofmt. Explain compatibility, resource consumption and migration effects in a change proposal. Never commit tokens, customer policies or production relationship data.
