package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"net/http"

	relgate "github.com/ivanyugueros/relgate/go"
	"google.golang.org/grpc/metadata"
)

// A single atomic publication associates the revision with exactly the bytes
// accepted by CompilePolicy and Bind. Never log the input data or secret.
type snapshot struct {
	*relgate.Engine
	revision string
}

func revision(key, policy, tuples string) string {
	if key == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(key))
	io.WriteString(mac, "relgate/snapshot/v1\x00")
	var size [8]byte
	for _, part := range []string{policy, tuples} {
		binary.BigEndian.PutUint64(size[:], uint64(len(part)))
		mac.Write(size[:])
		// Avoid a full byte-slice copy of a large tuple snapshot.
		for len(part) > 0 {
			n := min(len(part), 32<<10)
			io.WriteString(mac, part[:n])
			part = part[n:]
		}
	}
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *server) snapshotRevision(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.Header.Values("Authorization")) != 1 || !s.authorized(r.Header.Get("Authorization")) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	current := s.engine.Load()
	if current == nil {
		http.Error(w, "snapshot unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	io.WriteString(w, current.revision+"\n")
}

const revisionHeader = "x-relgate-revision"

func validRevision(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// Compare and evaluate the same immutable snapshot, even during reload.
// In pinned deployments every caller must supply its trusted revision.
func (s *server) current(ctx context.Context) *snapshot {
	e := s.engine.Load()
	values := metadata.ValueFromIncomingContext(ctx, revisionHeader)
	if len(values) == 0 && s.expectedRevision == "" {
		return e
	}
	if e == nil || len(values) != 1 || !validRevision(values[0]) || values[0] != e.revision {
		return nil
	}
	return e
}
