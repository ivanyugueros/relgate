<h1 align="center"><img src="docs/assets/banner.svg" width="960" alt="Relgate"></h1>
<p align="center">
  <strong>One authorization policy for Rust, Go, Java and Kotlin.</strong><br>
  Combine roles (RBAC), attributes (ABAC) and relationships (ReBAC) in one local access check.
</p>
<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="SPEC.md">Language guide</a> ·
  <a href="#embed">SDK examples</a> ·
  <a href="#compile-once-and-evaluate-many-requests">Batch checks</a> ·
  <a href="#performance">Benchmarks</a> ·
  <a href="design/README.md">Design system</a> ·
  <a href="#roadmap">Roadmap</a> ·
  <a href="service/README.md">Service</a> ·
  <a href="LICENSE">MIT license</a>
</p>

## Quick start

An employee can approve an invoice when they are an assigned approver, the amount is at most 10,000 and MFA succeeded. A suspension always blocks access.

```text
schema Billing {
    principal Employee {
        suspended: Boolean
    }

    resource Invoice {
        amount: Decimal

        relations {
            approver: Employee
        }
    }

    actions Invoice { approve }

    context { mfa: Boolean }
}

policy ApproveInvoice {
    permit Employee to approve on Invoice

    when {
        principal in resource.approver
        and resource.amount <= 10000
        and context.mfa
    }
}

policy SuspendedEmployees {
    forbid Employee to * on *

    when { principal.suspended }
}
```

The [full Billing example](examples/billing.rg) adds a department check, service accounts, payments and inherited finance roles. The [tuples](examples/billing.tuples) assign employee 1042 to invoice 2026-001. The [JSON request](examples/invoice.json) supplies an amount of 8,500.75, matching departments and verified MFA.

From the repository root with Go 1.20+ and Make installed, run

```sh
make cli
build/bin/relgate evaluate -policy examples/billing.rg -tuples examples/billing.tuples examples/invoice.json
build/bin/relgate test -policy examples/billing.rg -tuples examples/billing.tuples examples/billing.tests
```

The first decision allows approval. Change `suspended` to `true` in a copy of the request and both rules match. The forbid wins. Enforce only an explicit allow with no errors.

[Language guide](SPEC.md#block-schemas) · [Format, lint, migrate and batch requests](docs/blocks-cli.md) · [Document permissions](examples/documents.rg) · [VS Code and language server](editors/vscode/README.md)

Run `make playground` with Go 1.24+ and Python 3 and open `build/playground.html` offline to experiment with both examples. Existing line policies and JSON v1/v2 snapshots still work.

## Authorization models

[RBAC, ABAC and ReBAC are required language capabilities](SPEC.md#required-authorization-models). Use each independently or combine them in the same rule.

| Access model | Example from the [reference policy](examples/models.rg) |
| --- | --- |
| RBAC · Roles | Leads inherit reviewer permissions. A reviewer can approve a document where the role has approval rights. |
| ABAC · Attributes | Export requires verified MFA and clearance at least as high as the document classification. |
| ReBAC · Relationships | A document inherits viewers from its parent folder through nested group membership. |

Publishing requires **all three**. The account must hold the writer role on the document, have viewer access and pass MFA. An explicit block overrides every permit.

```text
permit publish_combined publish doc when rel publisher and rel viewer and context.mfa == true
forbid blocked * doc when rel blocked
```

See the [role assignments and relationships](examples/models.tuples). Run `make models` to check the [expected decisions](tests/models.txt) across Rust, Go and the JVM. Applications manage role assignment and session activation.

## Document access policy

See [the block version with computed permissions](examples/documents.rg). The example below uses the original line syntax.

A document inherits viewer access from its parent folder. Editors can also read the document. Both paths require a matching tenant and verified MFA. **An explicit block overrides either grant.**

![Account 1042 inherits read access through the staff group and the work folder. Account 2087 has an editor grant and an explicit block, so Relgate denies access.](docs/assets/decision.svg)

The [policy](examples/docs.rg) defines the rules. [Relationship tuples](examples/docs.tuples) assign group memberships, folder permissions and document grants.

```text
derive doc viewer editor
derive doc viewer viewer from parent
permit read_docs read doc when rel viewer and principal.tenant == resource.tenant and context.mfa == true
forbid blocked * doc when rel blocked
```

### Check the legacy snapshot

From the repository root, use Go 1.20+ and Make to build the CLI and evaluate a read request against the [JSON snapshot](examples/docs.json).

```sh
make cli
build/bin/relgate check -json examples/docs.json \
  user:1042 read doc:plan \
  principal.tenant=x resource.tenant=x context.mfa=true
```

Run the same check with `user:2087` to verify that the block takes precedence over the editor grant.

| Principal | Matched permits | Matched forbids | Decision | Exit code |
| --- | --- | --- | --- | ---: |
| `user:1042` | `read_docs` | None | **Allow** | 0 |
| `user:2087` | `read_docs` | `blocked` | **Deny** | 1 |

> [!IMPORTANT]
> Enforce the final allowed flag. A permit can match a denied request. Supply attributes from trusted sources in your application and deny access on errors (CLI exit code 2).

<details>
<summary><strong>View the relationship tuples</strong></summary>

The tuple file lists the subject, relation and object for each grant.

```text
user:1042 member group:staff
group:staff#member viewer folder:work
folder:work parent doc:plan
user:2087 editor doc:plan
user:2087 blocked doc:plan
```

</details>

<details>
<summary><strong>Validate, test and explain a typed policy</strong></summary>

The [typed example](examples/typed.rg) declares allowed relations and attribute types. Tests pair each request with its expected outcome. Formatting prints to stdout.

```sh
build/bin/relgate validate -policy examples/typed.rg -tuples examples/docs.tuples
build/bin/relgate test -policy examples/typed.rg -tuples examples/docs.tuples examples/typed.tests
build/bin/relgate explain -policy examples/typed.rg -tuples examples/docs.tuples \
  user:1042 read doc:plan principal.tenant=x resource.tenant=x \
  context.mfa=true context.now=10 resource.expires=20
build/bin/relgate fmt -policy examples/typed.rg
```

</details>

<details>
<summary><strong>Run the offline playground or install the VS Code extension</strong></summary>

Run `make design` to build the [offline design gallery](design/README.md#offline-gallery). Open `build/design.html` to try a [combined policy](examples/combined.rg) with role (RBAC), attribute (ABAC) and relationship (ReBAC) checks.

Run `make playground` with Go 1.24+ and Python 3, then open `build/playground.html` offline. It embeds the Go engine compiled to WebAssembly. Edit rules, tuples and attributes to inspect the decision. For VS Code, install the VSIX built from [editors/vscode](editors/vscode) for highlighting and snippet completion.

</details>

<details>
<summary><strong>Build and test all three engines</strong></summary>

Run `make test` with Make, curl, sha256sum, Rust 1.85+ and Cargo, Go 1.20+, a JDK 17+ and Kotlin/JVM on your PATH. Individual targets are `make rust`, `make go`, `make jvm` and `make kotlin`. The JVM targets build `build/relgate.jar`. The first build downloads dependencies. The [Kotlin example](examples/Check.kt) verifies that text and JSON policies return identical decisions for the inherited grant and the blocked editor.

</details>

## Embed

Each native engine evaluates policies in process without network calls. Compile the [policy](examples/docs.rg) and [tuple file](examples/docs.tuples) once per snapshot. The examples below use their contents as the strings `policy` and `tuples`.

<details>
<summary><strong>Rust</strong></summary>

Add `relgate = { path = "../relgate/rust" }` under dependencies, adjusting the path as needed.

```rust
let engine = relgate::Engine::compile(&policy, &tuples).expect("invalid snapshot");
let attrs = std::collections::HashMap::from([
    ("principal.tenant".into(), "acme".into()),
    ("resource.tenant".into(), "acme".into()),
    ("context.mfa".into(), "true".into()),
]);
let decision = engine.check("user:1042", "read", "doc:plan", &attrs);
assert!(decision.allowed);
```

</details>

<details>
<summary><strong>Go</strong></summary>

For local use, add `require github.com/ivanyugueros/relgate/go v0.0.0` and `replace github.com/ivanyugueros/relgate/go => ../relgate/go` to go.mod and import `"github.com/ivanyugueros/relgate/go"`.

```go
engine, err := relgate.Compile(policy, tuples)
if err != nil { return false, err }
decision := engine.Check("user:1042", "read", "doc:plan", map[string]string{
    "principal.tenant": "acme", "resource.tenant": "acme", "context.mfa": "true",
})
return decision.Allowed, nil
```

</details>

<details>
<summary><strong>Java and Kotlin</strong></summary>

Put both `build/relgate.jar` and `build/jackson-core-2.20.1.jar` on the classpath. Kotlin uses the same public methods.

```java
var engine = relgate.Engine.compile(policy, tuples);
var decision = engine.check("user:1042", "read", "doc:plan", java.util.Map.of(
    "principal.tenant", "acme", "resource.tenant", "acme", "context.mfa", "true"));
return decision.allowed();
```

See the [runnable Kotlin example](examples/Check.kt) for both text and JSON policies.

</details>

### Compile once and evaluate many requests

Keep three inputs separate. The [policy](examples/models.rg) defines behavior. The [tuples](examples/models.tuples) grant roles and relationships for one snapshot. Each [request](examples/models.requests) supplies a principal, action, resource and trusted attributes such as MFA.

1. Compile a fixed policy at startup. For multiple policies, keep a bounded `PolicyCache` and look up the exact policy text. Reuse the compiled handle when the policy stays fixed.
2. Bind trusted tuples once per data snapshot. Binding validates the tuples and builds any declared `prepare` indexes. For small grant changes, update the existing store and take a new snapshot.
3. Evaluate one request or a list against that snapshot. Results follow input order. Each request gets a fresh budget and its own errors. Check every decision individually.

| Operation | Rust | Go | Java and Kotlin |
| --- | --- | --- | --- |
| Compile directly | `Policy::compile(source)?` | `relgate.CompilePolicy(source)` | `Engine.Policy.compile(source)` |
| Create a cache | `PolicyCache::new(32)` | `relgate.NewPolicyCache(32)` | `new Engine.PolicyCache(32)` in Java |
| Get a compiled policy | `cache.get_or_compile(source)?` | `cache.GetOrCompile(source)` | `cache.getOrCompile(source)` |
| Bind a snapshot | `policy.bind(tuples)?` | `policy.Bind(tuples)` | `policy.bind(tuples)` |
| Evaluate one | `engine.evaluate(&request)` | `engine.Evaluate(request)` | `engine.evaluate(request)` |
| Evaluate many | `engine.evaluate_batch(&requests)` | `engine.EvaluateBatch(requests)` | `engine.evaluateBatch(requests)` |

For example, load the model files above into `source` and `tuples`. In Go, keep the cache outside the request handler.

```go
cache := relgate.NewPolicyCache(32)
policy, err := cache.GetOrCompile(source)
if err != nil { return nil, err }
engine, err := policy.Bind(tuples)
if err != nil { return nil, err }

requests := []relgate.Request{
    {Principal: "user:1042", Action: "publish", Resource: "doc:plan",
        Attrs: map[string]string{"context.mfa": "true"}},
    {Principal: "user:2087", Action: "publish", Resource: "doc:plan",
        Attrs: map[string]string{"context.mfa": "true"}},
}
return engine.EvaluateBatch(requests), nil // Allow, then Deny due to the block
```

**Only compiled policy text goes in the cache.** Each cache belongs to its caller, evicts the least recently used entry and accepts zero capacity to disable storage. Bound policy size separately. Bindings share static rules while keeping relationship indexes separate. Requests and decisions are never stored in the policy cache. After revocation, use a fresh snapshot for new checks. An in-flight batch can finish on the snapshot it already holds.

Try both paths with the CLI. The example batch includes denials, so it prints four decisions and exits with status 1.

```sh
make cli
build/bin/relgate evaluate -policy examples/models.rg -tuples examples/models.tuples user:1042 publish doc:plan context.mfa=true
build/bin/relgate batch -policy examples/models.rg -tuples examples/models.tuples examples/models.requests
```

Use one request per line with space-separated `key=value` attributes. Use `-` for requests from stdin, or pass `-json snapshot.json` instead of policy and tuple paths. Blank lines and full-line comments are ignored. Invalid syntax rejects the file before evaluation. The CLI returns 0 for all allowed, 1 for any denial and 2 for any error. The native APIs accept an empty batch. The CLI requires at least one request.

For remote checks, [REST and gRPC batches](service/README.md#batch-decisions) accept 1–256 requests. The service loads policies and tuples from trusted sources and reuses the most recent compiled policy on reload.

### Choose a policy format

Convert a typed policy and its grants into a validated [v2 snapshot](examples/typed-v2.json). Conversion preserves rule order and decisions. Comments and layout are discarded.

```sh
build/bin/relgate to-json -policy examples/typed.rg -tuples examples/docs.tuples >build/typed.json
build/bin/relgate test -json build/typed.json examples/typed.tests
build/bin/relgate to-policy -json build/typed.json >build/restored.rg
build/bin/relgate to-tuples -json build/typed.json >build/restored.tuples
```


To export a legacy policy, run `build/bin/relgate to-json-v1 -policy examples/docs.rg -tuples examples/docs.tuples`. This rejects declarations that v1 cannot preserve. Run `make formats` for JSON → text → JSON conversions and cross-runtime decisions.

| Format | Best for | Example |
| --- | --- | --- |
| Block text | Named schemas, roles, permissions and typed rules | [Billing](examples/billing.rg) |
| JSON v3 | Machine-generated block snapshots | [Schema](relgate.v3.schema.json) |
| Line text | Handwritten rules, comments, [typed declarations](SPEC.md#typed-policies) and separate tuple updates | [Policy](examples/docs.rg) · [Tuples](examples/docs.tuples) |
| JSON v2 | Typed snapshots, preparation budgets and disjunctions | [Schema](relgate.v2.schema.json) |
| JSON v1 | Generated snapshots, API payloads and [JSON Schema](relgate.schema.json) validation | [Snapshot](examples/docs.json) |

All formats compile to the same native engines. JSON loading uses Serde in Rust, the Go standard library and Jackson Core on the JVM.

<details>
<summary><strong>Load a JSON snapshot</strong></summary>

Pass the JSON string to Rust `Engine::compile_json`, Go `relgate.CompileJSON`, or Java/Kotlin `Engine.compileJson`. In v1 and v2 each rule requires a `when` array. An empty array makes the rule unconditional within its scope.

</details>

## Updating and explaining decisions

Use Rust `Store::new`, Go `NewStore` or Java `new Engine.Store(engine)` to hold an engine.

- **Read** a fresh snapshot for each request. Readers holding an older snapshot keep its grants.
- **Update** relationships by passing removals and additions as two tuple texts. The store applies removals first and validates the whole change before publication. Duplicate adds and absent removals are idempotent.
- **Replace** the entire snapshot when changing policies.
- **Explain** a check with `explain` (Go `Explain`) to inspect rule and condition outcomes. Protect traces because they can reveal sensitive policy details.

<details>
<summary><strong>Tune reads, writes and Rust worker capacity</strong></summary>

Updates copy only the affected partitions of a 256-part relationship index and share untouched subject lists and policy data.

For a frequently checked object, add `prepare doc:plan viewer 100000` before the first rule or derivation. This builds a membership index for that specific lookup. The last number limits traversal work per index. Larger graphs fall back to ordinary traversal. An update rebuilds indexes that depend on the changed relationships before publishing the new snapshot. This includes nested group changes and new grants on previously empty paths. [Measure the write cost](bench/README.md#revocations-and-queued-checks) before enabling this on frequently updated data.

Rust applications can create `relgate::pool::CheckPool::new(Arc::new(store), 4, 128)` for four workers and 128 waiting jobs. Pass a `pool::Request` to `try_submit` and use `recv_timeout` on the returned receiver. Deny on overload, disconnection or timeout. Each job takes its snapshot when a worker starts it. An in-flight check can finish on the previous snapshot. Dropping the pool drains accepted jobs and joins workers.

</details>

## Performance

### How much does group depth matter?

On a chain of 50 groups, Cedar checked access faster than all three Relgate engines walking the graph on demand. Yellow **Prepared** bars show Relgate with membership precomputed for the same document. That brought check times below 0.4 µs in all three runtimes on this workload.

![Microseconds per check for direct access, one group and 50 groups. At 50 groups, prepared Relgate took 0.232–0.374 µs, Cedar 1.676 µs and OpenFGA 621.217 µs.](docs/assets/checks.svg)

Each panel starts at zero and uses the linear scale shown at its top right. OpenFGA has a separate panel to keep the smaller values readable. Compare the labels in microseconds across panels. One caller alternated allowed and denied checks on a fixed document. These local measurements exclude compilation and network calls. Cedar used a prebuilt hierarchy and OpenFGA used its in-memory resolver.

[Comparison table and methodology](bench/README.md#comparison-with-cedar-and-openfga) · [Raw samples](bench/results.csv)

### What changes with 1,024 documents?

Each document has two allowed readers, one blocked viewer and one unrelated account. All engines checked the same 4,096 requests per pass. The chart shows median trial percentiles, with a separate vertical scale in each panel.

![Document read latency at p50, p95 and p99 for Relgate, OpenFGA and Cedar](bench/compare/latency.svg)

Relgate used two rules with 4,096 tuples. Cedar evaluated the full set of 2,048 document policies. OpenFGA used its embedded resolver with memory and reopened SQLite stores. Policy layout and storage costs differ. These local measurements exclude RPC and do not predict production throughput.

[Method and reproduction steps](bench/compare/README.md) · [Trial results](bench/compare/results.csv)

### What does preparation cost on updates?

In the original single-index benchmark with 10,000 direct viewers and a nested group, the Rust median check fell from 94.139 to 0.370 µs. Rebuilding the index on each revocation or restoration raised the median update from 26.259 µs to 1.209 ms. Go and the JVM showed the same tradeoff.

![Median check and update times on one million tuples. Preparing membership made checks faster and updates slower across Rust, Go and the JVM.](docs/assets/updates.svg)

[Revocation tests and latency tables](bench/README.md#revocations-and-queued-checks) · [Raw measurements](bench/churn.csv) · [Reproduce the benchmarks](bench/README.md#reproduce)

### When can an update skip work?

We changed one group membership while a second document had 10,000 direct viewers. When that document was independent, reusing its index cut median update time from 1,251 to 71 µs in Rust, 978 to 43 µs in Go and 430 to 111 µs on the JVM.

When both documents inherited access through the group, both indexes needed rebuilding. Median latency rose 8% in Rust and 12% in Go and fell 14% on the JVM. Results varied across trials. Measure your own graph before enabling preparation.

![Median update latency for independent and shared indexes in Rust, Go and the JVM. All three engines saved time when the wide index was independent.](docs/assets/invalidation.svg)

With 16 documents sharing a group, an experimental incremental index reduced median write time in all three engines. Rust readers took longer to observe revocations, from 643 to 1,372 µs at the median. Production engines still rebuild affected indexes. [Read the concurrent update study](bench/shared/README.md).

[Method and results](bench/README.md#selective-invalidation) · [Raw measurements](bench/invalidation.csv)

## Mapping existing systems

| Source | Relgate representation |
| --- | --- |
| OpenFGA tuple with user `group:staff#member`, relation `viewer`, object `folder:work` | `{"user":"group:staff#member","relation":"viewer","object":"folder:work"}` |
| OpenFGA computed userset or tuple-to-userset | A derivation with a target on the same object or a `from` link to another object |
| Cedar principal, action and resource | The importer maps `User::"1042"`, `Action::"read"`, `Doc::"plan"` to `User:1042`, `read`, `Doc:plan` |
| Cedar permit and forbid | Matching forbids override permits. Rewrite conditions manually. |

Run `make cli` and try the [migration fixtures](examples/migration).

```sh
build/bin/relgate import-cedar examples/migration/docs.cedar >build/cedar.rg
build/bin/relgate import-model examples/migration/docs.fga user doc >build/model.rg
build/bin/relgate import-openfga examples/migration/grants.json >build/grants.tuples
build/bin/relgate check -policy build/model.rg -tuples build/grants.tuples user:1042 read doc:one
```

- The basic Cedar importer accepts unconditional permits and forbids with bare or equality scopes and `resource is Type`. Use simple identifiers and the `Action` type. Conditions, templates and hierarchy expressions are unsupported.
- For a validated OpenFGA schema 1.1 model, select one principal and resource type. Each resource relation becomes an action. The line-oriented subset covers direct subjects, usersets, unions, relation references and `from`. Computed-only relations reject direct grants. Terminal actions also accept intersections of distinct named relations or one named difference. Use the fixed snapshot tool below for wildcards and conditions. Import unconditional data from a `tuple_keys` envelope separately.

Run `make migration` to check the pinned upstream implementations against 177 recorded decisions (99 Cedar and 78 OpenFGA) and replay them across all three engines. CI runs `make migration-replay` using the recorded answers. These fixtures cover a subset. Validate your own source policies and compare decisions before switching systems.

### Validate a Cedar projection

Use a typed projection for one principal type, resource type and declared action set. The schema file accepts only `schema` and `field` lines. Supply complete, trusted, correctly typed attributes for every scoped comparison. Missing data denies the check and can differ from Cedar's handling of evaluation errors.

```sh
cd examples/migration
../../build/bin/relgate import-cedar scoped.cedar -schema scoped.schema -parents parents.tuples -principal User:2087 -resource Doc:one >../../build/scoped.rg
../../build/bin/relgate compare -policy ../../build/scoped.rg ../../tests/scoped.expected
cd ../..
```

The importer accepts validated Cedar with equality, matching type scopes, transitive entity membership and explicitly bound equality slots. One binding per slot applies to the whole input. Parent rows use `child parent ancestor`. Membership is expanded into a fixed list at import time. Reimport after hierarchy changes. Empty projections are rejected. A single `when` clause accepts flat comparisons joined by AND and OR. A single [`unless` clause](examples/migration/cedar.md) accepts a flat conjunction or a flat disjunction. Mixing AND and OR in that clause is unsupported. Nested expressions and functions are unsupported.

Prefix an import with `compatibility` for a JSON report. Unsupported input returns exit code 2 with no translated policy. Compare captured upstream decisions using `compare` with one `principal action resource [attributes]|allow` or `|deny` per line.

### Import a fixed OpenFGA snapshot

For richer models, `make fga` builds an optional offline converter with the pinned OpenFGA resolver. It accepts DSL or authorization model JSON, a nonempty `tuple_keys` file, and one principal and resource type. Use trusted, validated exports. This tool targets small, fixed snapshots.

```sh
make fga
build/bin/relgate-fga examples/migration/conditional.fga examples/migration/conditional.json user doc >build/conditional.rg
build/bin/relgate compare -policy build/conditional.rg tests/conditional.expected
```

The converter evaluates nested usersets, intersections, exclusions, typed wildcards and Boolean conditions. It enumerates the named principals, one representative of all other IDs, resources in the snapshot and every Boolean assignment. Rules for unnamed principals exclude any named exceptions. Supply all Boolean inputs as `context.NAME` at check time. Unsupported parameter types, embedded tuple context, resolver errors and projections above 8 fields or 100,000 checks abort the import.

**Rebuild and replace the whole policy after every model or tuple change.** The output encodes a point-in-time decision table. Updating Relgate tuples cannot revoke a grant encoded in these rules. For incremental updates, use `import-model` and `import-openfga` with the smaller supported subset.

## Service and project status

The [Go service](service/README.md) supports REST, gRPC, PostgreSQL snapshot reads and optional OTLP tracing. [Continuous delivery](deploy/README.md) publishes the verified image to `ghcr.io/ivanyugueros/relgate:main` after merges. Kubernetes rollout is opt-in.

## Roadmap

**Relgate 0.2 is in development.** All eight initial phases are on `main`. Independent security review is the first priority before sensitive use. Public SDK releases and a live Kubernetes rollout are still pending.

![Completed phases include the policy language, native engines, validation and updates, tools and benchmarks, service and delivery, typed JSON v2, migration tools and selective index updates. Five workstreams track readiness for 1.0.](design/assets/roadmap.svg)

<details>
<summary><strong>Explore the eight completed phases</strong></summary>

| Phase | What you can use today |
| --- | --- |
| 01 · Policy language | [Write policies](SPEC.md) with relationship checks, attributes and explicit forbids. |
| 02 · Native engines | [Embed Relgate](#embed) in Rust, Go, Java or Kotlin. |
| 03 · Validation and updates | [Validate typed policies](examples/typed.rg), apply atomic tuple changes and [explain decisions](#updating-and-explaining-decisions). |
| 04 · Tools and benchmarks | [Try the offline playground](#quick-start), use the [VS Code extension](editors/vscode) and [compare engines](#performance). |
| 05 · Service and delivery | [Serve REST and gRPC requests](service/README.md) and [pull verified service images](deploy/README.md) from GHCR. |
| 06 · Typed JSON | [Convert policies and tuples](#choose-a-policy-format) to JSON v2 and read existing v1 snapshots. |
| 07 · Migration | [Import supported Cedar and OpenFGA policies](#mapping-existing-systems) and compare decisions before switching. |
| 08 · Selective index updates | [Reuse unaffected indexes](#when-can-an-update-skip-work) when relationships change. |

</details>

### Progress toward 1.0

1. **[Independent security review](ROADMAP.md#1-independent-security-review)** — Review tenant isolation, parser consistency, revocation and service trust boundaries.
2. **[Shared group updates](ROADMAP.md#2-shared-group-updates)** — Compared four strategies against fresh traversal under concurrent reads.
3. **[Benchmarks at scale](ROADMAP.md#3-comparable-scale-benchmarks)** — Published [Cedar and persistent OpenFGA measurements](bench/compare/README.md).
4. **[Compatibility and authoring](ROADMAP.md#4-compatibility-and-authoring)** — Added JSON round trips, Cedar disjunctions and [schema-aware editor suggestions](editors/vscode).
5. **[Kubernetes readiness](ROADMAP.md#5-kubernetes-readiness)** — Replica checks passed locally. The [live rollout drill](deploy/README.md#isolated-cluster-drill) remains open.

[Full roadmap](ROADMAP.md) · [Release checklist](ROADMAP.md#release-checklist) · [Security guidance](SECURITY.md) · [Design system](design/README.md) · [Contributing](CONTRIBUTING.md)
