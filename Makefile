.PHONY: test rust go jvm kotlin
test: rust go jvm kotlin

rust:
	cd rust && cargo test

go:
	cd go && go test -count=1 ./...

build/relgate.jar: jvm/src/relgate/Engine.java
	mkdir -p build/classes
	javac --release 17 -d build/classes $<
	jar --create --file $@ -C build/classes relgate

jvm: build/relgate.jar
	javac --release 17 -cp $< -d build/test tests/Conformance.java
	java -cp $<:build/test Conformance

kotlin: build/relgate.jar
	kotlinc -cp $< examples/Check.kt -d build/example
	kotlin -cp $<:build/example CheckKt
