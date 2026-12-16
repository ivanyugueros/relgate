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
