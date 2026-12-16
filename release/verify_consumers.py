"""Exercise local release candidates as fresh consumers, without registry access."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import tomllib
import xml.etree.ElementTree as ET
from zipfile import ZipFile

ROOT = Path(__file__).resolve().parents[1]
EXAMPLES = ROOT / "release/consumers"
MODULE = "github.com/ivanyugueros/relgate/go"


def run(directory, *args, **env):
    subprocess.run(args, cwd=directory, env={**os.environ, **env}, check=True)


def rust(directory, version):
    package = ROOT / "rust/target/package" / f"relgate-{version}.crate"
    with tarfile.open(package) as archive:
        archive.extractall(directory, filter="data")
    (directory / "src").mkdir()
    shutil.copyfile(EXAMPLES / "main.rs", directory / "src/main.rs")
    (directory / "Cargo.toml").write_text(f"""[package]
name = "relgate-consumer"
version = "0.0.0"
edition = "2021"

[dependencies]
relgate = {{ path = "relgate-{version}", version = "={version}" }}
""")
    # Start with the packaged dependency versions. Cargo adds the consumer locally.
    shutil.copyfile(directory / f"relgate-{version}/Cargo.lock", directory / "Cargo.lock")
    run(directory, "cargo", "run", "--offline", "--quiet", CARGO_TARGET_DIR=str(directory / "target"))


def golang(directory, version):
    source = ROOT / "go"
    mod = (source / "go.mod").read_text()
    if mod.splitlines()[0] != f"module {MODULE}":
        raise ValueError(f"Expected module {MODULE}")
    tag = "v" + version
    proxy = directory / "proxy"
    dest = proxy / MODULE / "@v"
    dest.mkdir(parents=True)
    (dest / f"{tag}.info").write_text(json.dumps({"Version": tag, "Time": "2000-01-01T00:00:00Z"}))
    (dest / f"{tag}.mod").write_text(mod)
    (dest / "list").write_text(tag + "\n")
    prefix = f"{MODULE}@{tag}/"
    with ZipFile(dest / f"{tag}.zip", "w") as archive:
        for path in sorted(source.rglob("*")):
            if path.is_file() and not path.is_symlink():
                archive.write(path, prefix + path.relative_to(source).as_posix())
        if not (source / "LICENSE").exists():
            archive.write(ROOT / "LICENSE", prefix + "LICENSE")
    (directory / "go.mod").write_text(
        f"module example.org/consumer\n\ngo 1.20\n\nrequire {MODULE} {tag}\n"
    )
    shutil.copyfile(EXAMPLES / "main.go", directory / "main.go")
    # Only this locally assembled module is exempt from public checksum lookup.
    env = dict(GOWORK="off", GOPROXY=proxy.as_uri(), GONOPROXY="none",
               GONOSUMDB=MODULE, GOMODCACHE=str(directory / "modules"),
               GOTOOLCHAIN="local", GOFLAGS="-modcacherw")
    run(directory, "go", "mod", "download", MODULE, **env)
    run(directory, "go", "mod", "verify", **env)
    run(directory, "go", "run", "-mod=readonly", ".", **env)


def jvm(directory, version):
    pom = ET.parse(ROOT / "jvm/pom.xml")
    if pom.findtext("{*}version") != version:
        raise ValueError("Maven and Rust SDK versions differ")
    jackson = next(dep.findtext("{*}version") for dep in pom.findall("{*}dependencies/{*}dependency")
                   if dep.findtext("{*}artifactId") == "jackson-core")
    cache = Path(os.getenv("MAVEN_REPO", Path.home() / ".m2/repository"))
    target = Path(os.getenv("MAVEN_TARGET", ROOT / "jvm/target"))
    for suffix, entry in [("", "relgate/Engine.class"), ("-sources", "relgate/Engine.java"),
                          ("-javadoc", "relgate/Engine.html")]:
        jar = target / f"relgate-{version}{suffix}.jar"
        with ZipFile(jar) as archive:
            if not archive.read(entry) or archive.testzip() is not None:
                raise ValueError(f"Damaged archive {jar}")
    shutil.copyfile(target / f"relgate-{version}.jar", directory / "relgate.jar")
    dep = cache / "com/fasterxml/jackson/core/jackson-core" / jackson / f"jackson-core-{jackson}.jar"
    shutil.copyfile(dep, directory / "jackson.jar")
    for filename in ["Consumer.java", "Consumer.kt"]:
        shutil.copyfile(EXAMPLES / filename, directory / filename)
    cp = os.pathsep.join(["relgate.jar", "jackson.jar"])
    run(directory, "javac", "--release", "17", "-cp", cp, "-d", "java-out", "Consumer.java")
    run(directory, "java", "-cp", cp + os.pathsep + "java-out", "Consumer")
    run(directory, "kotlinc", "-cp", cp, "Consumer.kt", "-d", "kotlin-out")
    run(directory, "kotlin", "-cp", cp + os.pathsep + "kotlin-out", "ConsumerKt")


if __name__ == "__main__":
    version = tomllib.loads((ROOT / "rust/Cargo.toml").read_text())["package"]["version"]
    for check in [rust, golang, jvm]:
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp)
            shutil.copyfile(ROOT / "examples/docs.json", directory / "docs.json")
            check(directory, version)
            print(f"{check.__name__} {version} consumer checks passed", flush=True)
