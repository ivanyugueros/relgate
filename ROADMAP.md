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

### Design system

[PR #24](https://github.com/ivanyugueros/relgate/pull/24) and [PR #25](https://github.com/ivanyugueros/relgate/pull/25) introduced shared tokens, licensed fonts, icons, light and dark themes, editable tuples and a direct relationship graph. The README charts use zero-based vertical bars and respect reduced motion. The [design guide](design/README.md) covers the playground, diagrams, editor themes and chart regeneration.

### Phase 6 Typed JSON

[PR #26](https://github.com/ivanyugueros/relgate/pull/26) defined the [v2 schema](relgate.v2.schema.json). [PR #27](https://github.com/ivanyugueros/relgate/pull/27) added readers and conversion. Text remains available for handwritten rules and comments. JSON v1 remains readable. Use [v2 snapshots](examples/typed-v2.json) for typed declarations and disjunctions. Conversion preserves rule order and decisions but discards comments and layout.

### Phase 7 Migration

- [Cedar · PR #28](https://github.com/ivanyugueros/relgate/pull/28) supports a typed projection with flat comparisons, hierarchy membership and bound equality slots. Reimport after hierarchy changes. Missing attributes can produce different decisions from Cedar.
- [OpenFGA · PR #29](https://github.com/ivanyugueros/relgate/pull/29) supports incremental tuple updates for the model importer’s subset. The separate snapshot converter handles typed wildcards and Boolean conditions within a bounded projection. **Regenerate and replace the entire converted policy after any source model or grant change.** A tuple removal alone cannot revoke an encoded grant.

Run `make migration` to compare 137 recorded decisions with the pinned upstream implementations. CI uses `make migration-replay` to replay the fixtures on all three engines. [Migration examples](README.md#mapping-existing-systems) describe the supported inputs. Check actual application decisions before switching engines.

### Phase 8 Index updates

[PR #30](https://github.com/ivanyugueros/relgate/pull/30) tracks dependencies including empty lookups and nested groups. Each update reuses unaffected indexes and rebuilds affected ones before publishing a snapshot. Readers already holding an older snapshot keep its decisions.

[PR #31](https://github.com/ivanyugueros/relgate/pull/31) measured updates on one million tuples. Reusing an independent wide index reduced median latency in all three engines. When both indexes depended on the changed group, latency rose in Rust and Go and fell on the JVM. See the [method, results and reproduction steps](bench/README.md#selective-invalidation).

## Next priorities

These are proposed milestones in priority order. The checkboxes describe the evidence needed to close each one. Release dates have not been set.

### 1. Independent security review

- [ ] Document trusted inputs, policy publication permissions, tenant isolation across nested groups, revocation guarantees and limits on parsing and evaluation.
- [ ] Obtain an independent review of the parsers, native decision parity, snapshot publication and service trust boundaries.
- [ ] Resolve findings affecting sensitive use, add regression tests and publish a review summary that protects confidential details.

Follow the [security guidance](SECURITY.md) before relying on Relgate for sensitive data.

### 2. Shared group updates

- [ ] Extend the [update benchmark](bench/invalidation.py) to many wide indexes sharing one group. Include concurrent reads and repeated revocations.
- [ ] Compare incremental repair with full rebuilds. Report median and tail latency, memory use and the time until a new snapshot reflects a revocation.
- [ ] Verify every published result against fresh traversal across all runtimes, including cycles, changed parent links, reordered subjects and exhausted budgets. Adopt an optimization only with demonstrated gains and documented tradeoffs.

### 3. Comparable scale benchmarks

- [ ] Build equivalent workloads with representative Cedar policy sets and persistent OpenFGA storage. Verify expected decisions before timing.
- [ ] Separate embedded evaluation from network and storage costs. Record versions, hardware, concurrency, dataset sizes and warmup.
- [ ] Publish reproducible commands, raw results and charts. Keep [Relgate-only scale results](bench/README.md#large-relgate-snapshot) clearly labeled.

### 4. Compatibility and authoring

- [ ] Keep v1 and v2 fixtures in CI. Add cross-runtime round trips and malformed-input cases for every format change.
- [ ] Extend importers one construct at a time with upstream allow and deny cases, explicit unsupported-input tests and migration notes.
- [ ] Add schema-aware completion and diagnostics for actions, relations and fields. Verify suggestions against the CLI and test keyboard navigation in both themes.

### 5. Kubernetes readiness

- [ ] Connect an isolated cluster with restricted deployment credentials, encrypted transport and private image access. Follow the [cluster setup guide](deploy/README.md#connect-kubernetes-later).
- [ ] Deploy a verified image by digest. Test readiness failure, rollback, token rotation and the downtime of the default Recreate strategy.
- [ ] Exercise snapshot changes across multiple replicas. Document how operators detect stale grants and recover from partial rollout before enabling production deployments.

## Release checklist

Development builds and public package releases have separate approval paths.

- [ ] Confirm `make models` passes for roles, attributes, relationships and combined decisions on every engine. Review changes to role inheritance, explicit blocks and revocation.
- [ ] Run the [contribution checks](CONTRIBUTING.md) from a clean checkout, including the full migration comparison. Review compatibility and document any changes to policy or snapshot semantics.
- [ ] Assign maintainers for each registry, signing credentials and release approval. Verify each package from a clean consumer project before public distribution.
- [ ] **Rust** — Run `cd rust && cargo package --locked`. Run the full repository tests separately because shared fixtures live outside the crate.
- [ ] **Go** — Verify the module path `github.com/ivanyugueros/relgate/go` without local replacements. Use the matching submodule tag, such as `go/v0.2.0`, after approval.
- [ ] **Java and Kotlin** — Run `mvn -f jvm/pom.xml package`. Verify the Maven namespace, binary, sources, Javadoc and signatures.
- [ ] **Developer tools** — Run `make playground` and `node playground/smoke.cjs`. Package the VSIX in `editors/vscode` with `npx @vscode/vsce@3.6.2 package --no-dependencies`. Check offline use and obtain marketplace approval before publishing.
- [ ] **Release** — Review the draft generated by a version tag, verify checksums and installation instructions, then approve publication for each channel.

Use [GitHub Flow](CONTRIBUTING.md#github-flow) for each milestone. Update this roadmap in the PR that delivers the work and link the tests or measurements that establish completion.
