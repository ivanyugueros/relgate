package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"net/http"

	relgate "github.com/ivanyugueros/relgate/go"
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
