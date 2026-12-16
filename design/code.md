# Code language

How `.rg` policies and `.tuples` look on every surface: editor, docs, playground and slides.

## Reading a rule

```
permit read_docs read doc when rel viewer and principal.tenant == resource.tenant and context.mfa == true
```

Effect, rule ID, action, resource type, then the tests. `rel viewer` follows a relationship. `principal.tenant == resource.tenant` compares attributes. `context.mfa == true` reads the request. All three kinds sit in one line, and the colors keep them apart.

## House style

- Keep one statement per line. That is the language's own rule, so let long lines scroll and never wrap them.
- Order a typed policy as `schema`, `tenant`, `limit`, `field`, `relation`, `derive`, then rules.
- Put `permit` rules before `forbid` rules.
- Inside a rule, put `rel` tests first, then attributes, then context.
- Put a plain-English `//` comment above a group of rules. Inline comments are not valid.

## Naming

| Thing | Style | Example |
| --- | --- | --- |
| Rule IDs | verb_noun for permits, a reason for forbids | `read_docs`, `blocked` |
| Types | lowercase, singular | `doc`, `group` |
| Relations | a noun that reads after "is a", or a state | `viewer`, `blocked` |
| Attributes | lowercase noun after its owner | `principal.role` |
| Entities | type, colon, ID | `doc:plan` |

## Color

| Part | Token | Extra | Editor scope |
| --- | --- | --- | --- |
| `permit`, `forbid`, `when`, `and`, `or`, `derive`, `from`, `rel`, `in`, `notin` | `syntax-keyword` | Bold | `keyword.control.relgate` |
| `schema`, `field`, `relation` and other declarations, type names | `syntax-declaration` | Bold | `storage.type.relgate` |
| `principal`, `resource`, `context` and their attributes | `syntax-field` | | `variable.other.relgate` |
| `true`, `false`, numbers | `syntax-constant` | | `constant.language.relgate` |
| Comments | `syntax-comment` | | `comment.line.double-slash.relgate` |
| Relation names | `syntax-relation` | 2px `yellow` underline | None yet |

Attributes are the colored words and relations are the underlined words, so a mixed rule can be read without relying on hue. IDs, types and operators stay `ink`.

`permit` and `forbid` share the keyword style. A rule's effect is not the decision, so it never takes the Allow or Deny fill.
