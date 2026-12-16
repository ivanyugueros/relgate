package main

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ivanyugueros/relgate/service/api"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func TestHandlers(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POLICY", "../examples/docs.rg")
	t.Setenv("TUPLES", "../examples/docs.tuples")
	s := &server{token: strings.Repeat("x", 32)}
	if err := s.reload(); err != nil {
		t.Fatal(err)
	}
	listener := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	defer srv.Stop()
	api.RegisterAuthorizerServer(srv, s)
	go srv.Serve(listener)
	conn, err := grpc.NewClient("passthrough:///test", grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := api.NewAuthorizerClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := &api.CheckRequest{Principal: "user:1042", Action: "read", Resource: "doc:plan", Attributes: map[string]string{"principal.tenant": "x", "resource.tenant": "x", "context.mfa": "true"}}
	if _, err := client.Check(ctx, req); status.Code(err) != codes.Unauthenticated {
		t.Fatal(err)
	}
	auth := "Bearer " + s.token
	ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("authorization", auth))
	post := func(raw, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/v1/check", strings.NewReader(raw))
		r.Header.Set("Authorization", token)
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, r)
		return w
	}
	if post("{}", "").Code != 401 || post(`{"action":"read","action":"write"}`, auth).Code != 400 {
		t.Fatal("request validation")
	}
	for _, p := range []string{"user:1042", "user:2087"} {
		req.Principal = p
		got, err := client.Check(ctx, req)
		if err != nil || got.Allowed != (p == "user:1042") {
			t.Fatal(got, err)
		}
		raw, _ := protojson.Marshal(req)
		w := post(string(raw), auth)
		var d api.CheckResponse
		if w.Code != 200 || protojson.Unmarshal(w.Body.Bytes(), &d) != nil || !proto.Equal(got, &d) {
			t.Fatal(w.Body.String())
		}
	}
	batch, err := client.Batch(ctx, &api.BatchRequest{Requests: []*api.CheckRequest{req}})
	if err != nil || len(batch.Decisions) != 1 || batch.Decisions[0].Allowed || len(batch.Decisions[0].Forbids) != 1 {
		t.Fatalf("gRPC batch: %v %v", batch, err)
	}
	t.Setenv("POLICY", "missing-file")
	if s.reload() == nil || post("{}", auth).Code != 503 {
		t.Fatal("stale authorization")
	}
	if _, err = client.Check(ctx, req); status.Code(err) != codes.Unavailable {
		t.Fatal(err)
	}
}

func TestPostgres(t *testing.T) {
	url := os.Getenv("RELGATE_TEST_DATABASE")
	if url == "" {
		t.Skip("set RELGATE_TEST_DATABASE to a disposable database")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ddl, err := os.ReadFile("schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(string(ddl)); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("test_%d", time.Now().UnixNano())
	t.Setenv("SNAPSHOT", name)
	t.Setenv("DATABASE_URL", url)
	if _, err = db.Exec("INSERT INTO relgate_snapshots VALUES ($1,$2,$3)", name, "permit p read doc when rel v", "user:a v doc:d"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DELETE FROM relgate_snapshots WHERE name=$1", name)
	s := &server{}
	for _, allow := range []bool{true, false} {
		if err := s.reload(); err != nil {
			t.Fatal(err)
		}
		if s.engine.Load().Check("user:a", "read", "doc:d", nil).Allowed != allow {
			t.Fatal("unexpected decision")
		}
		if _, err = db.Exec("UPDATE relgate_snapshots SET tuples='' WHERE name=$1", name); err != nil {
			t.Fatal(err)
		}
	}
}
