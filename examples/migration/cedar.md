# Migrating Cedar exceptions

Use the typed importer when the source includes comparisons. In [scoped.cedar](scoped.cedar), the export permit has two exceptions.

```cedar
permit(principal is User, action == Action::"export", resource is Doc)
unless { context.mfa == false || context.level < 2 };
```

The permit matches only when both exceptions are false. Relgate inverts the comparisons and joins them with `and`.

```text
permit cedar_4 export Doc when context.mfa != false and context.level >= 2
```

The same translation applies to a forbid. For `User:2087`, the last forbid in the fixture overrides the permit at level 2 with MFA enabled. At level 5 with MFA enabled the forbid no longer matches.

## Check the migration

Run these commands from the repository root.

```sh
make cli
build/bin/relgate import-cedar examples/migration/scoped.cedar \
  -schema examples/migration/scoped.schema \
  -parents examples/migration/parents.tuples \
  -principal User:2087 -resource Doc:one >build/scoped.rg
build/bin/relgate compare -policy build/scoped.rg tests/scoped.expected
```

The [72 expected decisions](../../tests/scoped.expected) cover two principals, three actions, two documents, both MFA values and levels 1, 2 and 5. Run `make migration` to regenerate decisions with the pinned Cedar engine, compare them to the checked-in results and replay them across the native implementations.

## Limits

- Supply complete, correctly typed attributes for each request. Relgate rejects missing required attributes even if Cedar could skip the comparison through short-circuit evaluation.
- One `unless` clause accepts a single comparison, a flat chain of `||` or a flat chain of `&&`. For `&&`, the importer joins inverted comparisons with `or` and repeats the scope constraints in each branch.
- Mixing `&&` and `||` within `unless`, grouping comparisons with parentheses, using unknown fields or comparing incompatible types rejects the entire import. Check the command's exit status before installing a policy.
- Bind template slots and supply the trusted hierarchy at import time. Reimport after a hierarchy or binding change.
