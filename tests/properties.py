"""Compare native decisions with a fixed-point oracle on random cyclic graphs."""
import os
from pathlib import Path
import random

rng = random.Random(int(os.environ.get("RELGATE_SEED", "7257")))
rules = ["permit p read doc when rel viewer", "forbid f * * when rel blocked"]
with Path("build/generated.txt").open("w") as out:
    for _ in range(100):
        n = rng.randrange(2, 13)
        edges = [(rng.randrange(n), rng.randrange(n)) for _ in range(rng.randrange(n*3))]
        members = {rng.randrange(n)}
        tuples = [f"user:a member group:{i}" for i in members]
        tuples.extend(f"group:{i}#member member group:{j}" for i, j in edges)
        before = None
        while before != members:
            before = members.copy()
            members.update(j for i, j in edges if i in before)
        viewer, blocked = rng.randrange(n), rng.randrange(n)
        tuples.append(f"group:{viewer}#member viewer doc:d")
        tuples.append(f"group:{blocked}#member blocked doc:d")
        permit = "p" if viewer in members else ""
        forbid = "f" if blocked in members else ""
        decision = "allow" if permit and not forbid else "deny"
        for order in [rules, rules[::-1]]:
            rng.shuffle(tuples)
            for cap in (None, 1, 1000):
                plans = [] if cap is None else [f"prepare doc:d {r} {cap}" for r in ("viewer", "blocked")]
                print(";".join(plans + order), ";".join(tuples + tuples[:1]), "user:a read doc:d",
                      "", decision, permit, forbid, "", sep="|", file=out)
