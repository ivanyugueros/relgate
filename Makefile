.PHONY: test rust go jvm kotlin
test: rust go jvm kotlin

rust:
	cd rust && cargo test

go:
	cd go && go test -count=1 ./...

JACKSON := build/jackson-core-2.20.1.jar
$(JACKSON):
	mkdir -p build
	curl -fsSL https://repo.maven.apache.org/maven2/com/fasterxml/jackson/core/jackson-core/2.20.1/jackson-core-2.20.1.jar -o $@.tmp
	echo "ffab4d957daa2796cf24cb66d0b78a7090f1bcbe17c3a4578f09affaaf137089  $@.tmp" | sha256sum -c -
	mv $@.tmp $@

build/relgate.jar: $(wildcard jvm/src/relgate/*.java) $(JACKSON)
	mkdir -p build/classes
	javac --release 17 -cp $(JACKSON) -d build/classes $(filter %.java,$^)
	jar --create --file $@ -C build/classes relgate

jvm: build/relgate.jar
	javac --release 17 -cp $<:$(JACKSON) -d build/test tests/Conformance.java
	java -cp $<:$(JACKSON):build/test Conformance

kotlin: build/relgate.jar
	kotlinc -cp $<:$(JACKSON) examples/Check.kt -d build/example
	kotlin -cp $<:$(JACKSON):build/example CheckKt

.PHONY: benchmark
benchmark: build/relgate.jar
	cd bench/rust && cargo build --release --locked
	cd bench/go && go build -mod=readonly -o ../../build/bench-go .
	javac --release 17 -cp $< -d build/test bench/Bench.java
	echo 'engine,scenario,round,ns_per_check' >build/results.csv
	bench/rust/target/release/relgate-bench >>build/results.csv
	GOMAXPROCS=4 build/bench-go >>build/results.csv
	java -Xms256m -Xmx256m -cp $<:$(JACKSON):build/test Bench >>build/results.csv
	python3 bench/summary.py build/results.csv
