# Relgate 0.2 development status

The working branch contains three native evaluators, typed text policies, evaluation budgets, endpoint tenant checks, indexed lookup, snapshot stores, incremental tuple changes and condition explanations. The CLI includes validation, checking, formatting, explanations, test cases and narrow importers. Developer tools include an offline WebAssembly playground and VS Code grammar and snippets. The Go service supports REST, gRPC, PostgreSQL snapshot reads and optional OTLP tracing. See [measurements](bench/README.md) and [contribution guidance](CONTRIBUTING.md).

[Revocation and queue measurements](bench/README.md#revocations-and-queued-checks) now cover opt-in membership indexes and the bounded Rust pool. Cedar and OpenFGA importers have shared upstream decision fixtures.

## Packaging and review

- Rust uses `cd rust && cargo package --locked`. The workspace tests use shared files outside the crate. Run the full suite from the checkout.
- Go's module path is github.com/ivanyugueros/relgate/go. A stable module version needs a matching go/v0.2.0 tag after review. The development service and benchmark use local module replacements.
- Java and Kotlin use `mvn -f jvm/pom.xml package` for binary, source and Javadoc jars. The proposed Maven namespace needs registry verification and signing.
- Build the extension inside editors/vscode with `npx @vscode/vsce@3.6.2 package --no-dependencies`. Build the offline example with `make playground` and the local container with `make image`.
- The GitHub workflow verifies the branch and prepares a draft release on version tags. Verified main builds publish the service image to GHCR using the workflow token. See [delivery](deploy/README.md). SDK registry publication, marketplace publication, making the repository public and deploying the chart require separate owner decisions.

## Open work in priority order

1. Commission an independent security review of schema validation, revocation, tenant boundaries, parser parity and the service trust model. Resolve findings before sensitive use.
2. Reduce rebuild cost for wide groups. Track changes to indirect dependencies and verify revocation under concurrent reads before reusing indexes across updates.
3. Extend the scale comparison with representative Cedar policy sets and persistent OpenFGA data. Current large-snapshot numbers cover only Relgate.
4. Version a typed JSON representation. Keep v1 snapshots compatible. Expand migration only for constructs with checked equivalence fixtures. Add schema-aware editor completion beyond snippets.
5. Exercise the chart in an isolated cluster with transport encryption and test multi-instance snapshot rollout. Establish ownership of package signing, registry namespaces and release approvals.
