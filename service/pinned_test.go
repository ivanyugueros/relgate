package main

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ivanyugueros/relgate/service/api"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
)

func TestPinnedRevocation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POLICY", dir+"/policy")
	t.Setenv("TUPLES", dir+"/tuples")
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(dir+"/"+name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	policy := "prepare doc:plan viewer 100\npermit read read doc when rel viewer"
	grant := "user:1042 viewer doc:plan"
	key := strings.Repeat("k", 32)
	old, approved := revision(key, policy, grant), revision(key, policy, "")
	write("policy", policy)
	write("tuples", grant)
	s := &server{token: strings.Repeat("t", 32), revisionKey: key, expectedRevision: old}
	if err := s.reload(); err != nil {
		t.Fatal(err)
	}
	req := &api.CheckRequest{Principal: "user:1042", Action: "read", Resource: "doc:plan"}
	batch := &api.BatchRequest{Requests: []*api.CheckRequest{req, req}}
	auth := "Bearer " + s.token
	check := func(code int, allowed bool, ids ...string) {
		t.Helper()
		md := metadata.Pairs("authorization", auth)
		for _, id := range ids {
			md.Append(revisionHeader, id)
		}
		ctx := metadata.NewIncomingContext(context.Background(), md)
		d, err := s.Check(ctx, req)
		b, berr := s.Batch(ctx, batch)
		if code == 503 {
			if d != nil || b != nil || status.Code(err) != codes.Unavailable || status.Code(berr) != codes.Unavailable {
				t.Fatal("expected unavailable without decisions")
			}
		} else if err != nil || berr != nil || d.Error != "" || d.Allowed != allowed || len(b.Decisions) != 2 || b.Decisions[0].Allowed != allowed || b.Decisions[1].Allowed != allowed {
			t.Fatal("wrong gRPC decisions")
		}
		for _, path := range []string{"/v1/check", "/v1/batch"} {
			body, _ := protojson.Marshal(req)
			if path == "/v1/batch" {
				body, _ = protojson.Marshal(batch)
			}
			r := httptest.NewRequest("POST", path, strings.NewReader(string(body)))
			r.Header.Set("Authorization", auth)
			for _, id := range ids {
				r.Header.Add(revisionHeader, id)
			}
			w := httptest.NewRecorder()
			s.handler().ServeHTTP(w, r)
			if w.Code != code {
				t.Fatalf("%s status %d want %d", path, w.Code, code)
			}
			if code == 200 {
				var result api.BatchResponse
				if path == "/v1/batch" {
					if err := protojson.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.Decisions) != 2 {
						t.Fatal("invalid HTTP batch")
					}
				} else {
					var single api.CheckResponse
					if err := protojson.Unmarshal(w.Body.Bytes(), &single); err != nil {
						t.Fatal(err)
					}
					result.Decisions = []*api.CheckResponse{&single}
				}
				for _, item := range result.Decisions {
					if item.Error != "" || item.Allowed != allowed {
						t.Fatal("wrong HTTP decision")
					}
				}
			}
		}
	}
	check(200, true, old)
	check(503, false)
	check(503, false, old, old)
	check(503, false, "")
	check(503, false, approved)
	write("tuples", "")
	if s.reload() == nil || s.engine.Load() != nil {
		t.Fatal("mismatch should disable replica")
	}
	check(503, false, old)
	s.expectedRevision = approved
	if err := s.reload(); err != nil {
		t.Fatal(err)
	}
	check(200, false, approved)
	check(503, false, old)
	write("tuples", grant)
	if s.reload() == nil || s.engine.Load() != nil {
		t.Fatal("accepted rollback of grants")
	}
	check(503, false, approved)
	s.expectedRevision = ""
	s.revisionKey = ""
	if err := s.reload(); err != nil {
		t.Fatal(err)
	}
	check(200, true)
	check(503, false, approved)
}

func TestExpectedRevisionConfiguration(t *testing.T) {
	t.Setenv("RELGATE_TOKEN", strings.Repeat("x", 32))
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POLICY", t.TempDir()+"/missing")
	for _, tc := range []struct{ key, revision string }{
		{"", strings.Repeat("a", 64)},
		{strings.Repeat("k", 32), ""},
		{strings.Repeat("k", 32), strings.Repeat("A", 64)},
		{strings.Repeat("k", 32), strings.Repeat("a", 63)},
	} {
		t.Setenv("RELGATE_REVISION_KEY", tc.key)
		t.Setenv("RELGATE_EXPECTED_REVISION", tc.revision)
		if err := serve(); err == nil || !strings.Contains(err.Error(), "RELGATE_EXPECTED_REVISION") {
			t.Fatal("invalid configuration must fail before loading")
		}
	}
}
