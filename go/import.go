package relgate

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// ImportTuples accepts the OpenFGA WriteRequest.writes tuple_keys envelope.
// Conditions, wildcard users and unsupported fields reject the entire import.
func ImportTuples(source string) (string, error) {
	d := json.NewDecoder(strings.NewReader(source))
	root, err := readRow(d, 0)
	if err != nil {
		return "", err
	}
	if _, err = d.Token(); err != io.EOF || !root.fields("[]tuple_keys") {
		return "", fmt.Errorf("expected tuple_keys")
	}
	var out strings.Builder
	for i, t := range root.lists["tuple_keys"] {
		if !t.fields("user", "relation", "object") {
			return "", fmt.Errorf("unsupported tuple %d", i)
		}
		fmt.Fprintln(&out, t.text["user"], t.text["relation"], t.text["object"])
	}
	if _, err = Compile("", out.String()); err != nil {
		return "", err
	}
	return out.String(), nil
}

var exactCedar = regexp.MustCompile(`^(permit|forbid)\s*\(\s*principal\s*==\s*([A-Za-z_][A-Za-z0-9_]*)::"([A-Za-z0-9_-]+)"\s*,\s*action\s*==\s*Action::"([A-Za-z0-9_-]+)"\s*,\s*resource\s*==\s*([A-Za-z_][A-Za-z0-9_]*)::"([A-Za-z0-9_-]+)"\s*\)\s*;`)

// ImportCedar translates only exact principal/action/resource triples.
// Refuse unconsumed input, including annotations and conditional clauses.
func ImportCedar(source string) (string, error) {
	var out strings.Builder
	for i := 1; ; i++ {
		source = strings.TrimLeft(source, " \r\n\t")
		if source == "" {
			break
		}
		m := exactCedar.FindStringSubmatch(source)
		if m == nil {
			return "", fmt.Errorf("unsupported Cedar statement %d", i)
		}
		fmt.Fprintf(&out, "%s cedar_%d %s %s when principal == %s:%s and resource == %s:%s\n", m[1], i, m[4], m[5], m[2], m[3], m[5], m[6])
		source = source[len(m[0]):]
	}
	if _, err := Compile(out.String(), ""); err != nil {
		return "", err
	}
	return out.String(), nil
}
