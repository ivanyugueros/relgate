"""Generate fixtures and collect peak RSS for each Linux benchmark process."""
import os
import subprocess
import sys
import tempfile

with open("build/scale.rg","w") as out:
    for i in range(99999):
        print(f"permit r{i} action{i} doc when rel viewer", file=out)
    print("permit view read doc when rel viewer",file=out)
with open("build/scale.tuples","w") as out:
    for i in range(999949):
        print(f"user:u{i} viewer doc:d{i//10}",file=out)
    print("user:alice member group:g0",file=out)
    for i in range(49):
        print(f"group:g{i}#member member group:g{i+1}",file=out)
    print("group:g49#member viewer doc:plan",file=out)

if "--fixtures-only" in sys.argv:
    sys.exit(0)

commands = [["bench/rust/target/release/relgate-bench"], ["build/bench-go"],
            ["java","-Xmx4g","-cp",sys.argv[1],"Scale"]]
with open("build/scale.csv","w") as csv:
    def emit(line):
        print(line,flush=True)
        print(line,file=csv,flush=True)
    emit("engine,callers,compile_ms,checks_per_s,p50_ns,p95_ns,p99_ns,p999_ns,max_ns,peak_kib")
    for cmd in commands:
        with tempfile.TemporaryFile(mode="w+") as output:
            with subprocess.Popen(cmd,stdout=output,env=dict(os.environ,RELGATE_SCALE="1",GOMAXPROCS="4")) as process:
                _, status, usage = os.wait4(process.pid,0)
                process.returncode = os.waitstatus_to_exitcode(status)
                if process.returncode:
                    raise RuntimeError(cmd)
            output.seek(0)
            for row in output:
                emit(f"{row.strip()},{usage.ru_maxrss}")
