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

// CompileJSON validates an entire version 1 JSON snapshot.
func CompileJSON(source string) (*Engine, error) {
	d := json.NewDecoder(strings.NewReader(source))
	doc, err := readRow(d, 0)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF || !doc.fields("version", "[]rules", "[]derivations", "[]tuples") || doc.text["version"] != "1" {
		return nil, fmt.Errorf("invalid JSON snapshot or version")
	}
	var policy, tuples strings.Builder
	for i, r := range doc.lists["derivations"] {
		if !r.fields("type", "relation", "target") && !r.fields("type", "relation", "target", "from") {
			return nil, fmt.Errorf("invalid derivations[%d]", i)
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
			return nil, fmt.Errorf("invalid rules[%d]", i)
		}
		fmt.Fprintf(&policy, "%s %s %s %s", v["effect"], v["id"], v["action"], v["resource"])
		for j, c := range r.lists["when"] {
			if j == 0 {
				policy.WriteString(" when ")
			} else {
				policy.WriteString(" and ")
			}
			t := c.text
			if c.fields("relation") {
				fmt.Fprintf(&policy, "rel %s", t["relation"])
			} else if c.fields("left", "op", "right") && field(t["left"]) {
				fmt.Fprintf(&policy, "%s %s %s", t["left"], t["op"], t["right"])
			} else {
				return nil, fmt.Errorf("invalid rules[%d].when[%d]", i, j)
			}
		}
		policy.WriteByte('\n')
	}
	for i, r := range doc.lists["tuples"] {
		if !r.fields("user", "relation", "object") {
			return nil, fmt.Errorf("invalid tuples[%d]", i)
		}
		fmt.Fprintf(&tuples, "%s %s %s\n", r.text["user"], r.text["relation"], r.text["object"])
	}
	return Compile(policy.String(), tuples.String())
}
