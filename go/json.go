package relgate

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Read tokens explicitly because encoding/json's struct decoder accepts
// duplicate keys and case-insensitive field names.
type jsonRow struct {
	text  map[string]string
	lists map[string][]jsonRow
}

func readRow(d *json.Decoder, depth int) (jsonRow, error) {
	row := jsonRow{map[string]string{}, map[string][]jsonRow{}}
	invalid := fmt.Errorf("invalid JSON object near byte %d", d.InputOffset())
	if t, err := d.Token(); err != nil || t != json.Delim('{') || depth > 2 {
		return row, invalid
	}
	for d.More() {
		k, err := d.Token()
		name, ok := k.(string)
		if err != nil || !ok || row.text[name] != "" || row.lists[name] != nil {
			return row, invalid
		}
		t, err := d.Token()
		if err != nil {
			return row, err
		}
		if t == json.Delim('[') {
			rows := []jsonRow{}
			for d.More() {
				child, err := readRow(d, depth+1)
				if err != nil {
					return row, err
				}
				rows = append(rows, child)
			}
			if end, err := d.Token(); err != nil || end != json.Delim(']') {
				return row, invalid
			}
			row.lists[name] = rows
		} else {
			s, ok := t.(string)
			if !ok || s == "" {
				return row, invalid
			}
			for _, c := range s {
				if c < 33 || c > 126 || c == '/' {
					return row, invalid
				}
			}
			row.text[name] = s
		}
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') {
		return row, invalid
	}
	return row, nil
}

func (r jsonRow) fields(names ...string) bool {
	if len(names) != len(r.text)+len(r.lists) {
		return false
	}
	for _, n := range names {
		if strings.HasPrefix(n, "[]") {
			if r.lists[n[2:]] == nil {
				return false
			}
		} else if r.text[n] == "" {
			return false
		}
	}
	return true
}

// CompileJSON accepts legacy v1, typed v2 and block v3 snapshots.
func CompileJSON(source string) (*Engine, error) {
	p, t, err := lowerJSON(source)
	if err != nil {
		return nil, err
	}
	return Compile(p, t)
}

// SnapshotText validates a snapshot before returning canonical policy and tuple text.
func SnapshotText(source string) (string, string, error) {
	p, t, err := lowerJSON(source)
	if err == nil {
		_, err = Compile(p, t)
	}
	if err != nil {
		return "", "", err
	}
	return p, t, nil
}

var declarations = map[string][]string{
	"schema": {"principal", "resource", "actions"},
	"tenant": {"key"}, "limit": {"max"}, "prepare": {"object", "relation", "max"},
	"relation": {"type", "name", "subjects"}, "computed": {"type", "name"}, "field": {"path", "type"},
}

func lowerJSON(source string) (string, string, error) {
	d := json.NewDecoder(strings.NewReader(source))
	doc, err := readRow(d, 0)
	if err != nil {
		return "", "", err
	}
	if doc.text["version"] == "3" {
		if _, err := d.Token(); err != io.EOF || !doc.fields("version", "[]tokens", "[]tuples") {
			return "", "", fmt.Errorf("invalid v3 snapshot")
		}
		var src, data strings.Builder
		for i, t := range doc.lists["tokens"] {
			v := t.text["value"]
			if !t.fields("value") || blockLexeme.FindString(v) != v {
				return "", "", fmt.Errorf("invalid tokens[%d]", i)
			}
			src.WriteString(v)
			src.WriteByte(' ')
		}
		if !IsBlockPolicy(src.String()) {
			return "", "", fmt.Errorf("v3 requires a block schema")
		}
		for i, row := range doc.lists["tuples"] {
			if !row.fields("user", "relation", "object") {
				return "", "", fmt.Errorf("invalid tuples[%d]", i)
			}
			fmt.Fprintln(&data, row.text["user"], row.text["relation"], row.text["object"])
		}
		return strings.TrimSpace(src.String()) + "\n", data.String(), nil
	}
	typed := doc.text["version"] == "2"
	fields := []string{"version", "[]rules", "[]derivations", "[]tuples"}
	if typed {
		fields = append(fields, "[]declarations")
	}
	if _, err := d.Token(); err != io.EOF || !doc.fields(fields...) || !typed && doc.text["version"] != "1" {
		return "", "", fmt.Errorf("invalid JSON snapshot or version")
	}
	var policy, tuples strings.Builder
	schema := false
	for i, r := range doc.lists["declarations"] {
		kind := r.text["kind"]
		keys, ok := declarations[kind]
		if !ok || !r.fields(append([]string{"kind"}, keys...)...) {
			return "", "", fmt.Errorf("invalid declarations[%d]", i)
		}
		schema = schema || kind == "schema"
		policy.WriteString(kind)
		for _, k := range keys {
			v := r.text[k]
			if k == "actions" || k == "subjects" {
				for _, word := range strings.Split(v, ",") {
					if word == "" {
						return "", "", fmt.Errorf("invalid list at declarations[%d]", i)
					}
				}
				v = strings.ReplaceAll(v, ",", " ")
			}
			policy.WriteString(" " + v)
		}
		policy.WriteByte('\n')
	}
	if typed && !schema {
		return "", "", fmt.Errorf("missing schema")
	}
	for i, r := range doc.lists["derivations"] {
		if !r.fields("type", "relation", "target") && !r.fields("type", "relation", "target", "from") {
			return "", "", fmt.Errorf("invalid derivations[%d]", i)
		}
		v := r.text
		fmt.Fprintf(&policy, "derive %s %s %s", v["type"], v["relation"], v["target"])
		if v["from"] != "" {
			fmt.Fprintf(&policy, " from %s", v["from"])
		}
		policy.WriteByte('\n')
	}
	for i, r := range doc.lists["rules"] {
		v := r.text
		if !r.fields("effect", "id", "action", "resource", "[]when") || (v["effect"] != "permit" && v["effect"] != "forbid") {
			return "", "", fmt.Errorf("invalid rules[%d]", i)
		}
		fmt.Fprintf(&policy, "%s %s %s %s", v["effect"], v["id"], v["action"], v["resource"])
		join := " when "
		for j, c := range r.lists["when"] {
			if typed && c.fields("join") && c.text["join"] == "or" {
				if join != " and " || j+1 == len(r.lists["when"]) {
					return "", "", fmt.Errorf("misplaced or")
				}
				join = " or "
				continue
			}
			policy.WriteString(join)
			join = " and "
			t := c.text
			if c.fields("relation") {
				fmt.Fprintf(&policy, "rel %s", t["relation"])
			} else if c.fields("left", "op", "right") && field(t["left"]) {
				fmt.Fprintf(&policy, "%s %s %s", t["left"], t["op"], t["right"])
			} else {
				return "", "", fmt.Errorf("invalid rules[%d].when[%d]", i, j)
			}
		}
		policy.WriteByte('\n')
	}
	for i, r := range doc.lists["tuples"] {
		if !r.fields("user", "relation", "object") {
			return "", "", fmt.Errorf("invalid tuples[%d]", i)
		}
		fmt.Fprintf(&tuples, "%s %s %s\n", r.text["user"], r.text["relation"], r.text["object"])
	}
	if strings.Contains(policy.String(), "{") {
		return "", "", fmt.Errorf("block schema requires version 3")
	}
	return policy.String(), tuples.String(), nil
}

// TypedJSON converts validated typed policy and tuple text into a v2 snapshot.
func TypedJSON(policy, tuples string) (string, error) {
	return encodeSnapshot(policy, tuples, true)
}

// LegacyJSON exports v1 text without dropping declarations from typed policies.
func LegacyJSON(policy, tuples string) (string, error) {
	return encodeSnapshot(policy, tuples, false)
}

func encodeSnapshot(policy, tuples string, typed bool) (string, error) {
	if IsBlockPolicy(policy) {
		return "", fmt.Errorf("block policies require JSON v3")
	}
	if _, err := Compile(policy, tuples); err != nil {
		return "", err
	}
	type row map[string]any
	decl, deriv, rules, edges := []row{}, []row{}, []row{}, []row{}
	schema := false
	for _, line := range strings.Split(policy, "\n") {
		w := words(line)
		if len(w) == 0 {
			continue
		}
		if keys, ok := declarations[w[0]]; ok {
			d := row{"kind": w[0]}
			schema = schema || w[0] == "schema"
			for i, k := range keys {
				d[k] = w[i+1]
				if k == "actions" || k == "subjects" {
					d[k] = strings.Join(w[i+1:], ",")
				}
			}
			decl = append(decl, d)
		} else if w[0] == "derive" {
			d := row{"type": w[1], "relation": w[2], "target": w[3]}
			if len(w) == 6 {
				d["from"] = w[5]
			}
			deriv = append(deriv, d)
		} else {
			tests, valid := parseTests(w[4:], typed)
			if !valid {
				return "", fmt.Errorf("cannot represent rule %s", w[1])
			}
			conditions := []row{}
			for _, t := range tests {
				switch t.op {
				case "rel":
					conditions = append(conditions, row{"relation": t.right})
				case "or":
					conditions = append(conditions, row{"join": "or"})
				default:
					conditions = append(conditions, row{"left": t.left, "op": t.op, "right": t.right})
				}
			}
			rules = append(rules, row{"effect": w[0], "id": w[1], "action": w[2], "resource": w[3], "when": conditions})
		}
	}
	if typed && !schema {
		return "", fmt.Errorf("v2 requires a typed schema")
	}
	for _, line := range strings.Split(tuples, "\n") {
		if w := words(line); len(w) > 0 {
			edges = append(edges, row{"user": w[0], "relation": w[1], "object": w[2]})
		}
	}
	doc := row{"version": "1", "derivations": deriv, "rules": rules, "tuples": edges}
	if typed {
		doc["version"], doc["declarations"] = "2", decl
	} else if len(decl) != 0 {
		return "", fmt.Errorf("v1 cannot represent declarations")
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	return string(data), err
}

// BlockJSON converts validated block syntax and tuples into a v3 token snapshot.
func BlockJSON(policy, tuples string) (string, error) {
	if !IsBlockPolicy(policy) {
		return "", fmt.Errorf("expected block syntax")
	}
	if _, err := Compile(policy, tuples); err != nil {
		return "", err
	}
	lexemes, err := lexBlocks(policy)
	if err != nil {
		return "", err
	}
	type row map[string]string
	tokens := make([]row, 0, len(lexemes))
	for _, t := range lexemes {
		tokens = append(tokens, row{"value": t.text})
	}
	edges := []row{}
	for _, line := range strings.Split(tuples, "\n") {
		if w := words(line); len(w) > 0 {
			edges = append(edges, row{"user": w[0], "relation": w[1], "object": w[2]})
		}
	}
	data, err := json.MarshalIndent(map[string]any{"version": "3", "tokens": tokens, "tuples": edges}, "", "  ")
	return string(data), err
}
