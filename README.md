# Relgate

Relgate is an MIT-licensed, embedded authorization engine for Rust, Go and the JVM (Java and Kotlin). All three engines accept the same policy language and make decisions locally. They require no service, foreign function interface or network calls at runtime. JSON loading uses Serde in Rust, the Go standard library, and Jackson Core on the JVM.

**Write policies by hand in [Relgate syntax](examples/docs.rg).** Each rule fits on one line, comments explain intent, and [relationship data](examples/docs.tuples) can change independently. For generated configurations or schema-aware tooling, use a [JSON snapshot](examples/docs.json) with the [JSON Schema](relgate.schema.json). Both formats compile to the same engine. The [typed policy syntax](SPEC.md#typed-policies) is available in text policies only.

[Benchmarks against Cedar and OpenFGA](bench/README.md) measure checks after compilation. They do not measure format parsing speed.

## Try it

Run `make test` with Make, curl, sha256sum, Rust 1.85+ and Cargo, Go 1.20+, a JDK 17+ and Kotlin/JVM on your PATH. Individual targets are `make rust`, `make go`, `make jvm` and `make kotlin`. The JVM targets build `build/relgate.jar`. The first build downloads dependencies. The [Kotlin example](examples/Check.kt) verifies that both formats return identical decisions for Alice and Bob.

```text
// Editors can read. A document inherits viewers from its folder.
derive doc viewer editor
derive doc viewer viewer from parent
permit read_docs read doc when rel viewer and principal.tenant == resource.tenant and context.mfa == true
forbid blocked * doc when rel blocked
```

The tuple file lists the subject, relation and object for each grant.

```text
user:alice member group:staff
group:staff#member viewer folder:work
folder:work parent doc:plan
user:bob editor doc:plan
user:bob blocked doc:plan
```

Alice can read the plan through her group and the parent folder when her tenant matches and MFA is verified. Bob qualifies as a viewer through his editor grant. His blocked relationship overrides that permit.

## Typed example and CLI

Run `make cli` and try these commands from the repository root.

```sh
build/bin/relgate validate -policy examples/typed.rg -tuples examples/docs.tuples
build/bin/relgate test -policy examples/typed.rg -tuples examples/docs.tuples examples/typed.tests
build/bin/relgate explain -policy examples/typed.rg -tuples examples/docs.tuples user:alice read doc:plan principal.tenant=x resource.tenant=x context.mfa=true context.now=10 resource.expires=20
build/bin/relgate check -json examples/docs.json user:alice read doc:plan principal.tenant=x resource.tenant=x context.mfa=true
build/bin/relgate fmt -policy examples/typed.rg
```

The check and explain commands exit 0 on allow, 1 on policy denial and 2 on error. Test files contain one expected outcome and request per line. Formatting prints to stdout. Attributes in these local examples are test data.

Run `make playground` with Go 1.24+ and Python 3, then open `build/playground.html` offline. It embeds the Go engine compiled to WebAssembly. Edit rules, tuples and attributes to inspect the decision. For VS Code, install the VSIX built from [editors/vscode](editors/vscode) for highlighting and snippet completion.

## Embed

Compile once per immutable snapshot. The examples below assume the application has loaded the policy and tuple files into strings called `policy` and `tuples`. Populate attributes from trusted sources, including authenticated session state. Enforce the returned allowed flag. Matching rule IDs are diagnostics and can include permits on denied requests.

**Rust** · Add `relgate = { path = "../relgate/rust" }` under dependencies, adjusting the path as needed.

```rust
let engine = relgate::Engine::compile(&policy, &tuples).expect("invalid snapshot");
let attrs = std::collections::HashMap::from([
    ("principal.tenant".into(), "acme".into()),
    ("resource.tenant".into(), "acme".into()),
    ("context.mfa".into(), "true".into()),
]);
let decision = engine.check("user:alice", "read", "doc:plan", &attrs);
assert!(decision.allowed);
```

**Go** · For local use, add `require github.com/ivanyugueros/relgate/go v0.0.0` and `replace github.com/ivanyugueros/relgate/go => ../relgate/go` to go.mod and import `"github.com/ivanyugueros/relgate/go"`.

```go
engine, err := relgate.Compile(policy, tuples)
if err != nil { return false, err }
decision := engine.Check("user:alice", "read", "doc:plan", map[string]string{
    "principal.tenant": "acme", "resource.tenant": "acme", "context.mfa": "true",
})
return decision.Allowed, nil
```

**Java** · Put both `build/relgate.jar` and `build/jackson-core-2.20.1.jar` on the classpath. Kotlin uses the same public methods.

```java
var engine = relgate.Engine.compile(policy, tuples);
var decision = engine.check("user:alice", "read", "doc:plan", java.util.Map.of(
    "principal.tenant", "acme", "resource.tenant", "acme", "context.mfa", "true"));
return decision.allowed();
```

## Updating and explaining decisions

Use Rust `Store::new`, Go `NewStore` or Java `new Engine.Store(engine)` to hold an engine. The store exposes snapshot, replace and update operations (capitalized in Go). Update takes two tuple texts and removes grants before adding grants. It validates the complete change before publication. Duplicate adds and absent removals are idempotent. Readers holding old snapshots continue seeing them, so get a fresh snapshot for each request. Updates copy the top-level maps and share untouched tuple lists. Large frequent updates can be expensive.

Call `explain` (Go `Explain`) with the same arguments as check for rule and condition outcomes. Never grant access based on a single rule in a trace. Explanations can reveal sensitive policy details.

## JSON for integrations

Use the [JSON snapshot](examples/docs.json) when a program generates policies, an editor validates fields, or an API needs a single document. Pass the JSON string to Rust `Engine::compile_json`, Go `relgate.CompileJSON`, or Java/Kotlin `Engine.compileJson`. Each rule requires a `when` array. An empty array makes the rule unconditional within its scope.

## Mapping existing systems

| Source | Relgate representation |
| --- | --- |
| OpenFGA tuple with user `group:staff#member`, relation `viewer`, object `folder:work` | `{"user":"group:staff#member","relation":"viewer","object":"folder:work"}` |
| OpenFGA computed userset or tuple-to-userset | A derivation with a target on the same object or a `from` link to another object |
| Cedar principal, action and resource | The importer maps `User::"alice"`, `Action::"read"`, `Doc::"plan"` to `User:alice`, `read`, `Doc:plan` |
| Cedar conditions and effects | Flat string comparisons and relationship tests in permit and forbid rules |

Use `relgate import-cedar FILE` for unconditional permit/forbid statements matching exactly one principal, action and resource by equality. Use `relgate import-openfga FILE` for a JSON object with a `tuple_keys` array of unconditional tuples. Each prints text to stdout. Unsupported syntax fails the import. These tools cover a narrow subset and provide no general model translation or equivalence guarantee. Compare decisions against your source system before migration.

## Service and project status

[Service setup](service/README.md) covers REST, gRPC, PostgreSQL, telemetry and Helm. See [security guidance](SECURITY.md), [contributing](CONTRIBUTING.md) and [release status](ROADMAP.md). This is a development build. An independent security review and public registry releases remain outstanding.
