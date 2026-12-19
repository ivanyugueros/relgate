# Relgate roadmap

Relgate requires [RBAC, ABAC and ReBAC](SPEC.md#required-authorization-models) in every engine, separately and in combination. Rust, Go and the JVM evaluate policies locally. Java and Kotlin share the JVM engine.

**Current status · 0.2 development** — The initial scope of phases 1–8 is on `main`. Verified builds publish the service image to GitHub Container Registry. Independent security review, public SDK releases and a live Kubernetes rollout remain open.

[Completed milestones](#completed-milestones) · [Next priorities](#next-priorities) · [Release checklist](#release-checklist) · [Contributing](CONTRIBUTING.md)

## Completed milestones

Phases 1–5 group the early implementation by capability. The [first roadmap PR](https://github.com/ivanyugueros/relgate/pull/1) brought several of these capabilities together. The later phases link to their individual changes.

| Phase | Delivered | How to verify |
| --- | --- | --- |
| 1 · Policy language | Text policies, relationship tuples, derived relations, attribute comparisons, default denial and explicit forbid precedence | [Language specification](SPEC.md) and [shared decisions](tests/cases.txt) |
| 2 · Native engines | Rust, Go and Java evaluators, Kotlin interoperability, immutable snapshots and JSON v1 loading | [Embedding examples](README.md#embed) and `make test` |
| 3 · Validation and updates | Typed declarations, tenant checks at request endpoints, evaluation limits, condition explanations and atomic tuple changes | [Typed example](examples/typed.rg), [update sequences](tests/updates.txt) and `make properties` |
| 4 · Developer tools and measurements | CLI checks, formatting and policy tests, offline playground, VS Code support, Cedar and OpenFGA comparisons and large Relgate workloads | [Quick start](README.md#quick-start), [editor](editors/vscode) and [benchmark methods](bench/README.md) |
| 5 · Service and delivery | REST and gRPC, PostgreSQL snapshot reads, optional OTLP tracing, container builds, Helm chart, CI and GHCR publication | [Service](service/README.md), [workflow](.github/workflows/verify.yml) and [delivery guide](deploy/README.md) |
| 6 · Typed JSON | Versioned schema, native readers, CLI conversion and playground switching | [JSON v2](#phase-6-typed-json) |
| 7 · Migration | Checked subsets of Cedar and OpenFGA with upstream decision fixtures | [Migration coverage](#phase-7-migration) |
| 8 · Index updates | Dependency tracking, selective rebuilds and paired revocation benchmarks | [Update behavior](#phase-8-index-updates) |

### Multi-entity policies

- [x] Compile [block schemas](SPEC.md#block-schemas) across Rust, Go and the JVM, including role inheritance, typed conditions, exact decimals and computed permissions.
- [x] Deliver [JSON v3](relgate.v3.schema.json), [formatting, linting and typed migration](docs/blocks-cli.md), the offline playground and [editor integration](editors/vscode/README.md). Run `make blocks` for parity.
- [ ] Evaluate reusable functions, imports, namespaces, enums, optional fields and collection types separately with cross-runtime semantics and compatibility tests before adding them.

### Design system

[PR #24](https://github.com/ivanyugueros/relgate/pull/24) and [PR #25](https://github.com/ivanyugueros/relgate/pull/25) introduced shared tokens, licensed fonts, icons, light and dark themes, editable tuples and a direct relationship graph. The README charts use zero-based vertical bars and respect reduced motion. The [design guide](design/README.md) covers the playground, diagrams, editor themes and chart regeneration.

### Phase 6 Typed JSON

[PR #26](https://github.com/ivanyugueros/relgate/pull/26) defined the [v2 schema](relgate.v2.schema.json). [PR #27](https://github.com/ivanyugueros/relgate/pull/27) added readers and conversion. Text remains available for handwritten rules and comments. JSON v1 remains readable. Use [v2 snapshots](examples/typed-v2.json) for typed declarations and disjunctions. Conversion preserves rule order and decisions but discards comments and layout.

### Phase 7 Migration

- [Cedar · PR #28](https://github.com/ivanyugueros/relgate/pull/28) supports a typed projection with flat comparisons, hierarchy membership and bound equality slots. Reimport after hierarchy changes. Missing attributes can produce different decisions from Cedar.
- [OpenFGA · PR #29](https://github.com/ivanyugueros/relgate/pull/29) supports incremental tuple updates for the model importer’s subset. The separate snapshot converter handles typed wildcards and Boolean conditions within a bounded projection. **Regenerate and replace the entire converted policy after any source model or grant change.** A tuple removal alone cannot revoke an encoded grant.

Run `make migration` to compare 177 recorded decisions with the pinned upstream implementations. CI uses `make migration-replay` to replay the fixtures on all three engines. [Migration examples](README.md#mapping-existing-systems) describe the supported inputs. Check actual application decisions before switching engines.

### Phase 8 Index updates

[PR #30](https://github.com/ivanyugueros/relgate/pull/30) tracks dependencies including empty lookups and nested groups. Each update reuses unaffected indexes and rebuilds affected ones before publishing a snapshot. Readers already holding an older snapshot keep its decisions.

[PR #31](https://github.com/ivanyugueros/relgate/pull/31) measured updates on one million tuples. Reusing an independent wide index reduced median latency in all three engines. When both indexes depended on the changed group, latency rose in Rust and Go and fell on the JVM. See the [method, results and reproduction steps](bench/README.md#selective-invalidation).

## Next priorities

These workstreams track readiness for 1.0. Checks record evidence on the development line. Repeat release tests on the exact candidate before signing.

### 1. Independent security review

- [x] [Document trusted inputs](SECURITY.md#review-scope-for-10), policy publication permissions, tenant isolation across nested groups, revocation guarantees and limits on parsing and evaluation.
- [ ] Obtain an independent review of the parsers, native decision parity, snapshot publication and service trust boundaries.
- [ ] Resolve findings affecting sensitive use, add regression tests and publish a review summary that protects confidential details.

Follow the [security guidance](SECURITY.md) before relying on Relgate for sensitive data.

### 2. Shared group updates

- [x] Extend the [update benchmark](bench/shared/README.md) to many wide indexes sharing one group. Include concurrent reads and repeated revocations.
- [x] Compare fixed-topology incremental repair with full rebuilds. Report median and tail latency, memory use and the time until a new snapshot reflects a revocation.
- [x] Compare all 1,320 benchmark updates to fresh traversal. Test production stores separately with [cycles, parent changes and reordered subjects](tests/updates.txt) and bounded evaluations. Keep incremental repair experimental because Rust revocation visibility regressed. The experiment assumes a fixed graph and one positive rule.

### 3. Comparable scale benchmarks

- [x] Build [equivalent workloads](bench/compare/run.py) with representative Cedar policy sets and persistent OpenFGA storage. Verify expected decisions before timing.
- [x] Separate embedded evaluation from network and storage costs. Record versions, hardware, concurrency, dataset sizes and warmup.
- [x] Publish [reproducible commands, trial results and charts](bench/compare/README.md). Keep [Relgate-only scale results](bench/README.md#large-relgate-snapshot) clearly labeled.

### 4. Compatibility and authoring

- [x] Keep [v1 and v2 fixtures](tests/formats.py) in CI. Add cross-runtime round trips and malformed-input cases for every format change.
- [x] Extend the [Cedar importer](examples/migration/cedar.md) to flat OR in `unless` with upstream allow and deny cases, explicit unsupported-input tests and migration notes.
- [x] Add [schema-aware completion](editors/vscode) and diagnostics for actions, relations and fields. Verify suggestions against the CLI and test keyboard navigation in both themes.

### 5. Kubernetes readiness

- [x] Verify [digest-pinned Helm manifests](deploy/check_chart.py), authenticated snapshot comparisons and partial revocation across [three local TLS replicas](service/revision_test.go).
- [ ] Connect an isolated cluster with restricted deployment credentials, encrypted transport and private image access. Follow the [cluster setup guide](deploy/README.md#connect-kubernetes-later).
- [ ] Deploy a verified image by digest. Test readiness failure, rollback, token rotation and the downtime of the default Recreate strategy.
- [ ] Run the [isolated cluster drill](deploy/README.md#isolated-cluster-drill) across live replicas. Document how operators detect stale grants and recover from partial rollout before enabling production deployments.

## Release checklist

Development builds and public package releases have separate approval paths.

- [x] Confirm `make models` passes for roles, attributes, relationships and combined decisions on every engine. Review changes to role inheritance, explicit blocks and revocation.
- [x] Run the [contribution checks](CONTRIBUTING.md) from a clean checkout, including the full migration comparison. Review compatibility and document any changes to policy or snapshot semantics.
- [x] Verify [isolated consumers](release/README.md) for all four languages. Rust uses the packaged crate. Go uses the public module path via a local proxy without replacements. Java and Kotlin use the Maven binary, with sources and Javadoc checked separately.
- [x] Build the offline playground, design gallery and VSIX in [CI](.github/workflows/verify.yml). Include all three in the version-tag draft with checksums.
- [ ] Assign registry maintainers and signing credentials. Confirm ownership of the Cargo name and Maven namespace. Approve the exact version, artifact signatures and release notes.
- [ ] Review the version-tag draft and verify downloaded checksums. Approve publication separately for each channel, including the editor marketplace. Use a matching Go submodule tag such as `go/v1.0.0` for the approved release.
- [ ] Re-run the consumer examples against the public registries and document the verified installation commands.

Use [GitHub Flow](CONTRIBUTING.md#github-flow) for each milestone. Update this roadmap in the PR that delivers the work and link the tests or measurements that establish completion.
