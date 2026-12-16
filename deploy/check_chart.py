"""Offline regression checks. Requires Helm and PyYAML."""

from pathlib import Path
import subprocess

import yaml


CHART = str(Path(__file__).resolve().parent / "chart")
IMAGE = "ghcr.io/ivanyugueros/relgate@sha256:" + "a" * 64


def render(*args, reject=None):
    result = subprocess.run(
        ["helm", "template", "relgate", CHART, "--namespace", "isolated", *args],
        capture_output=True, text=True,
    )
    if reject:
        assert result.returncode and reject in result.stderr, result
        return
    if result.returncode:
        raise RuntimeError(result.stderr)
    docs = list(yaml.safe_load_all(result.stdout))
    resources = {doc["kind"]: doc["spec"] for doc in docs}
    assert len(docs) == 3 and set(resources) == {"Deployment", "Service", "NetworkPolicy"}
    return resources


def check(resources, custom):
    deployment = resources["Deployment"]
    pod = deployment["template"]["spec"]
    container, = pod["containers"]
    assert deployment["strategy"]["type"] == "Recreate"
    assert deployment["replicas"] == (3 if custom else 1)
    assert container["image"] == (IMAGE if custom else "relgate:0.2.0")
    assert pod.get("imagePullSecrets", []) == ([{"name": "registry"}] if custom else [])
    assert container["readinessProbe"]["httpGet"] == {"port": "http", "path": "/ready"}
    assert pod["volumes"][0]["configMap"]["name"] == ("policy-v2" if custom else "relgate-policy")
    assert container["volumeMounts"] == [{"name": "config", "mountPath": "/config", "readOnly": True}]
    env = {e["name"]: e for e in container["env"]}
    assert env["RELGATE_TOKEN"]["valueFrom"]["secretKeyRef"] == {
        "name": "token-v2" if custom else "relgate-token", "key": "token"
    }
    if custom:
        assert env["RELGATE_EXPECTED_REVISION"]["value"] == "b" * 64
        assert env["RELGATE_REVISION_KEY"]["valueFrom"]["secretKeyRef"] == {
            "name": "revision-v1", "key": "key"
        }
    else:
        assert "RELGATE_EXPECTED_REVISION" not in env
        assert "RELGATE_REVISION_KEY" not in env
    assert pod["automountServiceAccountToken"] is False
    assert pod["securityContext"]["runAsNonRoot"] is True
    assert pod["securityContext"]["seccompProfile"]["type"] == "RuntimeDefault"
    security = container["securityContext"]
    assert security["readOnlyRootFilesystem"] is True
    assert security["allowPrivilegeEscalation"] is False
    assert security["capabilities"]["drop"] == ["ALL"]
    service = resources["Service"]
    policy = resources["NetworkPolicy"]
    labels = deployment["template"]["metadata"]["labels"]
    assert service["type"] == "ClusterIP"
    assert service["selector"] == deployment["selector"]["matchLabels"] == labels
    assert labels == policy["podSelector"]["matchLabels"] == {"app": "relgate"}
    assert policy["policyTypes"] == ["Ingress"]
    client = "probe" if custom else "relgate-client"
    assert policy["ingress"] == [{"from": [{"podSelector": {"matchLabels": {"app": client}}}]}]


if __name__ == "__main__":
    if not __debug__:
        raise RuntimeError("Run with Python assertions enabled")
    subprocess.run(["helm", "lint", "--strict", CHART], check=True)
    check(render(), False)
    check(render("--set-string", "expectedRevision=" + "b" * 64, "--set", "requireDigest=true,replicas=3",
                 "--set-string", f"image={IMAGE},imagePullSecret=registry,clientLabel=probe",
                 "--set-string", "revisionKeySecret=revision-v1,policyConfigMap=policy-v2,tokenSecret=token-v2"), True)
    for invalid in ("relgate:main", IMAGE[:-1], IMAGE + "0", IMAGE.replace("sha256", "sha1")):
        render("--set", "requireDigest=true", "--set-string", f"image={invalid}", reject="requireDigest needs an image")
    for settings in ("expectedRevision=" + "b" * 64, "expectedRevision=bad,revisionKeySecret=k"):
        render("--set-string", settings, reject="expectedRevision needs")
    print("Default, pinned, and rejected Helm renders passed")
