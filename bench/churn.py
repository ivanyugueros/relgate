"""Measure build costs, revocations and reads in fresh Linux processes."""
from pathlib import Path
import os
import subprocess
import sys
import tempfile

# Both graphs have one million edges. The wide one replaces 10,000
# unrelated tuples with direct subjects before the nested group.
with open("build/scale.tuples") as src, open("build/wide.tuples","w") as out:
    for i, line in enumerate(src):
        out.write(f"user:w{i} viewer doc:plan\n" if i < 10000 else line)

commands = {
    "Rust": ["bench/rust/target/release/relgate-bench"],
    "Go": ["build/bench-go"],
    "JVM": ["java","-Xmx4g","-cp",sys.argv[1],"Churn"],
}
with Path("build/churn.csv").open("w") as csv:
    def emit(line):
        print(line,flush=True)
        print(line,file=csv,flush=True)
    emit("engine,shape,compile_ms,peak_kib,mode,operation,count,cycles_per_s,p50_ns,p95_ns,p99_ns,max_ns")
    for shape in ["deep","wide"]:
        for engine, cmd in commands.items():
            for mode in ["walk","prepared"]:
                env = dict(os.environ,SHAPE=shape,RELGATE_CHURN=mode,GOMAXPROCS="4")
                with tempfile.TemporaryFile(mode="w+") as output:
                    with subprocess.Popen(cmd,stdout=output,env=env) as proc:
                        _,status,usage = os.wait4(proc.pid,0)
                        proc.returncode = os.waitstatus_to_exitcode(status)
                        if proc.returncode:
                            raise RuntimeError(cmd)
                    output.seek(0)
                    ms = int(output.readline())
                    for line in output:
                        emit(f"{engine},{shape},{ms},{usage.ru_maxrss},{line.strip()}")
