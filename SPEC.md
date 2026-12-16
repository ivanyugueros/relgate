# Relgate language v1

## Line format

The policy and tuple snapshot are separate UTF-8 texts. One statement occupies one LF-delimited line. Spaces, tabs and CR separate tokens. Blank lines and lines whose first token starts with `//` are ignored. No inline comments. Tokens are case sensitive. In the grammar, brackets indicate optional parts and braces indicate repetition.

```ebnf
atom       = [A-Za-z0-9_-]+
entity     = atom ":" atom
scope      = atom | "*"
policyLine = ("permit" | "forbid") id actionScope resourceTypeScope
             ["when" test {"and" test}]
           | "derive" type relation target ["from" parentRelation]
test       = "rel" relation | field ("==" | "!=") value
field      = "principal" | "resource"
           | ("principal" | "resource" | "context") "." atom
value      = field | atom | entity
tupleLine  = entity ["#" relation] relation entity
```

Entity, userset and dotted field names each form a single token. IDs, types and relation names are atoms. Both scopes use the scope production. Rule IDs must be unique across both effects. Malformed lines reject the entire snapshot with a 1-based line number. Compilation checks the policy first.

## JSON snapshot

An optional JSON snapshot packages policy and tuple data in one UTF-8 object. See [the schema](relgate.schema.json) and [worked example](examples/docs.json). Require exactly four keys.

- `version` is the string `"1"`.
- `derivations` is an array of objects with type, relation, target and optional from. The from field names the parent relation.
- `rules` is an ordered array of objects with id, effect, action, resource and when. Resource selects the type. Each when element is either a relation object or a comparison with left, op and right. All conditions must match. Use an empty array for an unconditional rule.
- `tuples` is an array of objects with user (entity or userset), relation and object (entity).

All scalar values are strings with the token syntax below. For instance, use `"true"` for a string comparison. No implicit boolean or numeric conversions occur. Nulls, unknown fields, duplicate keys, duplicate rule IDs, missing required keys, malformed tokens and unsupported versions reject the snapshot. The compiler checks duplicate keys and rule IDs even where schema tools cannot. Pass the original document to the compiler to preserve duplicate-key detection.

JSON compiles to the same rules as the line format. If the underlying compiler reports a policy line number, it counts derivations first and then rules. Tuple lines count from one in array order.

## Relationship semantics

For a fixed principal, evaluate a relation on an object as the union of these paths.

1. An exact subject in a matching tuple grants the relation.
2. A subject such as `group:g#member` grants it to principals related by member to group:g.
3. A matching derive statement grants it through the target relation on the same object.
4. With `from`, follow each direct entity subject of the named parent relation on this object. Evaluate the target on that subject. This step ignores usersets and computed parent links.

Derivations apply only to objects of the stated type. Traverse each (object, relation) pair at most once per lookup. A cycle without a path to the principal grants nothing. Duplicate edges have no effect. Every tuple is a direct grant to its named relation, even when that relation also has derivations.

## Decisions

Requests contain two entity IDs, one action atom and a flat string map. Invalid IDs or actions yield a denial with `invalid request` and no matching IDs. The principal and resource fields always resolve to the supplied IDs. Dotted names resolve by exact map key. Other right-hand tokens are literal strings. The words principal and resource are reserved field references. Comparisons use exact string equality without normalization or coercion.

Evaluate every rule whose action and resource type match or use a wildcard. An unconditional rule matches immediately. All tests of a conditional rule must pass. Separate permit rules express alternatives. Every scoped comparison is checked even when an earlier test failed. A missing operand fails that test and sets the request error to `missing attribute`.

Report all matching permit and forbid IDs in source order within each list. Allow only when there is no error, at least one permit matches and no forbid matches. Otherwise deny. Successful evaluation represents absence of error as Rust None, Go empty string or JVM null.

## Conformance format

Each non-comment line in tests/cases.txt contains eight pipe-separated columns. They hold policy, tuples, request, attributes, outcome, permit IDs, forbid IDs and error. Semicolons encode newlines in the first two columns. Requests use principal, action and resource order. Attributes use space-separated key=value pairs. ID lists use commas. The outcome is allow, deny or reject (compile failure).
