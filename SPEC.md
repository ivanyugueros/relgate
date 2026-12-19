# Relgate language reference

## Required authorization models

**Every conforming Relgate engine MUST support RBAC, ABAC and ReBAC independently and together in one typed policy.** A policy author MAY use any subset. An implementation MUST evaluate a combined rule in one snapshot with the same decision semantics as a single-model rule.

| Model | Required capability | Current expression |
| --- | --- | --- |
| Role-based access control (RBAC) | Assign multiple roles to a principal, grant permissions to roles within a resource scope and inherit permissions through role membership. | A `role` entity has a `member` relation. Bind `role:reviewer#member` to a document’s `approver` relation and check `rel approver`. |
| Attribute-based access control (ABAC) | Evaluate typed principal, resource and context attributes, including comparisons between fields. | `principal.clearance >= resource.classification and context.mfa == true` |
| Relationship-based access control (ReBAC) | Resolve direct grants, nested usersets, computed relations and parent links. A cycle alone MUST grant nothing. | `derive doc viewer viewer from parent` followed by a `rel viewer` test |
| Composition | Require role membership, a separate relationship and an attribute condition in the same rule. | `permit publish_combined publish doc when rel publisher and rel viewer and context.mfa == true` |

### Decision invariants

- A request MUST deny by default. Allow requires a matching permit, no matching forbid and no evaluation error. Forbid precedence applies across all models regardless of rule order. A failed condition in a conjunction cannot be satisfied by a different test in that conjunction.
- Invalid declared attribute values and missing operands in scoped comparisons MUST deny. Separate permit rules are alternatives. Put mandatory checks together in a single conjunction or enforce a global restriction with a forbid.
- On a newly published snapshot, removing a role membership MUST remove every grant that depended solely on that membership. Independent grants MUST survive. A reader holding an earlier snapshot retains that version’s decisions.
- For equivalent inputs, Rust, Go and the JVM MUST agree on the decision, matching permit and forbid IDs and error. The explanation’s decision MUST equal the ordinary check. Block text and JSON v3, typed line text and JSON v2, prepared indexes and ordinary traversal MUST preserve these results. Existing v1 snapshots retain their defined subset.

### Scope and trust boundaries

Graph-based roles use ordinary entities and usersets. A senior role inherits a reviewer’s permissions when its member set is included in the reviewer role. A trusted scalar `principal.role` can model one active role. An attribute of that name does not create role memberships. The application controls assignment, session activation and separation of duties. Relgate provides no dedicated role administration or conflict constraint syntax.

The host authenticates the principal, supplies trusted attributes and controls writes to roles, policies and relationship data. Isolate tenant graphs, including intermediate roles and groups. See [security guidance](SECURITY.md).

### Compatibility checks

Run `make models` with the [reference policy](examples/models.rg), [assignments](examples/models.tuples) and [expected decisions](tests/models.txt). The suite tests each model, removes one requirement at a time from a combined request, and exercises conflicting grants and blocks. Language and runtime changes MUST keep these capabilities and add shared regression cases for changed behavior.

## Block schemas

Use [Billing](examples/billing.rg) for role inheritance and multi-entity policies, or [Documents](examples/documents.rg) for groups and parent links. Each engine compiles the same UTF-8 source locally. A snapshot holds one named schema with multiple principal and resource types. The name identifies the schema in source. It does not isolate tenants or create a namespace for entity IDs.

### Grammar

Names use ASCII letters, digits, hyphens and underscores. They are case sensitive. Whitespace separates names. Braces and punctuation can touch their neighbors. A `//` comment runs to the end of the line. In this grammar braces outside quotes mean repetition and square brackets outside quotes mean optional content.

```ebnf
source     = "schema" atom "{" {declaration} "}" {role | policy}
declaration = "principal" atom "{" {attribute} "}"
            | "resource" atom "{" {attribute | section} "}"
            | "actions" atom "{" atom {atom} "}"
            | "context" "{" {attribute} "}"
            | "tenant" atom | "limit" integer
            | "prepare" entity atom integer
            | "derive" atom atom atom ["from" atom]
attribute  = atom ":" ("String" | "Boolean" | "Integer" | "DateTime" | "Decimal")
section    = "relations" "{" {atom ":" path {"|" path}} "}"
           | "permissions" "{" {atom ":" path {"or" path}} "}"
           | "computed" "{" {atom} "}"
path       = atom ["." atom]
role       = "role" atom "{" ["inherits" atom]
             ["permissions" "{" {atom ":" "[" atom {"," atom} "]"} "}"] "}"
policy     = "policy" atom "{" ("permit" | "forbid") scope "to" scope "on" scope
             ["when" "{" condition {("and" | "or") condition} "}"] "}"
condition  = "principal" "in" "resource" "." atom
           | field [("==" | "!=" | "<" | "<=" | ">" | ">=") (value | decimal)
                   | ("in" | "notin") "[" (atom | entity) {"," (atom | entity)} "]"]
```

The [line grammar](#line-format) defines `atom`, `entity`, `scope`, `field` and `value`. In blocks, punctuation including dots and colons forms separate tokens. Integers and times follow the signed 64-bit rules below. A bare condition must be Boolean. For example, `context.mfa` means `context.mfa == true`. AND binds more tightly than OR. All scoped conditions are evaluated. A missing operand denies the request even if a different branch matches.

### Entity and action dispatch

- Declare at least one principal and one resource with an action. Entity type names must be distinct across both categories. Resources without actions can serve as intermediate graph nodes. Up to 256 principal and addressable resource pairs may share a snapshot.
- The three policy scopes select the principal type, action and resource type in order. A wildcard covers only declared combinations. A concrete action on `*` applies only to resources supporting that action. A rule must apply to at least one combination and type-check on every applicable pair.
- Fields belong to the enclosing type or shared context. A request outside the schema denies with `invalid request`. A malformed supplied value for a declared field denies with `invalid attribute`. A comparison between unlike types fails compilation. An absent field used by a scoped condition denies with `missing attribute`.
- `Decimal` uses signed 64-bit millionths. The range is −9223372036854.775808 through 9223372036854.775807. Supply an optional minus sign, a whole part without leading zeros except zero itself, and an optional decimal point with one to six digits. Exponents, rounding, integer-field comparisons and decimal lists are unsupported. Whole-number literals are valid decimal operands. `DateTime` uses Unix seconds.
- Tenant checks, traversal limits and preparation budgets retain the semantics of the [typed line declarations](#typed-policies). The tuple format is unchanged.

### Grants and restrictions

A relation declares permitted subject types. For example, `viewer: Employee | Group.member` allows direct employees and membership through a group. Represent the latter as `Group:staff#member viewer Invoice:42` in the tuple data. Declaring a relation alone grants no action.

A resource permission such as `read: viewer or edit or parent.read` declares a computed relation, an action and a matching permit. A parent path follows a direct relation to another resource. Computed relations reject direct writes. Use the separate `computed` and `derive` declarations when a derivation should create no implicit permit. The [migration command](docs/blocks-cli.md#migrate-legacy-policies) uses this distinction to preserve existing restrictions.

A role grants each action in its permissions to its own members and descendants. Only one parent is permitted. Cycles, unknown parents and duplicate grants fail compilation. The trusted application supplies one active `principal.role` string. If any principal declares `role: String`, only principal types declaring it receive role grants. Otherwise all principal types are eligible. Missing or unknown active roles grant nothing through the role mechanism. Use ordinary membership relations for simultaneous roles or object-specific assignments.

**Every grant is an alternative path to access.** An unconditional role grant for approval can allow approval even when an MFA condition in a separate permit fails. For mandatory conditions, use one combined permit or a forbid applying to all grant paths. Matching forbids always win.

Decisions list implicit permission matches as `perm_RESOURCE_PERMISSION`, role grants as `role_ROLE_RESOURCE_ACTION`, then explicit policies in source order. The prefixes `perm_` and `role_` and the field name `__role` are reserved. Generated IDs must also be unique. A single bound graph serves all request scopes. Publishing new tuples updates the graph atomically. A cached plan retains no per-request facts or decisions.

### JSON v3

The [v3 schema](relgate.v3.schema.json) describes the portable token representation. A snapshot contains the string version `"3"`, ordered `tokens` and ordered `tuples`. Each token is one object with a single string property `value`. For example, `context.mfa` becomes three entries for `context`, `.` and `mfa`. A two-character comparison such as `<=` is one token. Comments and layout are excluded. The tuple objects use the v1 shape.

Use `relgate to-json` to generate snapshots and `relgate to-policy` to restore readable source. Each native reader validates the token stream and compiles its own execution plan. The file contains no machine code or cached decisions. JSON Schema validates structure only. Compile the original document to catch duplicate keys, invalid references and type errors. Use the separate [request JSON](examples/invoice.json) for CLI evaluation.

Run `make blocks` to check text, snapshot round trips, migration, explicit blocks, inheritance, malformed inputs and revocation across all engines.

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

## Typed policies

For policies maintained by several people, start with [the typed example](examples/typed.rg). Declarations go before the first rule or derivation and use the same line tokenizer. The JSON v1 format and the original line format retain their existing semantics.

```text
schema user doc read edit
tenant tenant
limit 10000
field context.level int
field context.now time
field resource.expires time
field principal.role string
relation group member user group#member
relation doc viewer user group#member
permit read_docs read doc when rel viewer and context.level >= 2
forbid expired * doc when context.now >= resource.expires or principal.role in suspended,disabled
```

- `schema PRINCIPAL_TYPE RESOURCE_TYPE ACTION...` declares one type pair and a nonempty set of distinct action atoms. Compile separate snapshots for other pairs. Wildcard scopes stay within this schema. Requests outside the schema deny with `invalid request`.
- `computed TYPE NAME` declares a typed relation with no direct subjects. It requires at least one derivation. Tuple loads and updates targeting it fail, and it cannot act as the parent link in a `from` clause.
- `relation TYPE NAME SUBJECT...` declares the allowed direct subject types or usersets. The subject list is nonempty. For instance, `group#member` must refer to a declared relation. Tuples, relationship tests and derivations must reference declared relations. A parent link must allow only direct types and each must declare the target relation. Direct tuple types are checked at load and update. The compiler does not prove that every possible derivation is reachable.
- `field PATH TYPE` declares a dotted attribute of type `string`, `bool`, `int` or `time`. Attribute maps still carry strings. Boolean values are exactly `true` or `false`. Integers and Unix timestamps in seconds are signed 64-bit canonical decimal strings. Leading zeros, plus signs and negative zero are invalid. Timestamps are supplied by the caller. All supplied declared values are checked before evaluation. Invalid values deny with `invalid attribute`. Unreferenced extra keys are ignored.
- Equality requires like types. Ordered comparisons `<`, `<=`, `>`, `>=` require two integers or two timestamps. The right operand may be a compatible field or a literal. `in` and `notin` take a nonempty comma-separated list of literals with no spaces. String literals use atoms or entity tokens. The built-in principal and resource fields have their declared entity types.
- `and` binds tighter than `or`. All tests in scoped rules are evaluated, even in an alternative branch. A missing operand still denies the request. Parentheses are unsupported.
- `tenant KEY` requires trusted nonempty, equal `principal.KEY` and `resource.KEY` attributes before any rule can apply. Mismatch or absence returns `tenant mismatch`. Supply these attributes from authoritative data. Keep each tenant's relationship graph separate. Endpoint comparison alone cannot isolate intermediate groups.
- `prepare OBJECT RELATION N` may appear once per object and relation before the body, with or without a schema. In typed mode the object must have the resource type and the relation must be declared. N is a canonical decimal integer from 1 to 1000000. At compilation, traverse the relation with a separate budget of N units. Track each object and relation read during traversal, including empty lookups, parent links and the visited prefix of capped walks. Before publishing a tuple update, rebuild indexes whose dependencies changed, including changes in subject order. Reuse other indexes from the old snapshot. Discard incomplete indexes and walk on demand. A completed index records the traversal cost to each first match and the full cost of a miss. Charge these costs against the request limit as for an ordinary traversal. Preparation never caches a final authorization decision. Bound the total number of declarations separately.
- `limit N` may appear once before the body, even without a schema. N is a canonical decimal integer from 1 to 1000000000. Each scoped rule, test, OR separator, visited tuple, derivation and inspected parent link costs one unit. Identical relationship checks reuse results within a request. Traversal is breadth first in insertion order. Exhaustion denies with `evaluation limit` and clears matching IDs. No implicit budget applies without this declaration. Bound the number and size of inputs separately.

The compiler indexes rules by action and resource type. Evaluation merges four exact and wildcard buckets in source order. The explanation API returns each completed scoped rule, its effect, whether it matched and the condition booleans in source order. On exhaustion the explanation may be partial. Only the final decision is authoritative.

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

Requests contain two entity IDs, one action atom and a flat string map. Invalid IDs or actions yield a denial with `invalid request` and no matching IDs. The principal and resource fields always resolve to the supplied IDs. Dotted names resolve by exact map key. Other right-hand tokens are literal strings. The words principal and resource are reserved field references. Equality uses exact strings without normalization or coercion.

Evaluate every rule whose action and resource type match or use a wildcard. An unconditional rule matches immediately. In a conjunction all tests must pass. Typed rules can also use disjunctions. Separate permit rules express alternatives. Every scoped comparison is checked even when an earlier test failed. A missing operand fails that test and sets the request error to `missing attribute`.

Report all matching permit and forbid IDs in source order within each list. Allow only when there is no error, at least one permit matches and no forbid matches. Otherwise deny. Successful evaluation represents absence of error as Rust None, Go empty string or JVM null.

## Policy reuse and batch decisions

Compiling a text policy validates its declarations, derivations and rules independently of tuples. Binding that policy to a tuple file MUST produce the same observable result as compiling both inputs together, including tuple order, duplicate costs and validation errors. Binding failure MUST NOT publish a partial snapshot or change an existing binding.

A policy cache may reuse the compiled plan for identical source text. It MUST NOT carry relationship data from a binding, request attributes or decisions between checks. Literal values and imported grants encoded directly in policy text remain part of that policy. Recompile a changed fixed-snapshot import after upstream revocation.

For a snapshot and a sequence of N requests, batch evaluation MUST return N ordered decisions equal to independent checks on that same snapshot. This includes duplicate requests, errors and matching IDs. Budget exhaustion or missing data denies only the affected item. A malformed transport envelope or unavailable snapshot fails the whole operation. Authenticate and supply trusted attributes for every item.

## Conformance format

Each non-comment line in tests/cases.txt contains eight pipe-separated columns. They hold policy, tuples, request, attributes, outcome, permit IDs, forbid IDs and error. Semicolons encode newlines in the first two columns. Requests use principal, action and resource order. Attributes use space-separated key=value pairs. ID lists use commas. The outcome is allow, deny or reject (compile failure).

The generated model, block and format suites also accept a first column prefixed with `json:` containing a compact v1, v2 or v3 snapshot. In text fixtures a tilde encodes a union pipe. The tuple column is then empty because the snapshot carries the tuples. The remaining columns have the same meaning.

## Typed JSON v2

The [v2 schema](relgate.v2.schema.json) adds an ordered `declarations` array to the v1 envelope and uses the string version `"2"`. Supply exactly one schema declaration. As in text, schema-dependent declarations follow it. Array order determines compilation order. The v1 schema remains unchanged.

| Declaration kind | Additional string fields |
| --- | --- |
| schema | principal, resource, actions |
| tenant | key |
| limit | max |
| prepare | object, relation, max |
| field | path, type |
| relation | type, name, subjects |
| computed | type, name |

Use comma-separated tokens without spaces for actions, subjects and membership lists. The ordered `when` array joins adjacent tests with AND. Insert `{"join":"or"}` between nonempty groups for OR. Leading, trailing or consecutive separators are invalid. The same operators, type checks, missing-attribute rules and budgets apply as in typed text. For example, `[{"relation":"viewer"},{"join":"or"},{"left":"context.level","op":">=","right":"2"}]` tests viewer access or a minimum level.

All v1 token and duplicate-key restrictions still apply. JSON Schema verifies structure. Compile the original document to validate names, ranges, separators, references and types. Conversion preserves decisions and rule order, discarding whitespace and comments.
