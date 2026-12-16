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

// Anchored at the next statement. Unrecognized tails must fail the entire file.
var cedarScope = regexp.MustCompile(`^(permit|forbid)\s*\(\s*principal(?:\s*==\s*([A-Za-z_][A-Za-z0-9_]*)::"([A-Za-z0-9_-]+)")?\s*,\s*action(?:\s*==\s*Action::"([A-Za-z0-9_-]+)")?\s*,\s*resource(?:(?:\s*==\s*([A-Za-z_][A-Za-z0-9_]*)::"([A-Za-z0-9_-]+)")|(?:\s+is\s+([A-Za-z_][A-Za-z0-9_]*)))?\s*\)\s*;`)

// ImportCedar accepts bare or equality-constrained scopes and resource type
// filters. No condition, hierarchy, annotation or template is silently dropped.
func ImportCedar(source string) (string, error) {
	var out strings.Builder
	for i := 1; ; i++ {
		source = strings.TrimLeft(source, " \r\n\t")
		if source == "" {
			break
		}
		m := cedarScope.FindStringSubmatch(source)
		if m == nil {
			return "", fmt.Errorf("unsupported Cedar statement %d", i)
		}
		action, resource := m[4], m[5]
		if action == "" {
			action = "*"
		}
		if resource == "" {
			resource = m[7]
		}
		if resource == "" {
			resource = "*"
		}
		fmt.Fprintf(&out, "%s cedar_%d %s %s", m[1], i, action, resource)
		var conditions []string
		if m[2] != "" {
			conditions = append(conditions, "principal == "+m[2]+":"+m[3])
		}
		if m[6] != "" {
			conditions = append(conditions, "resource == "+m[5]+":"+m[6])
		}
		if len(conditions) > 0 {
			out.WriteString(" when " + strings.Join(conditions, " and "))
		}
		out.WriteByte('\n')
		source = source[len(m[0]):]
	}
	if _, err := Compile(out.String(), ""); err != nil {
		return "", err
	}
	return out.String(), nil
}
