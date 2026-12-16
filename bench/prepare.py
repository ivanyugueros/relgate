"""Generate matching text policies for the prepared lookup benchmark."""
import json
from pathlib import Path

for scenario in ("direct", "group", "deep"):
    doc = json.loads(Path(f"bench/{scenario}.json").read_text())
    assert doc["rules"] == [dict(id="read_docs", effect="permit", action="read",
                                 resource="doc", when=[dict(relation="viewer")])]
    assert not doc["derivations"]
    Path(f"build/{scenario}.tuples").write_text("".join(
        "{user} {relation} {object}\n".format(**t) for t in doc["tuples"]
    ))
Path("build/prepared.rg").write_text(
    "prepare doc:plan viewer 100000\npermit read_docs read doc when rel viewer\n"
)
