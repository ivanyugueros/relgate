"""Generate decision oracles independently of the snapshot converters."""
import itertools
import json
from pathlib import Path
import subprocess
import tempfile


def convert(command, *args):
    return subprocess.check_output(["build/bin/relgate", command, *args], text=True)


def representations(source):
    snapshot = json.loads(source.read_text())
    policy = convert("to-policy", "-json", source)
    tuples = convert("to-tuples", "-json", source)
    with tempfile.TemporaryDirectory() as work:
        rules, data = Path(work, "policy"), Path(work, "tuples")
        rules.write_text(policy)
        data.write_text(tuples)
        command = "to-json-v1" if snapshot["version"] == "1" else "to-json"
        restored = json.loads(convert(command, "-policy", rules, "-tuples", data))
        if restored != snapshot:
            raise ValueError(f"{source} changed during conversion")
    yield ";".join(policy.splitlines()), ";".join(tuples.splitlines())
    yield "json:" + json.dumps(snapshot, separators=(",", ":")), ""


downgrade = subprocess.run(["build/bin/relgate", "to-json-v1", "-policy", "examples/typed.rg"],
                           capture_output=True)
if downgrade.returncode != 2 or downgrade.stdout or b"cannot represent" not in downgrade.stderr:
    raise ValueError("typed downgrade must fail without writing a snapshot")

rows = []
for name in ("docs", "typed-v2"):
    typed = name == "typed-v2"
    for policy, tuples in representations(Path(f"examples/{name}.json")):
        for user, mfa, tenant, level in itertools.product(
            ("1042", "2087", "3901"), ("true", "false"), ("x", "y"), (4, 5) if typed else (4,)
        ):
            attrs = f"principal.tenant=x resource.tenant={tenant} context.mfa={mfa}"
            if typed:
                attrs += f" context.level={level}"
            error = "tenant mismatch" if typed and tenant != "x" else ""
            member = user in ("1042", "2087")
            granted = (member and mfa == "true") or (typed and level >= 5)
            permit = "read_docs" if granted and tenant == "x" else ""
            forbid = "blocked" if user == "2087" and not error else ""
            result = "allow" if permit and not forbid else "deny"
            rows.append("|".join((policy, tuples, f"user:{user} read doc:plan",
                                  attrs, result, permit, forbid, error)))
Path("build/formats.txt").write_text("\n".join(rows) + "\n")
print(f"{len(rows)} v1/v2 JSON and text checks per runtime")
