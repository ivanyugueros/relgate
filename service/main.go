// relgated is a private authorization endpoint for trusted application backends.
package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ivanyugueros/relgate/go"
	"github.com/ivanyugueros/relgate/service/api"
	_ "github.com/lib/pq"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const maxSize = 64 << 10
const maxBatch = 256

type server struct {
	api.UnimplementedAuthorizerServer
	engine           atomic.Pointer[snapshot]
	token            string
	revisionKey      string
	expectedRevision string
	reloadMu         sync.Mutex
	policies         *relgate.PolicyCache
}

func (s *server) authorized(auth string) bool {
	return s.token != "" && subtle.ConstantTimeCompare([]byte(auth), []byte("Bearer "+s.token)) == 1
}
func (s *server) decide(ctx context.Context, r *api.CheckRequest) (*api.CheckResponse, error) {
	e := s.current(ctx)
	if e == nil {
		return nil, status.Error(codes.Unavailable, "snapshot unavailable")
	}
	_, span := otel.Tracer("relgate").Start(ctx, "relgate.check")
	defer span.End()
	d := e.Check(r.Principal, r.Action, r.Resource, r.Attributes)
	span.SetAttributes(attribute.Bool("relgate.allowed", d.Allowed), attribute.Bool("relgate.error", d.Error != ""))
	return response(d), nil
}

func response(d relgate.Decision) *api.CheckResponse {
	return &api.CheckResponse{Allowed: d.Allowed, Permits: d.Permits, Forbids: d.Forbids, Error: d.Error}
}

func (s *server) decideBatch(ctx context.Context, batch *api.BatchRequest) (*api.BatchResponse, error) {
	if len(batch.GetRequests()) == 0 || len(batch.Requests) > maxBatch {
		return nil, status.Error(codes.InvalidArgument, "expected 1 to 256 requests")
	}
	requests := batch.Requests
	for _, r := range requests {
		if r == nil {
			return nil, status.Error(codes.InvalidArgument, "missing request")
		}
	}
	// Load once so an overlapping reload cannot split the batch between snapshots.
	e := s.current(ctx)
	if e == nil {
		return nil, status.Error(codes.Unavailable, "snapshot unavailable")
	}
	_, span := otel.Tracer("relgate").Start(ctx, "relgate.batch")
	defer span.End()
	span.SetAttributes(attribute.Int("relgate.batch_size", len(requests)))
	out := &api.BatchResponse{Decisions: make([]*api.CheckResponse, len(requests))}
	// Observe cancellation between checks without returning a partial batch.
	for i, r := range requests {
		if err := ctx.Err(); err != nil {
			return nil, status.FromContextError(err).Err()
		}
		out.Decisions[i] = response(e.Evaluate(relgate.Request{Principal: r.Principal, Action: r.Action, Resource: r.Resource, Attrs: r.Attributes}))
	}
	return out, nil
}

func (s *server) Batch(ctx context.Context, r *api.BatchRequest) (*api.BatchResponse, error) {
	auth := metadata.ValueFromIncomingContext(ctx, "authorization")
	if len(auth) != 1 || !s.authorized(auth[0]) {
		return nil, status.Error(codes.Unauthenticated, "unauthorized")
	}
	return s.decideBatch(ctx, r)
}

func (s *server) Check(ctx context.Context, r *api.CheckRequest) (*api.CheckResponse, error) {
	auth := metadata.ValueFromIncomingContext(ctx, "authorization")
	if len(auth) != 1 || !s.authorized(auth[0]) {
		return nil, status.Error(codes.Unauthenticated, "unauthorized")
	}
	return s.decide(ctx, r)
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		if s.engine.Load() == nil {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	})
	if s.revisionKey != "" {
		mux.HandleFunc("GET /v1/revision", s.snapshotRevision)
	}
	mux.HandleFunc("POST /v1/check", rest(s, func() *api.CheckRequest { return new(api.CheckRequest) }, s.decide))
	mux.HandleFunc("POST /v1/batch", rest(s, func() *api.BatchRequest { return new(api.BatchRequest) }, s.decideBatch))
	return mux
}

func rest[Req, Resp proto.Message](s *server, newReq func() Req, decide func(context.Context, Req) (Resp, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if len(r.Header.Values("Authorization")) != 1 || !s.authorized(r.Header.Get("Authorization")) {
			http.Error(w, "unauthorized", 401)
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSize))
		req := newReq()
		if err != nil || protojson.Unmarshal(b, req) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		ctx := metadata.NewIncomingContext(r.Context(), metadata.MD{revisionHeader: r.Header.Values(revisionHeader)})
		d, err := decide(ctx, req)
		if status.Code(err) == codes.InvalidArgument {
			http.Error(w, "invalid request", 400)
			return
		}
		if err != nil {
			http.Error(w, "snapshot unavailable", 503)
			return
		}
		out, err := (protojson.MarshalOptions{EmitUnpopulated: true}).Marshal(d)
		if err != nil {
			http.Error(w, "encoding error", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(out)
	}
}

func (s *server) bind(source, tuples string) (*snapshot, error) {
	if s.policies == nil {
		s.policies = relgate.NewPolicyCache(1)
	}
	p, err := s.policies.GetOrCompile(source)
	if err != nil {
		return nil, err
	}
	engine, err := p.Bind(tuples)
	if err != nil {
		return nil, err
	}
	return &snapshot{Engine: engine, revision: revision(s.revisionKey, source, tuples)}, nil
}

func (s *server) load(ctx context.Context) (*snapshot, error) {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			return nil, err
		}
		defer db.Close()
		var p, t string
		err = db.QueryRowContext(ctx, "SELECT policy, tuples FROM relgate_snapshots WHERE name=$1", env("SNAPSHOT", "default")).Scan(&p, &t)
		if err != nil {
			return nil, err
		}
		return s.bind(p, t)
	}
	p, err := os.ReadFile(env("POLICY", "policy.rg"))
	if err != nil {
		return nil, err
	}
	t, err := os.ReadFile(env("TUPLES", "tuples.txt"))
	if err != nil {
		return nil, err
	}
	return s.bind(string(p), string(t))
}

func (s *server) reload() error {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	e, err := s.load(ctx)
	if err == nil && s.expectedRevision != "" && e.revision != s.expectedRevision {
		err = errors.New("snapshot does not match approved revision")
	}
	if err != nil {
		e = nil
	}
	// Failed reload blocks new checks until the next successful load.
	s.engine.Store(e)
	return err
}
func env(k, fallback string) string {
	if x := os.Getenv(k); x != "" {
		return x
	}
	return fallback
}

func serve() error {
	s := &server{token: os.Getenv("RELGATE_TOKEN"), revisionKey: os.Getenv("RELGATE_REVISION_KEY")}
	if s.revisionKey != "" && (len(s.revisionKey) < 32 || s.revisionKey == s.token) {
		return errors.New("set RELGATE_REVISION_KEY to a separate random secret of at least 32 bytes")
	}
	if expected, set := os.LookupEnv("RELGATE_EXPECTED_REVISION"); set {
		if s.revisionKey == "" || !validRevision(expected) {
			return errors.New("RELGATE_EXPECTED_REVISION requires a revision key and 64 lowercase hex characters")
		}
		s.expectedRevision = expected
	}
	if len(s.token) < 32 {
		return errors.New("set RELGATE_TOKEN to a random secret of at least 32 bytes")
	}
	if err := s.reload(); err != nil {
		return errors.New("initial snapshot unavailable or invalid")
	}
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" {
		exporter, err := otlptracehttp.New(context.Background())
		if err != nil {
			return err
		}
		provider := sdk.NewTracerProvider(sdk.WithBatcher(exporter))
		otel.SetTracerProvider(provider)
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			provider.Shutdown(ctx)
		}()
	}
	listener, err := net.Listen("tcp", env("GRPC_ADDR", "127.0.0.1:9090"))
	if err != nil {
		return err
	}
	rpc := grpc.NewServer(grpc.MaxRecvMsgSize(maxSize))
	api.RegisterAuthorizerServer(rpc, s)
	defer rpc.Stop()
	web := &http.Server{Addr: env("HTTP_ADDR", "127.0.0.1:8080"), Handler: s.handler(), ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	defer web.Close()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGTERM, os.Interrupt)
	defer signal.Stop(signals)
	errs := make(chan error, 2)
	go func() { errs <- rpc.Serve(listener) }()
	go func() { errs <- web.ListenAndServe() }()
	for {
		select {
		case err := <-errs:
			return err
		case sig := <-signals:
			if sig != syscall.SIGHUP {
				return nil
			}
			if err := s.reload(); err != nil {
				log.Print("reload failed, checks disabled")
			} else {
				log.Print("snapshot reloaded")
			}
		}
	}
}
func main() {
	if err := serve(); err != nil {
		log.Fatal(err)
	}
}
