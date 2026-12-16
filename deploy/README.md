# Delivery from main

Every push to `main` runs verification. On success a separate job publishes the tested Linux amd64 service image to `ghcr.io/ivanyugueros/relgate:sha-<full-commit>` and pulls it back by digest. The current head also updates `ghcr.io/ivanyugueros/relgate:main`. Use the digest in the job summary to pin deployments. Pull requests, manual verification and version tags cannot publish this image. Version tags still prepare draft SDK releases.

Authenticate Docker to ghcr.io with read access to the private package before pulling. If verification or publication fails, inspect the failed job and rerun the workflow after fixing the cause. A revert merged into main publishes a fresh image.

## Connect Kubernetes later

The rollout job stays off until explicitly enabled. Set up a dedicated namespace reachable by GitHub Actions. Review the [service prerequisites](../service/README.md), network policies and transport security first. The default chart uses Recreate and may cause downtime.

1. Provision the `relgate-policy` ConfigMap with `policy.rg` and `tuples.txt`, the `relgate-token` Secret with key `token`, and the `relgate-ghcr` registry pull Secret with read-only package access in that namespace.
2. Configure the GitHub `production` environment for main only. Set `RELGATE_NAMESPACE` as a variable and `RELGATE_KUBECONFIG` as a secret containing raw kubeconfig YAML with an explicit context and namespace-scoped permissions. Use a dedicated deploy identity.
3. Set repository variable `RELGATE_K8S_ENABLED` to `true`. The next verified main push deploys the published digest via Helm, waits up to five minutes for readiness and requests rollback on failure. Disable the variable to pause future rollouts. Check the release with `helm status relgate -n "$RELGATE_NAMESPACE"`.
