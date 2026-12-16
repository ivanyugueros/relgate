// Package relgate evaluates policies against an immutable tuple snapshot.
package relgate

import (
	"fmt"
	"strings"
)

type Decision struct {
	Allowed          bool
	Permits, Forbids []string
	Error            string
}
type key struct{ object, relation string }
type derivation struct{ target, parent string }
type test struct{ left, op, right string }
type rule struct {
	effect, id, action, kind string
	tests                    []test
}
type Engine struct {
	edges   map[key][]string
	derives map[key][]derivation
	rules   []rule
}

func atom(s string) bool {
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return s != ""
}
func entity(s string) bool { k, id, _ := strings.Cut(s, ":"); return atom(k) && atom(id) }
func field(s string) bool {
	k, n, _ := strings.Cut(s, ".")
	return s == "principal" || s == "resource" || (k == "principal" || k == "resource" || k == "context") && atom(n)
}
func scope(s string) bool { return s == "*" || atom(s) }
func words(line string) []string {
	w := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' || r == '\r' })
	if len(w) > 0 && strings.HasPrefix(w[0], "//") {
		return nil
	}
	return w
}
func parseTests(w []string) ([]test, bool) {
	var out []test
	join := "when"
	for len(w) > 0 {
		if len(w) < 3 || w[0] != join {
			return nil, false
		}
		join = "and"
		if w[1] == "rel" && atom(w[2]) {
			out = append(out, test{"", "rel", w[2]})
			w = w[3:]
		} else if len(w) >= 4 && field(w[1]) && (w[2] == "==" || w[2] == "!=") && (field(w[3]) || atom(w[3]) || entity(w[3])) {
			out = append(out, test{w[1], w[2], w[3]})
			w = w[4:]
		} else {
			return nil, false
		}
	}
	return out, true
}

// Compile validates all policy and tuple lines before returning an engine.
func Compile(policy, tuples string) (*Engine, error) {
	e := &Engine{edges: make(map[key][]string), derives: make(map[key][]derivation)}
	ids := map[string]bool{}
	for i, l := range strings.Split(policy, "\n") {
		w := words(l)
		if len(w) == 0 {
			continue
		}
		err := fmt.Errorf("invalid policy line %d", i+1)
		if w[0] == "derive" {
			if len(w) != 4 && !(len(w) == 6 && w[4] == "from") {
				return nil, err
			}
			for _, v := range w {
				if !atom(v) {
					return nil, err
				}
			}
			d := derivation{target: w[3]}
			if len(w) == 6 {
				d.parent = w[5]
			}
			k := key{w[1], w[2]}
			e.derives[k] = append(e.derives[k], d)
			continue
		}
		if len(w) < 4 || (w[0] != "permit" && w[0] != "forbid") || !atom(w[1]) || ids[w[1]] || !scope(w[2]) || !scope(w[3]) {
			return nil, err
		}
		ids[w[1]] = true
		ts, ok := parseTests(w[4:])
		if !ok {
			return nil, err
		}
		e.rules = append(e.rules, rule{w[0], w[1], w[2], w[3], ts})
	}
	for i, l := range strings.Split(tuples, "\n") {
		w := words(l)
		if len(w) == 0 {
			continue
		}
		s, r, set := strings.Cut(w[0], "#")
		if len(w) != 3 || !entity(s) || set && !atom(r) || !atom(w[1]) || !entity(w[2]) {
			return nil, fmt.Errorf("invalid tuple line %d", i+1)
		}
		k := key{w[2], w[1]}
		e.edges[k] = append(e.edges[k], w[0])
	}
	return e, nil
}

func (e *Engine) related(p, rel, obj string) bool {
	pending := []key{{obj, rel}}
	seen := map[key]bool{}
	for len(pending) > 0 {
		k := pending[0]
		pending = pending[1:]
		if seen[k] {
			continue
		}
		seen[k] = true
		for _, s := range e.edges[k] {
			if s == p {
				return true
			}
			if o, r, set := strings.Cut(s, "#"); set {
				pending = append(pending, key{o, r})
			}
		}
		kind, _, _ := strings.Cut(k.object, ":")
		for _, d := range e.derives[key{kind, k.relation}] {
			if d.parent == "" {
				pending = append(pending, key{k.object, d.target})
				continue
			}
			for _, o := range e.edges[key{k.object, d.parent}] {
				if !strings.Contains(o, "#") {
					pending = append(pending, key{o, d.target})
				}
			}
		}
	}
	return false
}

// Check denies on invalid input or missing attributes in any scoped rule.
func (e *Engine) Check(principal, action, resource string, attrs map[string]string) Decision {
	var d Decision
	if !entity(principal) || !entity(resource) || !atom(action) {
		return Decision{Error: "invalid request"}
	}
	kind, _, _ := strings.Cut(resource, ":")
	value := func(s string) (string, bool) {
		switch s {
		case "principal":
			return principal, true
		case "resource":
			return resource, true
		}
		if !strings.Contains(s, ".") {
			return s, true
		}
		v, ok := attrs[s]
		return v, ok
	}
	cache := map[string]bool{}
	for _, r := range e.rules {
		if r.action != "*" && r.action != action || r.kind != "*" && r.kind != kind {
			continue
		}
		matched := true
		for _, t := range r.tests {
			if t.op == "rel" {
				v, ok := cache[t.right]
				if !ok {
					v = e.related(principal, t.right, resource)
					cache[t.right] = v
				}
				matched = matched && v
			} else {
				left, lok := value(t.left)
				right, rok := value(t.right)
				if !lok || !rok {
					d.Error = "missing attribute"
					matched = false
				} else {
					matched = matched && (left == right) == (t.op == "==")
				}
			}
		}
		if matched {
			if r.effect == "permit" {
				d.Permits = append(d.Permits, r.id)
			} else {
				d.Forbids = append(d.Forbids, r.id)
			}
		}
	}
	d.Allowed = d.Error == "" && len(d.Permits) > 0 && len(d.Forbids) == 0
	return d
}
