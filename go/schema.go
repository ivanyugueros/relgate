package relgate

import (
	"strconv"
	"strings"
)

// A typed snapshot covers one principal/resource pair and its supporting graph.
type schema struct {
	principal, resource string
	actions             map[string]bool
	fields              map[string]string
	relations           map[key]map[string]bool
	tenant              string
}

func (s *schema) header(w []string) bool {
	if len(w) < 4 || s.principal != "" {
		return false
	}
	for _, v := range w[1:] {
		if !atom(v) {
			return false
		}
	}
	s.principal, s.resource = w[1], w[2]
	s.actions = map[string]bool{}
	s.fields = map[string]string{}
	s.relations = map[key]map[string]bool{}
	for _, v := range w[3:] {
		if s.actions[v] {
			return false
		}
		s.actions[v] = true
	}
	return true
}
func (s *schema) declare(w []string) bool {
	if s.principal == "" {
		return false
	}
	switch w[0] {
	case "field":
		if len(w) != 3 || !field(w[1]) || !strings.Contains(w[1], ".") || s.fields[w[1]] != "" {
			return false
		}
		switch w[2] {
		case "bool", "string", "int", "time":
			s.fields[w[1]] = w[2]
			return true
		}
	case "tenant":
		if len(w) != 2 || !atom(w[1]) || s.tenant != "" {
			return false
		}
		s.tenant = w[1]
		return true
	case "computed":
		if len(w) != 3 || !atom(w[1]) || !atom(w[2]) {
			return false
		}
		k := key{w[1], w[2]}
		if s.relations[k] != nil {
			return false
		}
		s.relations[k] = map[string]bool{}
		return true
	case "relation":
		if len(w) < 4 || !atom(w[1]) || !atom(w[2]) {
			return false
		}
		k := key{w[1], w[2]}
		if s.relations[k] != nil {
			return false
		}
		types := map[string]bool{}
		for _, v := range w[3:] {
			typ, r, set := strings.Cut(v, "#")
			if !atom(typ) || set && !atom(r) || types[v] {
				return false
			}
			types[v] = true
		}
		s.relations[k] = types
		return true
	}
	return false
}
func (s schema) validGraph(derives map[key][]derivation) bool {
	for k, types := range s.relations {
		if len(types) == 0 && len(derives[k]) == 0 {
			return false
		}
		for t := range types {
			if typ, r, set := strings.Cut(t, "#"); set && s.relations[key{typ, r}] == nil {
				return false
			}
		}
	}
	return true
}
func (s schema) derive(k key, d derivation) bool {
	if s.principal == "" {
		return true
	}
	if s.relations[k] == nil {
		return false
	}
	if d.parent == "" {
		return s.relations[key{k.object, d.target}] != nil
	}
	parents := s.relations[key{k.object, d.parent}]
	for p := range parents {
		if s.relations[key{p, d.target}] == nil {
			return false
		}
	}
	return len(parents) > 0
}
func kind(id string) string { k, _, _ := strings.Cut(id, ":"); return k }
func (s schema) tuple(w []string) bool {
	if s.principal == "" {
		return true
	}
	sub, r, set := strings.Cut(w[0], "#")
	typ := kind(sub)
	if set {
		typ += "#" + r
	}
	return s.relations[key{kind(w[2]), w[1]}][typ]
}
func validValue(t, v string) bool {
	switch t {
	case "bool":
		return v == "true" || v == "false"
	case "int", "time":
		n, err := strconv.ParseInt(v, 10, 64)
		return err == nil && strconv.FormatInt(n, 10) == v
	case "string", "":
		return true
	default:
		return entity(v) && kind(v) == t[1:]
	}
}
func (s schema) typ(f string) string {
	if f == "principal" {
		return "@" + s.principal
	}
	if f == "resource" {
		return "@" + s.resource
	}
	return s.fields[f]
}
func (s schema) validate(r rule) bool {
	if s.principal == "" {
		return true
	}
	if r.action != "*" && !s.actions[r.action] || r.kind != "*" && r.kind != s.resource {
		return false
	}
	for _, c := range r.tests {
		if c.op == "or" {
			continue
		}
		if c.op == "rel" {
			if s.relations[key{s.resource, c.right}] == nil {
				return false
			}
			continue
		}
		t := s.typ(c.left)
		if t == "" {
			return false
		}
		switch c.op {
		case "in", "notin":
			for _, v := range strings.Split(c.right, ",") {
				if !(atom(v) || entity(v)) || !validValue(t, v) {
					return false
				}
			}
			continue
		case "==", "!=":
		case "<", "<=", ">", ">=":
			if t != "int" && t != "time" {
				return false
			}
		default:
			return false
		}
		if field(c.right) {
			if s.typ(c.right) != t {
				return false
			}
		} else if !validValue(t, c.right) {
			return false
		}
	}
	return true
}
func (s schema) requestScope(p, a, r string, attrs map[string]string) string {
	if s.principal == "" {
		return ""
	}
	if kind(p) != s.principal || kind(r) != s.resource || !s.actions[a] {
		return "invalid request"
	}
	if s.tenant != "" {
		x, y := attrs["principal."+s.tenant], attrs["resource."+s.tenant]
		if x == "" || x != y {
			return "tenant mismatch"
		}
	}
	return ""
}
func (s schema) validateAttrs(attrs map[string]string) string {
	if s.principal == "" {
		return ""
	}
	for k, v := range attrs {
		if !validValue(s.fields[k], v) {
			return "invalid attribute"
		}
	}
	return ""
}
func compare(x, op, y string) bool {
	switch op {
	case "==":
		return x == y
	case "!=":
		return x != y
	case "in", "notin":
		found := false
		for _, v := range strings.Split(y, ",") {
			if v == x {
				found = true
				break
			}
		}
		return found == (op == "in")
	}
	a, _ := strconv.ParseInt(x, 10, 64)
	b, _ := strconv.ParseInt(y, 10, 64)
	switch op {
	case "<":
		return a < b
	case "<=":
		return a <= b
	case ">":
		return a > b
	case ">=":
		return a >= b
	}
	return false
}
