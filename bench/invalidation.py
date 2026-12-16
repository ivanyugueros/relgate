"""Compare two compiled checkouts using the same fixtures and churn drivers."""
from pathlib import Path
import itertools
import os
import subprocess
import sys
import tempfile

root = Path.cwd()
before = Path(sys.argv[1]).resolve()
work = root / "build/invalidation"
(work / "build").mkdir(exist_ok=True, parents=True)
policy = Path("build/scale.rg").read_text()
(work / "build/scale.rg").write_text("prepare doc:other viewer 100000\n" + policy)


def commands(base):
    build = base / "build"
    cp = os.pathsep.join(map(str, [build / "relgate.jar", build / "jackson-core-2.20.1.jar", build / "test"]))
    return {
        "Rust": [base / "bench/rust/target/release/relgate-bench"],
        "Go": [build / "bench-go"],
        "JVM": ["java", "-Xmx4g", "-cp", cp, "Churn"],
    }


print("trial,engine,scenario,version,compile_ms,peak_kib,mode,operation,count,cycles_per_s,p50_ns,p95_ns,p99_ns,max_ns", flush=True)
for trial, scenario in itertools.product(range(1, 4), ["independent", "shared"]):
    with open("build/scale.tuples") as src, (work / "build/wide.tuples").open("w") as out:
        for i, line in enumerate(src):
            if i < 10000:
                line = f"user:w{i} viewer doc:other\n"
            elif i == 10000 and scenario == "shared":
                line = "group:g49#member viewer doc:other\n"
            out.write(line)
    for engine in commands(root):
        versions = [("before", before), ("after", root)]
        for version, base in (versions if trial % 2 else reversed(versions)):
            cmd = commands(base)[engine]
            env = dict(os.environ, SHAPE="wide", RELGATE_CHURN="prepared", GOMAXPROCS="4")
            with tempfile.TemporaryFile(mode="w+") as output:
                with subprocess.Popen(cmd, cwd=work, stdout=output, env=env) as proc:
                    _, status, usage = os.wait4(proc.pid, 0)
                    proc.returncode = os.waitstatus_to_exitcode(status)
                    if proc.returncode:
                        raise RuntimeError(cmd)
                output.seek(0)
                ms = int(output.readline())
                for line in output:
                    print(f"{trial},{engine},{scenario},{version},{ms},{usage.ru_maxrss},{line.strip()}", flush=True)
