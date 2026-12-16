package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/ivanyugueros/relgate/go"
)

func TestBatch(t *testing.T) {
	e, err := relgate.Compile("permit p read doc when context.mfa == true", "")
	if err != nil {
		t.Fatal(err)
	}
	const allow = "user:1042 read doc:p context.mfa=true"
	for _, tc := range []struct {
		source string
		code   int
		count  int
	}{
		{allow, 0, 1},
		{"// requests\nuser:1042 read doc:p context.mfa=false\n" + allow, 1, 2},
		{"user:1042 read doc:p\n" + allow, 2, 2},
		{allow + " context.mfa=false", 2, 0},
		{allow + "\nbad", 2, 0},
		{"", 2, 0},
	} {
		var buf bytes.Buffer
		code, err := batch(e, tc.source, &buf)
		if code != tc.code {
			t.Fatal(tc, code)
		}
		if tc.count == 0 {
			if err == nil || buf.Len() > 0 {
				t.Fatal("expected parse error without output")
			}
			continue
		}
		var ds []relgate.Decision
		if err != nil || json.Unmarshal(buf.Bytes(), &ds) != nil || len(ds) != tc.count || !ds[len(ds)-1].Allowed {
			t.Fatal(err, buf.String())
		}
	}
}
