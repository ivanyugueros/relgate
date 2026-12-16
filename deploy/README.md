# Delivery from main

Every push to `main` runs verification. On success a separate job publishes the tested Linux amd64 service image to `ghcr.io/ivanyugueros/relgate:sha-<full-commit>` and pulls it back by digest. The current head also updates `ghcr.io/ivanyugueros/relgate:main`. Use the digest in the job summary to pin deployments. Pull requests, manual verification and version tags cannot publish this image. Version tags still prepare draft SDK releases.

Authenticate Docker to ghcr.io with read access to the private package before pulling. If verification or publication fails, inspect the failed job and rerun the workflow after fixing the cause. A revert merged into main publishes a fresh image.

## Connect Kubernetes later

The rollout job stays off until explicitly enabled. Set up a dedicated namespace reachable by GitHub Actions. Review the [service prerequisites](../service/README.md), network policies and transport security first. The default chart uses Recreate and may cause downtime.

1. Provision the `relgate-policy` ConfigMap with `policy.rg` and `tuples.txt`, the `relgate-token` Secret with key `token`, and the `relgate-ghcr` registry pull Secret with read-only package access in that namespace.
2. Configure the GitHub `production` environment for main only. Set `RELGATE_NAMESPACE` as a variable and `RELGATE_KUBECONFIG` as a secret containing raw kubeconfig YAML with an explicit context and namespace-scoped permissions. Use a dedicated deploy identity.
3. Provision a Secret named `relgate-revision` with field `key`. Set the production variable `RELGATE_EXPECTED_REVISION` from an independently approved snapshot and configure trusted clients to [pin that revision](../service/README.md#pin-decisions-to-an-approved-snapshot). Verify every serving binary supports pinning before relying on it. Run the isolated drill below first.
4. Set repository variable `RELGATE_K8S_ENABLED` to `true`. The next verified main push deploys the published digest via Helm, waits up to five minutes for readiness and fails if the snapshot does not match. Production upgrades disable automatic rollback because restoring old data can reinstate revoked access. Drain affected traffic before upgrades and keep it blocked on failure. Recover using a compatible image and the current approved data, key and revision. Disable the variable to pause future rollouts. Check the release with `helm status relgate -n "$RELGATE_NAMESPACE"`.

## Isolated cluster drill

The manual drill below starts in observation mode. Repeat the revocation step with `--set-string expectedRevision="$APPROVED_REVISION"` and the matching header on all probes. Verify that stale replicas reject checks with the new ID and that an old ConfigMap cannot become ready with the new pin.

Keep automatic deployment disabled until the following checks pass. From the repository root, run `python3 deploy/check_chart.py` with Helm and PyYAML installed and `(cd service && go test -race -run TestReplicaRevocation .)`. These offline checks validate manifests and exercise independent HTTPS servers. They cannot establish cluster isolation, availability or rollout timing.

1. **Isolate the rehearsal.** Use a disposable namespace in a nonproduction cluster, synthetic data and a dedicated deploy identity. Confirm it cannot access other namespaces or modify cluster roles. Limit who can create or relabel pods, change policies or read Secrets in this namespace. Require a NetworkPolicy-capable CNI and strict mutual TLS for both application ports through a mesh or authenticated proxies. Configure the mesh for kubelet readiness probes. Verify that plaintext, untrusted identities and pods outside the same-namespace client selector cannot reach decision endpoints. The chart alone supplies no encryption.
2. **Prepare immutable inputs.** Create a ConfigMap named `policy-v1` with `policy.rg` and `tuples.txt` covering one grant to revoke and one unaffected grant. Use synthetic data only in ConfigMaps. Create separately versioned Secrets `token-v1` (field `token`) and `revision-v1` (field `key`) as described in [snapshot comparison](../service/README.md#compare-loaded-snapshots). Supply the private registry pull Secret. Keep secret values out of Helm arguments, shell history, reports and logs.
3. **Deploy and verify.** Confirm the context and set `DRILL_NAMESPACE` and `IMAGE` to the isolated namespace and the full registry reference with the verified SHA-256 digest from the publication job. Keep traffic limited to test probes. Use the same values for each upgrade, changing only the fields under test.

   ```sh
   helm upgrade --install relgate-drill deploy/chart \
     --namespace "${DRILL_NAMESPACE:?}" --set replicas=3,requireDigest=true \
     --set-string image="${IMAGE:?}" --set-string imagePullSecret=relgate-ghcr \
     --set-string tokenSecret=token-v1,revisionKeySecret=revision-v1,policyConfigMap=policy-v1 \
     --wait --timeout 5m
   kubectl -n "$DRILL_NAMESPACE" rollout status deployment/relgate-drill --timeout=5m
   kubectl -n "$DRILL_NAMESPACE" get pods -l app=relgate-drill -o wide
   ```

4. **Establish a baseline.** Verify image IDs against the published platform manifest and inspect Service EndpointSlices. From an authorized probe, target each replica through the authenticated mesh. Check readiness (204), the expected revision, both grants and an unrelated denial. Test single and batch decisions on HTTP and gRPC. Avoid inferring convergence from load-balanced samples. Record a timestamped probe stream through the Service to measure downtime from the last successful request before replacement to the first successful one after it.
5. **Exercise failure and rollback before revocation.** Try an immutable ConfigMap with malformed policy. Expect startup failure, no ready replacement and no successful checks. Use Helm 3 `--atomic` or Helm 4 `--rollback-on-failure` for this upgrade. Confirm timeout, rollback in Helm history, recovery of all baseline probes and the measured outage with Recreate. Abort if any application grants access on an error.
6. **Revoke and detect partial rollout.** Drain affected callers and in-flight work first. Retain one isolated control replica in a separate release on v1 outside the serving selector. Upgrade the drill release to `policy-v2` with the grant removed. Confirm the control stays ready while showing the old revision and grant. Confirm every serving replica reports the approved v2 revision, denies the revoked request and permits the control grant. Quarantine stale replicas, stop traffic on any discrepancy and replace them with the approved snapshot. After a revocation, even an automatic rollback can restore access. If the binary must be reverted, deploy the previous compatible digest with the **current** approved data and credentials. Keep traffic blocked until all checks pass.
7. **Rotate and record.** Upgrade to a new independently generated `token-v2` Secret and update the test clients during a maintenance window. There is one accepted token at a time. Verify old-token rejection and new-token success on both transports for every replica, with unchanged snapshot IDs. Remove the control release and retire old credentials. Record the digest, release revisions, expected and observed IDs, per-replica probe results, outage, time to confirmed revocation, rollback outcome and cleanup in a restricted report. Delete disposable resources. Before enabling automatic deployments, ensure the job preserves the approved `policyConfigMap`, `tokenSecret`, `revisionKeySecret`, `clientLabel` and `replicas` values on every upgrade.
