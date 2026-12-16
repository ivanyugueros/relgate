package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ivanyugueros/relgate/service/api"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/encoding/protojson"
)

func TestRevisionKey(t *testing.T) {
	key := strings.Repeat("k", 32)
	t.Setenv("RELGATE_TOKEN", key)
	for _, invalid := range []string{"short", key} {
		t.Setenv("RELGATE_REVISION_KEY", invalid)
		if err := serve(); err == nil || !strings.Contains(err.Error(), "RELGATE_REVISION_KEY") {
			t.Fatal("unsafe key accepted")
		}
	}
	w := httptest.NewRecorder()
	(&server{}).handler().ServeHTTP(w, httptest.NewRequest("GET", "/v1/revision", nil))
	if w.Code != 404 || revision("", "a", "b") != "" {
		t.Fatal("revision enabled without key")
	}
	id := revision(key, "ab", "c")
	if id == revision(key, "a", "bc") || id == revision(key, "ab\n", "c") || id == revision(strings.Repeat("z", 32), "ab", "c") {
		t.Fatal("revision must bind key and both framed sources")
	}
}

// Use a private, in-memory TLS transport per replica. These requests never
// connect to a real cluster and can run without permission to open sockets.
func replicaClient(t *testing.T, handler http.Handler) (*http.Client, func()) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: []string{"replica.test"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	listener := bufconn.Listen(1 << 16)
	srv := &http.Server{Handler: handler}
	secure := tls.NewListener(listener, &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		MinVersion:   tls.VersionTLS13,
	})
	go func() { _ = srv.Serve(secure) }()
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig:   &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return listener.DialContext(ctx)
		},
	}}
	stop := func() { srv.Close() }
	t.Cleanup(stop)
	return client, stop
}

// Exercise independent replicas and HTTP clients without Kubernetes. A ready
// replica can still grant revoked access until it loads the new tuple snapshot.
func TestReplicaRevocation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POLICY", dir+"/policy")
	t.Setenv("TUPLES", dir+"/tuples")
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(dir+"/"+name, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("policy", "prepare doc:plan viewer 100\npermit read read doc when rel viewer")
	write("tuples", "user:1042 viewer doc:plan")
	token := strings.Repeat("t", 32)
	key := strings.Repeat("k", 32)
	type replica struct {
		*server
		web  *http.Client
		stop func()
	}
	start := func(token string) replica {
		t.Helper()
		s := &server{token: token, revisionKey: key}
		if err := s.reload(); err != nil {
			t.Fatal(err)
		}
		web, stop := replicaClient(t, s.handler())
		return replica{s, web, stop}
	}
	call := func(r replica, path string, status int, tokens ...string) string {
		t.Helper()
		method, body := "GET", ""
		if path == "/v1/check" {
			method, body = "POST", `{"principal":"user:1042","action":"read","resource":"doc:plan"}`
		}
		req, err := http.NewRequest(method, "https://replica.test"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range tokens {
			req.Header.Add("Authorization", "Bearer "+value)
		}
		resp, err := r.web.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("%s got %d want %d", path, resp.StatusCode, status)
		}
		if path != "/ready" && resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable response")
		}
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(data))
	}
	inspect := func(r replica, allow bool) string {
		t.Helper()
		call(r, "/ready", 204)
		id := call(r, "/v1/revision", 200, r.token)
		raw, err := hex.DecodeString(id)
		if err != nil || len(raw) != 32 {
			t.Fatal("expected opaque revision")
		}
		var d api.CheckResponse
		if err := protojson.Unmarshal([]byte(call(r, "/v1/check", 200, r.token)), &d); err != nil || d.Error != "" || d.Allowed != allow {
			t.Fatalf("unexpected decision %v %v", &d, err)
		}
		return id
	}
	replicas := []replica{start(token), start(token), start(token)}
	a, b, c := replicas[0], replicas[1], replicas[2]
	call(a, "/v1/revision", 401)
	call(a, "/v1/revision", 401, token, token)
	old := inspect(a, true)
	write("tuples", "")
	if err := a.reload(); err != nil {
		t.Fatal(err)
	}
	revoked := inspect(a, false)
	if revoked == old || inspect(b, true) != old || inspect(c, true) != old {
		t.Fatal("expected divergent revisions")
	}
	write("tuples", "invalid")
	if b.reload() == nil {
		t.Fatal("invalid reload succeeded")
	}
	call(b, "/ready", 503)
	call(b, "/v1/revision", 503, token)
	call(b, "/v1/check", 503, token)
	write("tuples", "")
	for _, r := range replicas {
		if err := r.reload(); err != nil {
			t.Fatal(err)
		}
		if inspect(r, false) != revoked {
			t.Fatal("replicas failed to converge")
		}
	}
	c.stop()
	replacement := start(strings.Repeat("n", 32))
	call(replacement, "/v1/revision", 401, token)
	call(replacement, "/v1/check", 401, token)
	if inspect(replacement, false) != revoked {
		t.Fatal("token rotation changed snapshot identity")
	}
}
