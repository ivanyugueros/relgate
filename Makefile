.PHONY: test rust go jvm kotlin
test: rust go jvm kotlin cli models formats blocks

.PHONY: blocks
blocks: cli
	python3 tests/blocks.py
	RELGATE_CASES="$(CURDIR)/build/blocks.txt" $(MAKE) rust go jvm

.PHONY: formats
formats: cli
	python3 tests/formats.py
	RELGATE_CASES="$(CURDIR)/build/formats.txt" $(MAKE) rust go jvm

.PHONY: models
models: cli
	python3 tests/models.py
	RELGATE_CASES="$(CURDIR)/build/models.txt" $(MAKE) rust go jvm

rust:
	cd rust && cargo test

go:
	cd go && go test -count=1 ./...

JACKSON := build/jackson-core-2.20.1.jar
$(JACKSON):
	mkdir -p build
	curl -fsSL https://repo.maven.apache.org/maven2/com/fasterxml/jackson/core/jackson-core/2.20.1/jackson-core-2.20.1.jar -o $@.tmp || \
	  curl -fsSL https://maven-central.storage-download.googleapis.com/maven2/com/fasterxml/jackson/core/jackson-core/2.20.1/jackson-core-2.20.1.jar -o $@.tmp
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
	python3 bench/prepare.py
	cd bench/rust && cargo build --release --locked
	cd bench/go && go build -mod=readonly -o ../../build/bench-go .
	javac --release 17 -cp $< -d build/test bench/Bench.java
	echo 'engine,scenario,round,ns_per_check' >build/results.csv
	bench/rust/target/release/relgate-bench >>build/results.csv
	GOMAXPROCS=4 build/bench-go >>build/results.csv
	java -Xms256m -Xmx256m -cp $<:$(JACKSON):build/test Bench >>build/results.csv
	python3 bench/summary.py build/results.csv

.PHONY: scale
scale: build/relgate.jar
	cd bench/rust && cargo build --release --locked
	cd bench/go && go build -mod=readonly -o ../../build/bench-go .
	javac --release 21 -cp $< -d build/test bench/Scale.java
	python3 bench/scale.py $<:$(JACKSON):build/test

.PHONY: cli
cli:
	cd go && go build -o ../build/bin/relgate ./cmd/relgate
	build/bin/relgate test -policy examples/typed.rg -tuples examples/docs.tuples examples/typed.tests
	build/bin/relgate fmt -policy examples/typed.rg | diff - examples/typed.rg
	build/bin/relgate explain -json examples/docs.json user:1042 read doc:plan context.mfa=true principal.tenant=x resource.tenant=x

.PHONY: properties service
properties:
	mkdir -p build
	python3 tests/properties.py
	RELGATE_CASES="$(CURDIR)/build/generated.txt" $(MAKE) rust go jvm

service:
	cd service && go test ./... && go build -o ../build/bin/relgated .

.PHONY: container-files image
container-files:
	mkdir -p build/container
	cd service && CGO_ENABLED=0 GOOS=linux go build -trimpath -o ../build/container/relgated .
	cat /usr/share/ca-certificates/mozilla/*.crt >build/container/ca-certificates.crt
	chmod 755 build/container/relgated
	chmod 644 build/container/ca-certificates.crt

image: container-files
	docker build -t relgate:0.2.0 -f deploy/Dockerfile build/container

.PHONY: design
design: playground cli
	build/bin/relgate test -policy examples/combined.rg -tuples examples/docs.tuples examples/combined.tests
	cd design && npm ci --ignore-scripts --no-audit --no-fund && npm run build

.PHONY: playground
playground:
	mkdir -p build
	cd go && GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o ../build/relgate.wasm ./cmd/playground
	python3 playground/package.py "$$(go env GOROOT)"

.PHONY: churn churn-tools invalidation
churn-tools: build/relgate.jar
	cd bench/rust && cargo build --release --locked
	cd bench/go && go build -mod=readonly -o ../../build/bench-go .
	javac --release 17 -cp $< -d build/test bench/Churn.java

churn: churn-tools
	python3 bench/scale.py --fixtures-only
	python3 bench/churn.py build/relgate.jar:$(JACKSON):build/test

invalidation: churn-tools
	test -n "$(BASELINE)"
	python3 bench/scale.py --fixtures-only
	python3 bench/invalidation.py "$(BASELINE)" >build/invalidation.csv

.PHONY: migration migration-replay
.PHONY: fga
fga:
	cd bench/go && go build -mod=readonly -o ../../build/bin/relgate-fga ./cmd/relgate-fga

migration: cli fga
	cd bench/rust && cargo build --release --locked
	cd bench/go && go build -mod=readonly -o ../../build/bench-go .
	RELGATE_MIGRATION=1 bench/rust/target/release/relgate-bench >build/cedar.expected
	RELGATE_MIGRATION=1 build/bench-go >build/openfga.expected
	RELGATE_SCOPED=1 bench/rust/target/release/relgate-bench >build/scoped.expected
	diff -u tests/scoped.expected build/scoped.expected
	diff -u tests/cedar.expected build/cedar.expected
	cd bench/go && go test -mod=readonly ./cmd/relgate-fga
	RELGATE_MIGRATION=1 RELGATE_CONDITIONAL=1 build/bench-go >build/conditional.expected
	build/bin/relgate-fga examples/migration/conditional.fga examples/migration/conditional.json user doc >build/conditional.rg
	diff -u examples/migration/conditional.rg build/conditional.rg
	diff -u tests/conditional.expected build/conditional.expected
	diff -u tests/openfga.expected build/openfga.expected
	$(MAKE) migration-replay

migration-replay: cli
	python3 tests/migrate.py
	RELGATE_CASES="$(CURDIR)/build/migration.txt" $(MAKE) rust go jvm
