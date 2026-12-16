"""Replay upstream decisions and compare native rule diagnostics with the CLI."""
import json
from pathlib import Path
import subprocess

cli = "build/bin/relgate"
fixtures = Path("examples/migration")


def translate(*args):
    return subprocess.check_output([cli, *args], text=True).strip()


cases = []
for name, count in [("cedar", 27), ("scoped", 32), ("openfga", 60), ("conditional", 18)]:
    if name == "cedar":
        policy = translate("import-cedar", fixtures / "docs.cedar")
        tuples = ""
    elif name == "conditional":
        policy = (fixtures / "conditional.rg").read_text().strip()
        tuples = ""
    elif name == "scoped":
        policy = translate("import-cedar", fixtures / "scoped.cedar", "-schema", fixtures / "scoped.schema",
                           "-parents", fixtures / "parents.tuples", "-principal", "User:2087", "-resource", "Doc:one")
        tuples = ""
    else:
        policy = translate("import-model", fixtures / "docs.fga", "user", "doc")
        tuples = translate("import-openfga", fixtures / "grants.json")
    rules = Path(f"build/{name}.rg")
    grants = Path(f"build/{name}.tuples")
    rules.write_text(policy)
    grants.write_text(tuples)
    lines = Path(f"tests/{name}.expected").read_text().splitlines()
    assert len(lines) == len({line.split("|")[0] for line in lines}) == count
    assert {line.split("|")[1] for line in lines} == {"allow", "deny"}
    for line in lines:
        request, expected = line.split("|")
        check = subprocess.run(
            [cli, "check", "-policy", rules, "-tuples", grants, *request.split()],
            text=True, stdout=subprocess.PIPE,
        )
        decision = json.loads(check.stdout)
        assert not decision["Error"] and decision["Allowed"] == (expected == "allow"), (line, decision)
        cases.append("|".join([
            policy.replace("\n", ";"), tuples.replace("\n", ";"), " ".join(request.split()[:3]), " ".join(request.split()[3:]), expected,
            ",".join(decision["Permits"] or []), ",".join(decision["Forbids"] or []), "",
        ]))
Path("build/migration.txt").write_text("\n".join(cases) + "\n")
