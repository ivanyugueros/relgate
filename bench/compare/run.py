"""Run all engines against a deterministic direct-grants workload."""
import csv
import os
from pathlib import Path
import random
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
DOCS = 1024
ENGINES = ["Relgate Rust", "Cedar", "Relgate Go", "OpenFGA memory", "OpenFGA SQLite"]


def fixture(work):
    grants, policies, requests = [], [], []
    for doc in range(DOCS):
        viewers = []
        for i in range(4):
            uid = 4 * doc + i
            decision = "allow" if i < 2 else "deny"
            requests.append(f"user:{uid}\tdoc:{doc}\t{decision}\n")
            if i < 3:
                grants.append(f"user:{uid} viewer doc:{doc}\n")
                viewers.append(f'principal == User::"{uid}"')
            if i == 2:
                grants.append(f"user:{uid} blocked doc:{doc}\n")
                blocked = uid
        scope = f'action == Action::"read", resource == Doc::"{doc}"'
        policies.append(f'permit(principal, {scope}) when {{ {" || ".join(viewers)} }};\n')
        policies.append(f'forbid(principal == User::"{blocked}", {scope});\n')
    random.Random(42).shuffle(requests)
    (work / "policy.rg").write_text(
        "permit read_docs read doc when rel viewer\nforbid blocked read doc when rel blocked\n"
    )
    (work / "policy.cedar").write_text("".join(policies))
    (work / "grants.tuples").write_text("".join(grants))
    (work / "requests.tsv").write_text("".join(requests))


def main():
    rows = []
    with tempfile.TemporaryDirectory(dir=ROOT / "build") as directory:
        work = Path(directory)
        fixture(work)
        for binary in ["build/scalecompare-go", "bench/rust/target/release/scalecompare"]:
            output = subprocess.check_output(
                [ROOT / binary], cwd=work, text=True, env=dict(os.environ, GOMAXPROCS="4")
            )
            rows.extend(csv.reader(output.splitlines()))
    expected = {(engine, trial) for engine in ENGINES for trial in range(1, 6)}
    for engine, trial, count, p50, p95, p99 in rows:
        expected.remove((engine, int(trial)))
        if int(count) != DOCS * 4 or not 0 < int(p50) <= int(p95) <= int(p99):
            raise ValueError(f"Invalid trial for {engine}")
    if expected:
        raise ValueError(f"Missing trials {expected}")
    with (ROOT / "build/compare.csv").open("w") as out:
        writer = csv.writer(out, lineterminator="\n")
        writer.writerow(["engine", "trial", "count", "p50_ns", "p95_ns", "p99_ns"])
        writer.writerows(rows)


if __name__ == "__main__":
    main()
