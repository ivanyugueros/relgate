"""Expand hand-written authorization decisions for both native input formats."""
import json
from pathlib import Path
import subprocess

policy = Path("examples/models.rg").read_text()
tuples = Path("examples/models.tuples").read_text()
cases = [line for line in Path("tests/models.txt").read_text().splitlines()
         if line and not line.startswith("//")]
prepared = "".join(f"prepare doc:plan {rel} 1000\n"
                   for rel in ("approver", "publisher", "viewer", "blocked"))
# Keep each required capability covered even if the fixture is edited.
for action in ("approve", "export", "read", "publish"):
    outcomes = [case.split("|")[2:5] for case in cases if case.split()[1] == action]
    assert any(result == "allow" for result, _, _ in outcomes), action
    assert any(result == "deny" and not permit and not block
               for result, permit, block in outcomes), action
    assert any(result == "deny" and permit and block
               for result, permit, block in outcomes), action
rows = []


def emit(source, grants, checks):
    Path("build/models.rg").write_text(source)
    Path("build/models.tuples").write_text(grants)
    raw = subprocess.check_output([
        "build/bin/relgate", "to-json", "-policy", "build/models.rg",
        "-tuples", "build/models.tuples",
    ])
    snapshot = json.dumps(json.loads(raw), separators=(",", ":"))
    for check in checks:
        assert len(check.split("|")) == 6
        rows.append("|".join((source.strip().replace("\n", ";"),
                              grants.strip().replace("\n", ";"), check)))
        rows.append(f"json:{snapshot}||{check}")


for prefix in ("", prepared):
    emit(prefix + policy, tuples, cases)
    # Removing a senior role must remove inherited approval without dropping
    # a separate writer assignment. Compare snapshots with the same requests.
    grant = "user:1042 member role:lead\n"
    assert tuples.count(grant) == 1
    emit(prefix + policy, tuples.replace(grant, ""), [
        "user:1042 approve doc:plan||deny|||",
        "user:1042 publish doc:plan|context.mfa=true|allow|publish_combined||",
    ])

    # Independent tenant snapshots deliberately reuse local role and object IDs.
    # Only the first tenant grants membership through the nested staff group.
    scoped = prefix + policy.replace("\n", "\ntenant tenant\n", 1)
    for tenant, expected in (("north", "allow|publish_combined||"), ("south", "deny|||")):
        data = tuples if tenant == "north" else tuples.replace("user:1042 member group:staff\n", "")
        request = f"user:1042 publish doc:plan|context.mfa=true principal.tenant={tenant}"
        emit(scoped, data, [
            f"{request} resource.tenant={tenant}|{expected}",
            f"{request} resource.tenant=other|deny|||tenant mismatch",
            f"{request}|deny|||tenant mismatch",
        ])

Path("build/models.txt").write_text("\n".join(rows) + "\n")
print(f"{len(rows)} authorization model cases per engine")
