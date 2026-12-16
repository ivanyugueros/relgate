# Security

Relgate is under development. The initial conformance, race and dependency checks do not constitute an independent audit. Do not depend on it as the sole control for sensitive data before reviewing the language, threat model, deployment and migration against your requirements.

Report suspected issues privately to the repository owner via GitHub private vulnerability reporting if enabled or a private channel agreed with the owner. Include a small synthetic example, affected version, expected decision and actual decision. Keep live identifiers, credentials, tenant data and sensitive reproduction details out of public issues.

## Trust boundaries

- Treat policy, tuple and schema publication as privileged writes. A direct tuple can grant a derived relation. Reject invalid snapshots and avoid serving stale grants after revocations.
- Use typed policies. In legacy policies an unknown relation never matches. A misspelled forbid relation can leave access open.
- Authenticate the principal separately. Derive action, tenant, time and other trusted attributes on the server. Partition tuples by tenant, including every group and parent. A tenant guard checks the request endpoints only.
- Enforce only an explicit allow with no errors. Treat exceptions, malformed responses, timeouts, missing dependencies and evaluation errors as denial. Redact traces and matching rule IDs in external responses.
- Configure an evaluation limit and independent size, timeout and rate limits. The evaluation budget does not cover parsing, sorting, input validation or the byte length of individual strings.
- The service is a private backend. Enforce TLS outside the process when traffic leaves loopback, restrict network access, rotate the token and restrict reader credentials. See [service configuration](service/README.md).

## Review scope for 1.0

An independent assessment is pending. The following responsibilities apply to a deployment using a trusted backend and separate snapshots per tenant.

| Actor | Required authority | Boundary to enforce |
| --- | --- | --- |
| Identity service and application | Authenticate the caller and resolve the target object | Derive both tenants, role assignments, MFA and clearance from authoritative state. Select the snapshot by authenticated tenant before evaluation. |
| Policy publisher | Review and replace rules, schema and limits | Require review for new permits, removal of forbids and expanded relation subject types. Validate all supported formats before activation. |
| Relationship writer | Mutate approved edges in one tenant | Validate both endpoints, every userset, inherited role and parent link against tenant ownership. Treat membership changes as grants or revocations across every reachable object. |
| Decision service | Read approved policy and data, accept checks from trusted applications | Use a read-only database account or read-only mounts. A bearer token holder can impersonate any principal in a check. Restrict token distribution and transport. |
| Rollout operator | Install immutable inputs, signal reload, drain replicas and rotate secrets | Keep deployment credentials separate from application tokens and revision keys. Record the approved image digest and snapshot revision independently. |

A tenant equality guard cannot prove ownership of intermediate graph nodes. Never combine tenant-local identifiers into one shared graph. The [model suite](tests/models.py) exercises independent snapshots with identical local identifiers, different membership, missing tenant data and endpoint mismatches. The application remains responsible for choosing the correct graph.

### Revocation and availability

- Compiled policies may be shared for identical text. Bind each tenant's complete tuples separately. Fixed-snapshot imports can encode grants in policy text and require replacement on revocation.
- A successful publication changes the snapshot used by subsequent reads on that instance. Already pinned requests and batches can finish under the old rules. Reload failure makes the service unavailable for new checks. A replica that missed the update can still be ready and serve stale grants.
- For immediate revocation, suspend affected traffic and drain in-flight work before changing data. Verify each replica against the approved revision and a denied probe before restoring traffic. Revision equality alone proves neither freshness nor policy correctness. Follow the [rollout drill](deploy/README.md#isolated-cluster-drill).
- The service accepts at most 64 KiB per check or batch message and 256 requests per batch. Place independent caps on snapshot bytes, tuple counts, preparation declarations, string lengths, concurrency and reload frequency. The [evaluation budget](SPEC.md) applies per decision. Parsing, preparation and binding need their own resource limits.

### Evidence for reviewers

Review original input through publication and enforcement. Run `make test properties migration service`, the Go race suites and [chart checks](deploy/check_chart.py). Inspect [invalid snapshots](tests/invalid-json.txt), [format conversions](tests/formats.py), [graph mutations](tests/updates.txt) and [replica tests](service/revision_test.go). Check denial on errors, matching rule IDs, role inheritance, explicit forbids, cache isolation and partial rollout. Use synthetic data. Report the exact commit, covered configurations, exclusions, unresolved risks and retest outcomes. Publish a redacted summary only after confidential findings have been addressed.
