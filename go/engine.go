// Package relgate evaluates policies against an immutable tuple snapshot.
package relgate

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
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

// Policy contains immutable rules, declarations and lookup plans, without any grants.
type Policy struct{ data policyData }

type policyData struct {
	roleMembers map[string]map[string]bool
	blocks      map[key]*blockPlan
	derives     map[key][]derivation
	rules       []rule
	index       map[key][]int
	model       schema
	limit       int
	plans       map[key]int
}

// Engine binds an immutable compiled policy to one relationship snapshot.
type Engine struct {
	policyData
	edges      edgeTable
	prepared   map[key]*closure
	dependents map[key][]key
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
func parseTests(w []string, typed bool) ([]test, bool) {
	var out []test
	join := "when"
	for len(w) > 0 {
		if typed && join == "and" && w[0] == "or" {
			out = append(out, test{op: "or"})
		} else if w[0] != join {
			return nil, false
		}
		if len(w) < 3 {
			return nil, false
		}
		join = "and"
		if w[1] == "rel" && atom(w[2]) {
			out = append(out, test{"", "rel", w[2]})
			w = w[3:]
		} else if len(w) >= 4 && field(w[1]) && (w[2] == "==" || w[2] == "!=" || typed && w[2] != "rel" && w[2] != "or") && (field(w[3]) || atom(w[3]) || entity(w[3]) || typed && (w[2] == "in" || w[2] == "notin")) {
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
	p, err := CompilePolicy(policy)
	if err != nil {
		return nil, err
	}
	return p.Bind(tuples)
}

// CompilePolicy validates and indexes trusted text once for repeated data bindings.
func CompilePolicy(policy string) (*Policy, error) {
	if IsBlockPolicy(policy) {
		return compileBlocks(policy)
	}
	e := policyData{index: map[key][]int{}, derives: make(map[key][]derivation)}
	ids := map[string]bool{}
	body := false
	for i, l := range strings.Split(policy, "\n") {
		w := words(l)
		if len(w) == 0 {
			continue
		}
		err := fmt.Errorf("invalid policy line %d", i+1)
		if !body {
			switch w[0] {
			case "prepare":
				if len(w) != 4 || !entity(w[1]) || !atom(w[2]) {
					return nil, err
				}
				n, x := strconv.Atoi(w[3])
				k := key{w[1], w[2]}
				if x != nil || n < 1 || n > 1000000 || strconv.Itoa(n) != w[3] || e.plans[k] != 0 {
					return nil, err
				}
				if e.plans == nil {
					e.plans = map[key]int{}
				}
				e.plans[k] = n
				continue
			case "schema":
				if !e.model.header(w) {
					return nil, err
				}
				continue
			case "field", "tenant", "relation", "computed":
				if !e.model.declare(w) {
					return nil, err
				}
				continue
			case "limit":
				if len(w) != 2 || e.limit != 0 {
					return nil, err
				}
				n, x := strconv.Atoi(w[1])
				if x != nil || n < 1 || n > 1000000000 || strconv.Itoa(n) != w[1] {
					return nil, err
				}
				e.limit = n
				continue
			}
		}
		body = true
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
			if !e.model.derive(k, d) {
				return nil, err
			}
			e.derives[k] = append(e.derives[k], d)
			continue
		}
		if len(w) < 4 || (w[0] != "permit" && w[0] != "forbid") || !atom(w[1]) || ids[w[1]] || !scope(w[2]) || !scope(w[3]) {
			return nil, err
		}
		ids[w[1]] = true
		ts, ok := parseTests(w[4:], e.model.principal != "")
		if !ok {
			return nil, err
		}
		r := rule{w[0], w[1], w[2], w[3], ts}
		if !e.model.validate(r) {
			return nil, err
		}
		k := key{r.action, r.kind}
		e.index[k] = append(e.index[k], len(e.rules))
		e.rules = append(e.rules, r)
	}
	if !e.model.validGraph(e.derives) {
		return nil, fmt.Errorf("invalid schema")
	}
	for k := range e.plans {
		if e.model.principal != "" && (kind(k.object) != e.model.resource || e.model.relations[key{e.model.resource, k.relation}] == nil) {
			return nil, fmt.Errorf("invalid preparation")
		}
	}
	return &Policy{data: e}, nil
}

// Bind validates a fresh tuple set. Prepared lookups belong only to this snapshot.
func (p *Policy) Bind(tuples string) (*Engine, error) {
	e := &Engine{policyData: p.data, edges: newEdges()}
	err := e.eachTuple(tuples, func(k key, subject string) { bucket := e.edges.bucket(k); bucket[k] = append(bucket[k], subject) })
	if err != nil {
		return nil, err
	}
	e.prepare(nil)
	return e, nil
}

func (e *Engine) eachTuple(tuples string, apply func(key, string)) error {
	for i := 1; tuples != ""; i++ {
		line, rest, _ := strings.Cut(tuples, "\n")
		tuples = rest
		w := words(line)
		if len(w) == 0 {
			continue
		}
		s, r, set := strings.Cut(w[0], "#")
		if len(w) != 3 || !entity(s) || set && !atom(r) || !atom(w[1]) || !entity(w[2]) || !e.model.tuple(w) {
			return fmt.Errorf("invalid tuple line %d", i)
		}
		apply(key{w[2], w[1]}, w[0])
	}
	return nil
}

// Reuse visited sets for deep walks, dropping large buffers after a request.
var visitedPool = sync.Pool{New: func() any { return make(map[key]bool) }}

type budget int

func (b *budget) spend() bool {
	if *b == -1 {
		return true
	}
	if *b <= 0 {
		return false
	}
	*b--
	return true
}

// Retain the cost of the first matching edge so preparation never bypasses limit.
type closure struct {
	deps  map[key]bool
	first map[string]budget
	miss  budget
}

// dirty is nil on initial compilation. The previous snapshot's maps and
// slices must remain immutable through failed publications and retries.
func (e *Engine) prepare(dirty map[key]bool) {
	if len(e.plans) == 0 || dirty != nil && len(dirty) == 0 {
		return
	}
	table := make(map[key]*closure, len(e.plans))
	reverse := make(map[key][]key)
	for root, c := range e.prepared {
		if !dirty[root] {
			table[root] = c
		}
	}
	for dep, roots := range e.dependents {
		for _, root := range roots {
			if !dirty[root] {
				reverse[dep] = append(reverse[dep], root)
			}
		}
	}
	for k, n := range e.plans {
		if dirty != nil && !dirty[k] {
			continue
		}
		b := budget(n)
		c := &closure{deps: map[key]bool{}, first: map[string]budget{}, miss: b}
		e.walk("", k.relation, k.object, &b, c)
		// Keep the visited prefix even on fallback, so a later shrink can retry.
		for dep := range c.deps {
			reverse[dep] = append(reverse[dep], k)
		}
		c.deps = nil
		if b >= 0 {
			c.miss -= b
			table[k] = c
		}
	}
	e.prepared, e.dependents = table, reverse
}

func (e *Engine) related(p, rel, obj string, b *budget) bool {
	if c, ok := e.prepared[key{obj, rel}]; ok {
		cost, found := c.first[p]
		if !found {
			cost = c.miss
		}
		if *b >= 0 {
			if *b < cost {
				*b = -2
				return false
			}
			*b -= cost
		}
		return found
	}
	return e.walk(p, rel, obj, b, nil)
}

func (e *Engine) walk(p, rel, obj string, b *budget, collect *closure) bool {
	pending := []key{{obj, rel}}
	seen := visitedPool.Get().(map[key]bool)
	defer func() {
		if len(seen) <= 256 {
			for k := range seen {
				delete(seen, k)
			}
			visitedPool.Put(seen)
		}
	}()
	for len(pending) > 0 {
		k := pending[0]
		if len(pending) == 1 {
			pending = pending[:0]
		} else {
			pending = pending[1:]
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		if collect != nil {
			collect.deps[k] = true
		}
		for _, s := range e.edges.get(k) {
			if !b.spend() {
				*b = -2
				return false
			}
			if s == p {
				return true
			}
			if o, r, set := strings.Cut(s, "#"); set {
				pending = append(pending, key{o, r})
			} else if collect != nil && collect.first[s] == 0 {
				collect.first[s] = collect.miss - *b
			}
		}
		kind, _, _ := strings.Cut(k.object, ":")
		for _, d := range e.derives[key{kind, k.relation}] {
			if !b.spend() {
				*b = -2
				return false
			}
			if d.parent == "" {
				pending = append(pending, key{k.object, d.target})
				continue
			}
			parent := key{k.object, d.parent}
			if collect != nil {
				collect.deps[parent] = true
			}
			for _, o := range e.edges.get(parent) {
				if !b.spend() {
					*b = -2
					return false
				}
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
	return e.evaluate(principal, action, resource, attrs, nil)
}

// Explanation includes the scoped rules in source order without copying request values.
type Explanation struct {
	Decision
	Rules []RuleResult
}
type RuleResult struct {
	ID, Effect string
	Matched    bool
	Conditions []bool
}

func (e *Engine) Explain(principal, action, resource string, attrs map[string]string) Explanation {
	var exp Explanation
	exp.Decision = e.evaluate(principal, action, resource, attrs, &exp.Rules)
	return exp
}

func (e *Engine) evaluate(principal, action, resource string, attrs map[string]string, trace *[]RuleResult) Decision {
	var d Decision
	if !entity(principal) || !entity(resource) || !atom(action) {
		return Decision{Error: "invalid request"}
	}
	model, index, rules := &e.model, e.index, e.rules
	var plan *blockPlan
	if e.blocks != nil {
		plan = e.blocks[key{kind(principal), kind(resource)}]
		if plan == nil {
			return Decision{Error: "invalid request"}
		}
		model, index, rules = &plan.model, plan.index, plan.rules
	}
	if err := model.requestScope(principal, action, resource, attrs); err != "" {
		return Decision{Error: err}
	}
	if plan != nil {
		var ok bool
		attrs, ok = plan.attributes(attrs)
		if !ok {
			return Decision{Error: "invalid attribute"}
		}
	}
	if err := model.validateAttrs(attrs); err != "" {
		return Decision{Error: err}
	}
	kind, _, _ := strings.Cut(resource, ":")
	b := budget(e.limit)
	if b == 0 {
		b = -1
	}
	exhausted := Decision{Error: "evaluation limit"}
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
	var candidates []int
	for _, k := range []key{{action, kind}, {action, "*"}, {"*", kind}, {"*", "*"}} {
		bucket := index[k]
		if e.limit > 0 && len(bucket) > e.limit-len(candidates) {
			return exhausted
		}
		candidates = append(candidates, bucket...)
	}
	sort.Ints(candidates)
	for _, idx := range candidates {
		if !b.spend() {
			return exhausted
		}
		r := rules[idx]
		var result RuleResult
		if trace != nil {
			result.ID = r.id
			result.Effect = r.effect
		}
		any := false
		matched := true
		for _, t := range r.tests {
			if !b.spend() {
				return exhausted
			}
			if t.op == "or" {
				any = any || matched
				matched = true
				continue
			}
			pass := false
			if t.op == "role" {
				pass = e.roleMembers[t.right][attrs["principal.role"]]
			} else if t.op == "rel" {
				v, ok := cache[t.right]
				if !ok {
					v = e.related(principal, t.right, resource, &b)
					if b == -2 {
						return exhausted
					}
					cache[t.right] = v
				}
				pass = v
			} else {
				left, lok := value(t.left)
				right, rok := value(t.right)
				if t.op == "in" || t.op == "notin" {
					right, rok = t.right, true
				}
				if !lok || !rok {
					d.Error = "missing attribute"
					matched = false
				} else {
					pass = compare(left, t.op, right)
				}
			}
			matched = matched && pass
			if trace != nil {
				result.Conditions = append(result.Conditions, pass)
			}
		}
		if trace != nil {
			result.Matched = matched || any
			*trace = append(*trace, result)
		}
		if matched || any {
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
