# Contributing

Every language change must preserve [RBAC, ABAC and ReBAC](SPEC.md#required-authorization-models), individually and in combination. Describe the effect on each model in the PR. Add shared allow and deny cases for changes, including explicit blocks and revocation where relevant. Run `make models` to validate text and JSON v2 with and without prepared indexes. CI includes this suite in `make test`.

Start with the [language spec](SPEC.md). For semantic changes add shared examples to tests/cases.txt, implement the same behavior in Rust, Go and Java, and update the Kotlin example if the API changes. Cover allow, denial, malformed input, missing data and interactions with forbid rules. Keep unsupported imports explicit.

Run `make test properties migration-replay service playground`, `node playground/smoke.cjs`, and `go test -race ./...` inside go/ and service/. Set RELGATE_SEED to vary the generated graph cases. Each generated graph is evaluated in two orders under three configurations (ordinary traversal, low budget fallback and full preparation) with shuffled edges, duplicate tuples and reversed policy order. The expected answers come from repeated set expansion independent of the evaluators. Run `make migration` when changing the importers to verify recorded decisions against Cedar and OpenFGA. See [benchmarks](bench/README.md) for performance changes.

Format Rust with cargo fmt and Go with gofmt. Explain compatibility, resource consumption and migration effects in a change proposal. Never commit tokens, customer policies or production relationship data.

## GitHub Flow

Start each change from updated `main` on a short-lived branch with a descriptive name. Open a pull request directly into `main`. Wait for the `verify` job, review the diff, merge and remove the branch. Keep `main` deployable. Revert through another pull request if a regression escapes verification. [Delivery and rollout](deploy/README.md) run from the merged commit.

### Required reviews

Obtain one independent approving review from a maintainer with write access on the latest changes. Resolve review threads and pass the GitHub Actions `verify` check on an up-to-date branch. Authors cannot approve their own PRs.

An administrator can activate the [main ruleset](.github/main-ruleset.json) once with the following commands. The file alone does not enforce protection. Check the effective rules first to avoid creating a duplicate. There are no bypass actors. An owner who authors changes will need another maintainer to review them.

```sh
gh api repos/ivanyugueros/relgate/rules/branches/main
gh api --method POST repos/ivanyugueros/relgate/rulesets --input .github/main-ruleset.json
gh api repos/ivanyugueros/relgate/rules/branches/main
```
