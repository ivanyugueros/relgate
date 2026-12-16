# Relgate service

The Go service embeds the native engine. It exposes `POST /v1/check`, `GET /ready`, and the [relgate.v1.Authorizer/Check](api/check.proto) RPC. The HTTP and gRPC transports share decision logic. Use it behind a trusted backend which authenticates principals and supplies authoritative attributes. A caller with the bearer token can submit arbitrary principal IDs and attributes. Do not expose it directly to end users.

## Run locally

From the repository root, use Go 1.26.12 or a newer patched toolchain and a shell with openssl.

```sh
make service
export RELGATE_TOKEN="$(openssl rand -hex 32)"
export POLICY=examples/typed.rg TUPLES=examples/docs.tuples
export HTTP_ADDR=127.0.0.1:18080 GRPC_ADDR=127.0.0.1:19090
build/bin/relgated &
pid=$!
```

The token is required and must be at least 32 bytes. Keep it out of source control and logs. The default addresses are 127.0.0.1 ports 8080 and 9090. Both transports use plaintext. Use a private loopback connection or an authenticated TLS proxy or service mesh across hosts. Explicitly restrict ingress. The application limits HTTP bodies and gRPC request messages to 64 KiB.

```sh
curl -fsS -H "Authorization: Bearer $RELGATE_TOKEN" \
  -H 'Content-Type: application/json' "http://$HTTP_ADDR/v1/check" \
  -d '{"principal":"user:alice","action":"read","resource":"doc:plan","attributes":{"principal.tenant":"acme","resource.tenant":"acme","context.mfa":"true","context.now":"10","resource.expires":"20"}}'
```

Pass the same bearer header in gRPC metadata. Enforce access only after a successful transport response with `allowed=true` and an empty error. Policy denial is a successful RPC or HTTP 200. Availability failures must deny. Only readiness is unauthenticated. To export OpenTelemetry spans set `OTEL_EXPORTER_OTLP_ENDPOINT` to an OTLP HTTP collector base URL and configure `OTEL_SERVICE_NAME`. The check span records allowed and error flags without raw request attributes.

## Snapshot sources

Set POLICY and TUPLES to local file paths, or set DATABASE_URL to a PostgreSQL DSN that verifies the server identity. PostgreSQL takes precedence. Create the [table](schema.sql) and insert a row with name, policy text and tuple text. SNAPSHOT selects the row and defaults to `default`. The service needs only SELECT access. PostgreSQL loads both columns in one statement. Updates to the database are managed by the caller.

Load runs on startup and SIGHUP. For files, install a consistent pair before signaling and do not write either file during reload. Use immutable, versioned configuration in deployments. The old snapshot remains active until reload finishes. A failed reload disables checks until another load succeeds. No automatic change feed, distributed invalidation or management endpoint is provided. Signal each instance promptly after a change, especially a revocation.

```sh
kill -HUP "$pid"
curl -fsS "http://$HTTP_ADDR/ready"
kill "$pid"
```

## Packaging

On Linux with Debian-style Mozilla root certificates, `make image` builds a local non-root scratch image named relgate:0.2.0. Supply your own accessible image reference to [the Helm chart](../deploy/chart). It expects a Kubernetes Secret with key `token` and a ConfigMap with keys `policy.rg` and `tuples.txt`. The default ingress policy selects same-namespace callers with label `app=relgate-client`. Use a CNI enforcing NetworkPolicy and transport encryption. A ConfigMap change alone does not reload running pods.

```sh
helm lint deploy/chart
helm template relgate deploy/chart
```

For PostgreSQL tests only, set RELGATE_TEST_DATABASE to a disposable database before running `cd service && go test -race ./...`. The test creates a table and inserts and removes its own row. Regenerate the API in service/ with protoc, protoc-gen-go and protoc-gen-go-grpc using `protoc --go_out=paths=source_relative:. --go-grpc_out=paths=source_relative:. api/check.proto`.
