# Voice

Relgate sounds like a good maintainer: direct, exact and open about limits.

## Principles

- **Lead with the question or the result.** "Who can read the plan?" opens better than "Overview".
- **Use synthetic account IDs.** Use `user:1042` and `user:2087` with the Staff group, Work folder and Plan document.
- **Say what to do.** "Enforce the final allowed flag."
- **State limits plainly.** "Parentheses are unsupported."
- **Use sentence case.** No exclamation marks, no emoji.

## Words

| Use | For |
| --- | --- |
| principal, action, resource | The three parts of a request |
| relationship, relation | The connection; its name in a policy |
| attribute, context | Facts about the principal or resource; facts about the request |
| tuple | One stored relationship |
| rule, permit, forbid | One line of policy and its effect |
| matched | What a rule does. A matched permit is not an Allow |
| Allow, Deny | The final decision only |
| snapshot | A compiled policy with its tuples |

## Examples

- **Headline:** One authorization policy for Rust, Go, Java and Kotlin.
- **Lead:** Combine relationships, resource attributes and request context in a local access check.
- **Button:** Run check
- **Error:** Use one unique key=value per line.
- **Empty result:** No matching scope.
- **Warning:** A matching forbid overrides every permit.

## Claims

Give a figure only with its workload and how it was measured. Name the cost beside the gain, as the preparation benchmarks do. Describe Relgate in its own terms rather than by comparison with other products.
