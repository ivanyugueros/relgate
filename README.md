# Relgate

Relgate is an MIT-licensed, embedded authorization engine for Rust, Go and the JVM (Java and Kotlin). Each implementation parses the same policy text and checks a local snapshot of relationships. All three use only their standard libraries. No service, foreign function interface or network call is required.

## Try it

Run `make test` with Make, stable Rust and Cargo, Go 1.20+, a JDK 17+ and Kotlin/JVM on your PATH. Individual targets are `make rust`, `make go`, `make jvm` and `make kotlin`. The JVM targets build `build/relgate.jar`. The [Kotlin example](examples/Check.kt) runs two requests against this policy.

```text
derive doc viewer editor
derive doc viewer viewer from parent
permit read_docs read doc when rel viewer and principal.tenant == resource.tenant and context.mfa == true
forbid blocked * doc when rel blocked
```

The relationship file stores one subject, relation and object per line.

```text
user:alice member group:staff
group:staff#member viewer folder:work
folder:work parent doc:plan
user:bob editor doc:plan
user:bob blocked doc:plan
```

Alice can read the plan through her group and the parent folder when her tenant matches and MFA is verified. Bob qualifies as a viewer through his editor grant. His blocked relationship overrides that permit.

## Embed

Compile once per immutable snapshot. The examples below assume the application has loaded the two files as strings called policy and tuples. Populate attributes from trusted sources, including authenticated session state. Enforce the returned allowed flag. Matching rule IDs are diagnostics and can include permits on denied requests.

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

**Go** · For local use, add `require relgate v0.0.0` and `replace relgate => ../relgate/go` to go.mod and import `"relgate"`.

```go
engine, err := relgate.Compile(policy, tuples)
if err != nil { return false, err }
decision := engine.Check("user:alice", "read", "doc:plan", map[string]string{
    "principal.tenant": "acme", "resource.tenant": "acme", "context.mfa": "true",
})
return decision.Allowed, nil
```

**Java** · Put the JAR on the classpath. Kotlin uses the same public methods.

```java
var engine = relgate.Engine.compile(policy, tuples);
var decision = engine.check("user:alice", "read", "doc:plan", java.util.Map.of(
    "principal.tenant", "acme", "resource.tenant", "acme", "context.mfa", "true"));
return decision.allowed();
```

## Mapping existing systems

| Source | Relgate representation |
| --- | --- |
| OpenFGA tuple with user `group:staff#member`, relation `viewer`, object `folder:work` | `group:staff#member viewer folder:work` |
| OpenFGA computed userset or tuple-to-userset | `derive doc viewer editor` or `derive doc viewer viewer from parent` |
| Cedar principal, action and resource | Map identifiers explicitly, for example `User::"alice"`, `Action::"read"`, `Doc::"plan"` to `user:alice`, `read`, `doc:plan` |
| Cedar conditions and effects | Flat string comparisons and relationship tests in permit and forbid rules |

This is a new language. It does not import Cedar policies or OpenFGA models, implement their APIs, or guarantee equivalent decisions. Missing attributes cause a request-wide denial for scoped rules. There is no schema validator, wildcard tuple subject, conditional tuple, typed expression system, storage service or automatic synchronization. Reject unsupported source constructs during migration. Dropping conditions can broaden access.

## Deployment and contributions

This initial release has no independent security audit. Validate relationship writes and model names in the application. Unknown relations have no matches, so a misspelled forbid relation can leave access open. Bound snapshot sizes and request work externally. Rebuild and atomically replace snapshots when grants change. Ensure stale snapshots cannot continue granting revoked access.

See [the language specification](SPEC.md) and [shared cases](tests/cases.txt). For changes to semantics, update both, implement the behavior in all three engines and run `make test`.
