# Relgate service

The Go service embeds the native engine. It exposes `POST /v1/check`, `POST /v1/batch`, `GET /ready` and the [relgate.v1.Authorizer](api/check.proto) Check and Batch RPCs. The HTTP and gRPC transports share decision logic. Use it behind a trusted backend which authenticates principals and supplies authoritative attributes. A caller with the bearer token can submit arbitrary principal IDs and attributes. Do not expose it directly to end users.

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
  -d '{"principal":"user:1042","action":"read","resource":"doc:plan","attributes":{"principal.tenant":"acme","resource.tenant":"acme","context.mfa":"true","context.now":"10","resource.expires":"20"}}'
```

Pass the same bearer header in gRPC metadata. Enforce access only after a successful transport response with `allowed=true` and an empty error. Policy denial is a successful RPC or HTTP 200. Availability failures must deny. Only readiness is unauthenticated. To export OpenTelemetry spans set `OTEL_EXPORTER_OTLP_ENDPOINT` to an OTLP HTTP collector base URL and configure `OTEL_SERVICE_NAME`. The check span records allowed and error flags without raw request attributes.

## Batch decisions

Submit 1 to 256 checks in a single request. The 64 KiB input limit applies to the whole batch. HTTP uses `POST /v1/batch`. gRPC uses `relgate.v1.Authorizer/Batch`. Both require the same bearer token as a single check. Only trusted reloads can supply policies or tuples.

```sh
curl -fsS -H "Authorization: Bearer $RELGATE_TOKEN" \
  -H 'Content-Type: application/json' "http://$HTTP_ADDR/v1/batch" \
  -d '{"requests":[
    {"principal":"user:1042","action":"read","resource":"doc:plan","attributes":{"principal.tenant":"acme","resource.tenant":"acme","context.mfa":"true","context.now":"10","resource.expires":"20"}},
    {"principal":"user:2087","action":"read","resource":"doc:plan","attributes":{"principal.tenant":"acme","resource.tenant":"acme","context.mfa":"true","context.now":"10","resource.expires":"20"}}
  ]}'
```

The `decisions` array contains one check response per input in the same order. For the typed example above, the first is allowed and the second is explicitly blocked. Each item starts with its own evaluation budget. A policy error denies that item and sets its `error` field. Inspect every result separately. Malformed JSON, unknown fields and invalid batch sizes reject the whole HTTP request. Rate limit by total checks as well as requests.

A batch pins one snapshot for the full evaluation. In-flight batches can finish on a previous snapshot during a reload. A failed reload makes new batches unavailable until recovery.

## Snapshot sources

Set POLICY and TUPLES to local file paths, or set DATABASE_URL to a PostgreSQL DSN that verifies the server identity. PostgreSQL takes precedence. Create the [table](schema.sql) and insert a row with name, policy text and tuple text. SNAPSHOT selects the row and defaults to `default`. The service needs only SELECT access. PostgreSQL loads both columns in one statement. Updates to the database are managed by the caller.

Load runs on startup and SIGHUP. A one-entry cache reuses the compiled policy when its source text is unchanged. Every reload binds the current tuples into a fresh snapshot, even on a cache hit. For files, install a consistent pair before signaling and do not write either file during reload. Use immutable, versioned configuration in deployments. The old snapshot remains active until reload finishes. A failed reload disables checks until another load succeeds. No automatic change feed, distributed invalidation or management endpoint is provided. Signal each instance promptly after a change, especially a revocation.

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

## Compare loaded snapshots

To enable authenticated `GET /v1/revision`, provision the same independent random secret in `RELGATE_REVISION_KEY` on each replica of one deployment. Generate 32 random bytes with a secret manager and encode as hex. The service rejects a configured key shorter than 32 bytes or identical to the bearer token. Without the key the route returns 404. Limit access at the proxy to trusted operators because any holder of the service token can otherwise observe changes.

Send the same bearer header as for checks over a private TLS proxy or mesh. A successful response contains one lowercase hex HMAC-SHA256 value followed by a newline. It covers the exact policy and tuple bytes, including whitespace and ordering. The service publishes the ID and engine together after binding succeeds. A failed reload returns 503 for this endpoint and new decisions. The unauthenticated readiness probe never reports the ID.

Compare each replica with a trusted instance loaded from the approved snapshot using the same key. Also probe the expected decisions and check the image digest. IDs have no ordering and cannot prove freshness, engine equivalence or the snapshot used by an earlier call. Rotating the revision key requires restarting replicas and establishing a new reference. Rotating just the bearer token preserves the ID.

Run `go test -race -run TestReplicaRevocation .` from this directory to rehearse divergent grants, failed reload, recovery and a replacement with a rotated token against isolated in-memory HTTPS servers. See the [cluster drill](../deploy/README.md#isolated-cluster-drill) for checks requiring a real cluster.

## Pin decisions to an approved snapshot

For both single and batch checks, set HTTP header `X-Relgate-Revision` or gRPC metadata `x-relgate-revision` to the approved 64-character lowercase hex snapshot ID. Distribute that value from the trusted publisher. Strip user-supplied values at the backend. Never obtain a fallback ID from the replica handling a failed check.

Set `RELGATE_EXPECTED_REVISION` alongside `RELGATE_REVISION_KEY` to require this header on every decision. The service refuses startup on an unexpected snapshot. A mismatched reload disables readiness and new checks. A missing required ID, a duplicate ID or a mismatch returns HTTP 503 or gRPC Unavailable without decisions. Without a configured pin, legacy clients can omit the header. A supplied ID is always enforced, even if the server has no revision key.

The comparison uses the exact immutable snapshot evaluated by the request. A stale server and a stale caller can still agree on an old ID. Drain affected traffic and in-flight work, distribute the new ID to every trusted caller, replace the pinned replicas and verify the denied and unaffected probes before resuming. Never retry without the pin. Pinning does not cancel in-flight calls or synchronize replicas automatically.
