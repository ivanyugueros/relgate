"""Generate identical graphs, compile fresh benchmark drivers and measure Linux RSS."""
import csv
import os
from pathlib import Path
import subprocess
import sys
import re

ROOT = Path(__file__).resolve().parents[2]
SRC = ROOT / "bench/shared"
OUT = ROOT / "build/shared"
MODES = ("recompile", "selective", "partitioned", "incremental")
FIELDS = ("runtime", "mode", "change", "write_ns", "visible_ns", "peak_kib")


def fixtures():
    docs = [f"doc:d{i}" for i in range(16)]
    (OUT / "docs").write_text("\n".join(docs) + "\n")
    with (OUT / "data.tuples").open("w") as data:
        print("group:staff#member member group:division", file=data)
        for doc in docs:
            for j in range(256):
                print(f"user:u{j} viewer {doc}", file=data)
            print(f"group:division parent {doc}", file=data)

    schema = """schema user doc read
relation group member user group#member
relation doc parent group
relation doc viewer user
"""
    base = """derive doc viewer member from parent
permit p read doc when rel viewer
"""
    prepared = "".join(f"prepare {doc} viewer 10000\n" for doc in docs)
    (OUT / "oracle.rg").write_text(schema + base)
    for mode in ("recompile", "selective", "incremental"):
        (OUT / (mode + ".rg")).write_text(schema + prepared + base)
    narrow = "".join(f"prepare {doc} inherited 10000\n" for doc in docs)
    (OUT / "partitioned.rg").write_text(
        schema + "computed doc inherited\n" + prepared + narrow +
        "derive doc inherited member from parent\npermit p read doc when rel viewer or rel inherited\n"
    )


def build():
    subprocess.run(["make", "build/relgate.jar"], cwd=ROOT, check=True)
    subprocess.run(["javac", "--release", "17", "-cp", ROOT / "build/relgate.jar",
                    "-d", OUT, SRC / "Shared.java"], check=True)
    subprocess.run(["go", "build", "-o", OUT / "go", SRC / "main.go"], cwd=ROOT / "go", check=True)
    target = ROOT / "rust/target"
    subprocess.run(["cargo", "build", "--release", "--locked", "--target-dir", target],
                   cwd=ROOT / "rust", check=True)
    subprocess.run(["rustc", "--edition=2021", "-O", "-L", target / "release/deps",
                    "--extern", f"relgate={target}/release/librelgate.rlib",
                    SRC / "main.rs", "-o", OUT / "rust"], check=True)


def samples():
    commands = {"Rust": ["./rust"], "Go": ["./go"],
                "JVM": ["java", "-Xmx512m", "-cp", ".:../relgate.jar", "Shared"]}
    for runtime, command in commands.items():
        for mode in MODES:
            print(runtime, mode, flush=True)
            # Read the driver's high water mark after exec. wait4 can include the
            # Python launcher, obscuring small differences between native processes.
            result = subprocess.run(command + [mode], cwd=OUT,
                                    stdout=subprocess.PIPE, text=True, timeout=120,
                                    check=True, env=dict(os.environ, GOMAXPROCS="4"))
            lines = result.stdout.splitlines()
            peak = re.search(r"^VmHWM:\s+(\d+) kB$", result.stdout, re.MULTILINE)
            if not peak or len(lines) <= 100 or not lines[100].startswith("Name:"):
                raise RuntimeError("expected 100 samples and Linux process status")
            for i, (write, visible) in enumerate(csv.reader(lines[:100])):
                yield runtime, mode, ("revoke", "restore")[i % 2], write, visible, peak[1]


def require(condition):
    if not condition:
        raise ValueError("Invalid benchmark samples")


def summarize(path):
    with path.open() as stream:
        rows = list(csv.DictReader(stream))
    print("Runtime Mode Write p50/p95/p99 (us) Revoke visibility p50/p95/p99 (us) Peak MiB")
    for runtime in ("Rust", "Go", "JVM"):
        for mode in MODES:
            group = [r for r in rows if r["runtime"] == runtime and r["mode"] == mode]
            require(len(group) == 100)
            require(len({r["peak_kib"] for r in group}) == 1 and int(group[0]["peak_kib"]) > 0)
            require(all(0 < int(r["write_ns"]) <= int(r["visible_ns"]) for r in group))
            require(all(r["change"] == ("revoke", "restore")[i % 2] for i, r in enumerate(group)))
            print(runtime, mode, end=" ")
            for name in ("write_ns", "visible_ns"):
                values = sorted(int(r[name]) for r in group
                                if name == "write_ns" or r["change"] == "revoke")
                print("/".join(f"{values[(len(values)*p - 1)//100]/1000:.1f}"
                               for p in (50, 95, 99)), end=" ")
            print(round(int(group[0]["peak_kib"])/1024, 1))
    require(len(rows) == 1200)


if __name__ == "__main__":
    if len(sys.argv) == 2:
        summarize(Path(sys.argv[1]))
    else:
        OUT.mkdir(exist_ok=True, parents=True)
        fixtures()
        build()
        rows = list(samples())
        result = OUT / "results.csv"
        with result.open("w") as stream:
            writer = csv.writer(stream, lineterminator="\n")
            writer.writerow(FIELDS)
            writer.writerows(rows)
        summarize(result)
