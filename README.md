# Relgate

Relgate is an MIT-licensed, embedded authorization engine for Rust, Go and the JVM (Java and Kotlin). All three engines load the same JSON snapshot and make decisions locally. They require no service, foreign function interface or network calls at runtime. JSON loading uses Serde in Rust, the Go standard library, and Jackson Core on the JVM.

Start with [the JSON example](examples/docs.json), [the JSON Schema](relgate.schema.json), or [benchmark results against Cedar and OpenFGA](bench/README.md).

## Try it

Run `make test` with Make, curl, sha256sum, stable Rust and Cargo, Go 1.20+, a JDK 17+ and Kotlin/JVM on your PATH. Individual targets are `make rust`, `make go`, `make jvm` and `make kotlin`. The JVM targets build `build/relgate.jar`. The first build downloads dependencies. The [Kotlin example](examples/Check.kt) runs two checks against [examples/docs.json](examples/docs.json).

The snapshot combines derivations, rules and relationship tuples. The `when` array is required. An empty array makes the rule unconditional within its action and resource scope.

```json
{
  "version": "1",
  "derivations": [
    {"type": "doc", "relation": "viewer", "target": "editor"},
    {"type": "doc", "relation": "viewer", "target": "viewer", "from": "parent"}
  ],
  "rules": [
    {
      "id": "read_docs",
      "effect": "permit",
      "action": "read",
      "resource": "doc",
      "when": [
        {"relation": "viewer"},
        {"left": "principal.tenant", "op": "==", "right": "resource.tenant"},
        {"left": "context.mfa", "op": "==", "right": "true"}
      ]
    },
    {
      "id": "blocked",
      "effect": "forbid",
      "action": "*",
      "resource": "doc",
      "when": [{"relation": "blocked"}]
    }
  ],
  "tuples": [
    {"user": "user:alice", "relation": "member", "object": "group:staff"},
    {"user": "group:staff#member", "relation": "viewer", "object": "folder:work"},
    {"user": "folder:work", "relation": "parent", "object": "doc:plan"},
    {"user": "user:bob", "relation": "editor", "object": "doc:plan"},
    {"user": "user:bob", "relation": "blocked", "object": "doc:plan"}
  ]
}
```

Alice can read the plan through her group and the parent folder when her tenant matches and MFA is verified. Bob qualifies as a viewer through his editor grant. His blocked relationship overrides that permit.

## Embed

Compile once per immutable snapshot. The examples below assume the application has loaded the JSON file as a string called snapshot. Populate attributes from trusted sources, including authenticated session state. Enforce the returned allowed flag. Matching rule IDs are diagnostics and can include permits on denied requests.

**Rust** · Add `relgate = { path = "../relgate/rust" }` under dependencies, adjusting the path as needed.

```rust
let engine = relgate::Engine::compile_json(&snapshot).expect("invalid snapshot");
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
engine, err := relgate.CompileJSON(snapshot)
if err != nil { return false, err }
decision := engine.Check("user:alice", "read", "doc:plan", map[string]string{
    "principal.tenant": "acme", "resource.tenant": "acme", "context.mfa": "true",
})
return decision.Allowed, nil
```

**Java** · Put both `build/relgate.jar` and `build/jackson-core-2.20.1.jar` on the classpath. Kotlin uses the same public methods.

```java
var engine = relgate.Engine.compileJson(snapshot);
var decision = engine.check("user:alice", "read", "doc:plan", java.util.Map.of(
    "principal.tenant", "acme", "resource.tenant", "acme", "context.mfa", "true"));
return decision.allowed();
```

The original line format remains available via `Engine::compile`, `relgate.Compile` and `Engine.compile`. See [the text policy](examples/docs.rg) and [tuple file](examples/docs.tuples) for the equivalent snapshot.

## Mapping existing systems

| Source | Relgate representation |
| --- | --- |
| OpenFGA tuple with user `group:staff#member`, relation `viewer`, object `folder:work` | `{"user":"group:staff#member","relation":"viewer","object":"folder:work"}` |
| OpenFGA computed userset or tuple-to-userset | A derivation with a target on the same object or a `from` link to another object |
| Cedar principal, action and resource | Map identifiers explicitly, for example `User::"alice"`, `Action::"read"`, `Doc::"plan"` to `user:alice`, `read`, `doc:plan` |
| Cedar conditions and effects | Flat string comparisons and relationship tests in permit and forbid rules |

This is a new language. It does not import Cedar policies or OpenFGA models, implement their APIs, or guarantee equivalent decisions. Missing attributes cause a request-wide denial for scoped rules. There is no schema validator, wildcard tuple subject, conditional tuple, typed expression system, storage service or automatic synchronization. Reject unsupported source constructs during migration. Dropping conditions can broaden access.

## Deployment and contributions

This initial release has no independent security audit. Validate relationship writes and model names in the application. Unknown relations have no matches, so a misspelled forbid relation can leave access open. Bound snapshot sizes and request work externally. Rebuild and atomically replace snapshots when grants change. Ensure stale snapshots cannot continue granting revoked access.

See [the language specification](SPEC.md) and [shared cases](tests/cases.txt). For changes to semantics, update both, implement the behavior in all three engines and run `make test`.
