# Verify SDK release candidates

From a clean checkout, use Python 3.12+, Rust with Cargo, Go 1.20+, a JDK 17+,
Maven, and the Kotlin command-line tools. Build fresh artifacts from the same
revision before running the checks.

```sh
(cd rust && cargo package --locked)
mvn -B -f jvm/pom.xml clean package
python3 release/verify_consumers.py
```

The builds may download dependencies. The final command runs offline. Set
`MAVEN_REPO` if Maven stores dependencies outside `~/.m2/repository` and
`MAVEN_TARGET` if the build outputs are outside `jvm/target`.

Each [consumer](consumers/) compiles [the example policy](../examples/docs.json)
and checks one batch. The inherited viewer gets access and the blocked editor
receives an explicit denial. Both evaluations must finish without errors.

- Rust builds a temporary application against the unpacked Cargo archive.
- Go downloads the candidate from a temporary file proxy into a new module
  cache, verifies it and runs with a read-only module manifest. The test uses
  the public import path with no workspace or replacement directive.
- Java and Kotlin compile separately against the packaged Maven binary and
  its Jackson dependency. The check also validates the source and Javadoc jars.

The Cargo package version selects the candidates. These checks do not publish
artifacts, create Git tags, verify signatures or test public registry resolution.
