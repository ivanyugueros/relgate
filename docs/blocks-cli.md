# Author and migrate block policies

Build the CLI from the repository root with `make cli`. The examples below use [Billing](../examples/billing.rg) and its [relationship data](../examples/billing.tuples).

## Format and lint

```sh
build/bin/relgate fmt -policy examples/billing.rg >build/billing.rg
build/bin/relgate lint -policy build/billing.rg -tuples examples/billing.tuples
```

The formatter validates the policy before and after formatting, preserves comments and writes to standard output. Use `-policy -` to read standard input. Write to a separate file to avoid truncating the source. Lint checks the schema, policy and any supplied relationships. It warns on unconditional wildcard permits and untyped line policies. Warnings go to standard error. Invalid inputs return exit code 2.

## Evaluate a JSON request

```sh
cat >build/invoice.json <<'JSON'
{
  "principal": {
    "type": "Employee",
    "id": "1042",
    "department": "finance",
    "suspended": false
  },
  "action": "approve",
  "resource": {
    "type": "Invoice",
    "id": "2026-001",
    "department": "finance",
    "amount": 8500.75
  },
  "context": { "mfa": true }
}
JSON
build/bin/relgate evaluate -policy examples/billing.rg -tuples examples/billing.tuples build/invoice.json
```

`check`, `evaluate` and `explain` accept either a JSON request file or the original positional arguments. Use `-` for standard input. The `principal` and `resource` objects require string `type` and `id` keys. These two keys are reserved for identity. Other keys become attributes such as `principal.department`. Optional `context` follows the same scalar attribute rules. To pass an attribute literally named `id` or `type` on a principal or resource, use the positional CLI.

Attribute values may be strings, numbers or booleans. Numbers retain their JSON spelling with no floating-point conversion. Use plain decimal notation. Nulls, arrays, nested attribute objects, invalid identifiers and duplicate keys are rejected. Only send facts resolved by a trusted backend, especially roles, tenant IDs and authentication status. This JSON request shape is for the CLI. The service retains its [HTTP and gRPC formats](../service/README.md).

## Batch evaluation

```sh
printf '[%s, %s]\n' "$(cat build/invoice.json)" "$(cat build/invoice.json)" >build/requests.json
build/bin/relgate batch -policy examples/billing.rg -tuples examples/billing.tuples build/requests.json
```

Batch accepts a nonempty JSON array or the original one-request-per-line text format. It parses the entire file before evaluation. A malformed request file produces no partial decisions. Results preserve request order. The CLI returns 0 when all requests are allowed, 1 for a denial, or 2 for an evaluation or input error.

## Migrate legacy policies

```sh
build/bin/relgate migrate -policy examples/typed.rg -tuples examples/docs.tuples >build/migrated.rg
build/bin/relgate test -policy build/migrated.rg -tuples examples/docs.tuples examples/typed.tests
```

Migration consumes a typed line policy. It validates both forms against the supplied tuples, keeps identifiers, scopes, declaration types, tenant and budget settings, preparation plans and rule order. Supporting graph types become resources without actions. Computed and writable relations keep explicit derivations, which avoid introducing new action grants. Comments move to the beginning of the file. The tuple file stays separate. Replay your application checks before switching policies.

Untyped policies need an explicit type model first. Migration also rejects policies with the same principal and resource type, relations declared on the principal type, reserved `__role` fields or policy IDs beginning with `role_` or `perm_`. Invalid or unsupported input returns an error without writing a partial policy.

## Export and restore a snapshot

```sh
build/bin/relgate to-json -policy examples/billing.rg -tuples examples/billing.tuples >build/billing.json
build/bin/relgate to-policy -json build/billing.json >build/restored.rg
build/bin/relgate to-tuples -json build/billing.json >build/restored.tuples
build/bin/relgate evaluate -json build/billing.json build/invoice.json
```

Block policies use JSON v3. Snapshots carry policy tokens and tuples. The CLI reconstructs formatted source without comments. Typed line policies continue to use JSON v2. Conversion to v1 refuses block policies.
