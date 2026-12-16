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
	"google.golang.org/protobuf/proto"
)

func TestBatch(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DATABASE_URL", "")
	policy, tuples := dir+"/policy", dir+"/tuples"
	t.Setenv("POLICY", policy)
	t.Setenv("TUPLES", tuples)
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(policy, "prepare doc:plan viewer 100\npermit read read doc when rel viewer\nforbid block read doc when rel blocked")
	grants := "user:1042 viewer doc:plan\nuser:2087 viewer doc:plan\nuser:2087 blocked doc:plan"
	write(tuples, grants)
	s := &server{token: strings.Repeat("x", 32)}
	reload := func() {
		t.Helper()
		if err := s.reload(); err != nil {
			t.Fatal(err)
		}
	}
	reload()
	auth := "Bearer " + s.token
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", auth))
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if out, err := s.Batch(cancelled, &api.BatchRequest{Requests: []*api.CheckRequest{{Principal: "user:1042", Action: "read", Resource: "doc:plan"}}}); out != nil || status.Code(err) != codes.Canceled {
		t.Fatal(out, err)
	}
	handler := s.handler()
	post := func(raw string, want int, tokens ...string) *api.BatchResponse {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/batch", strings.NewReader(raw))
		for _, token := range tokens {
			r.Header.Add("Authorization", token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("HTTP %d, want %d, headers %v", w.Code, want, w.Header())
		}
		if want != 200 {
			return nil
		}
		var out api.BatchResponse
		if err := protojson.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return &out
	}
	post("{}", 401)
	post("{}", 401, auth, auth)
	for _, raw := range []string{
		`{}`, `{"requests":[]}`, `{"requests":[null]}`, `{"requests":[{}],"requests":[{}]}`,
		`{"requests":[{}],"policy":"permit"}`, `{"requests":[{"tuples":"unknown"}]}`,
		`{"requests":[{"action":"read","action":"edit"}]}`,
		`{"requests":[` + strings.Repeat("{},", 256) + `{}]}`,
		strings.Repeat(" ", maxSize) + `{"requests":[{}]}`,
	} {
		post(raw, 400, auth)
	}
	if _, err := s.Batch(context.Background(), &api.BatchRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatal(err)
	}
	for _, bad := range []*api.BatchRequest{nil, {}, {Requests: []*api.CheckRequest{nil}}, {Requests: make([]*api.CheckRequest, 257)}} {
		if _, err := s.Batch(ctx, bad); status.Code(err) != codes.InvalidArgument {
			t.Fatal(err)
		}
	}
	req := &api.BatchRequest{Requests: []*api.CheckRequest{
		{Principal: "user:1042", Action: "read", Resource: "doc:plan"},
		{Principal: "user:2087", Action: "read", Resource: "doc:plan"},
		{},
	}}
	raw, err := protojson.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	got := post(string(raw), 200, auth)
	rpc, err := s.Batch(ctx, req)
	if err != nil || !proto.Equal(rpc, got) || len(got.Decisions) != 3 {
		t.Fatalf("RPC %v %v REST %v", rpc, err, got)
	}
	for i, r := range req.Requests {
		single, err := s.Check(ctx, r)
		if err != nil || !proto.Equal(single, got.Decisions[i]) {
			t.Fatalf("decision %d %v %v %v", i, single, err, got)
		}
	}
	if !got.Decisions[0].Allowed || got.Decisions[1].Allowed || len(got.Decisions[1].Forbids) != 1 || got.Decisions[2].Error != "invalid request" {
		t.Fatal(got)
	}
	if len(post(`{"requests":[`+strings.Repeat("{},", 255)+`{}]}`, 200, auth).Decisions) != 256 {
		t.Fatal("batch size")
	}
	write(tuples, "")
	reload()
	if post(string(raw), 200, auth).Decisions[0].Allowed {
		t.Fatal("stale tuple grant")
	}
	write(tuples, "bad")
	if s.reload() == nil {
		t.Fatal("invalid tuple accepted")
	}
	post(string(raw), 503, auth)
	if _, err := s.Batch(ctx, req); status.Code(err) != codes.Unavailable {
		t.Fatal(err)
	}
	write(tuples, grants)
	reload()
	if !post(string(raw), 200, auth).Decisions[0].Allowed {
		t.Fatal("reload did not recover")
	}
	write(policy, "forbid all * *")
	reload()
	if post(string(raw), 200, auth).Decisions[0].Allowed {
		t.Fatal("stale policy")
	}
}

// A writer alternates complete snapshots. All decisions in a response must
// match the same snapshot, even when the next batch observes another version.
func TestBatchSnapshot(t *testing.T) {
	s := &server{}
	allow, err := s.bind("permit grant read doc", "")
	if err != nil {
		t.Fatal(err)
	}
	deny, err := s.bind("forbid block read doc", "")
	if err != nil {
		t.Fatal(err)
	}
	s.engine.Store(allow)
	batch := &api.BatchRequest{Requests: make([]*api.CheckRequest, maxBatch)}
	for i := range batch.Requests {
		batch.Requests[i] = &api.CheckRequest{Principal: "user:1042", Action: "read", Resource: "doc:plan"}
	}
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-done:
				return
			default:
				s.engine.Store(deny)
				s.engine.Store(allow)
			}
		}
	}()
	defer func() { close(done); <-stopped }()
	for i := 0; i < 20; i++ {
		out, err := s.decideBatch(context.Background(), batch)
		if err != nil {
			t.Fatal(err)
		}
		for _, result := range out.Decisions[1:] {
			if result.Allowed != out.Decisions[0].Allowed {
				t.Fatal("mixed snapshots in one batch")
			}
		}
	}
}
