Explains a decision rule by rule, in source order, from the engine's explain result.

Provide `request`, `decision`, `error` when there is one, and `rules` (`id`, `effect`, `matched`, `conditions` with `test` and `pass`). The engine returns only whether each condition passed; take the `test` text from the policy.

The example shows why the final decision matters: a permit matched, and the request is still denied. Traces can reveal sensitive policy details, so show them only to people who may see the policy.
