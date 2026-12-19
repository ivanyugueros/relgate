package relgate

import (
	"fmt"
	"strconv"
	"strings"
)

// All pairs share one tuple graph, with only the scoped rules and field types
// selected at request time. Policy caches never contain request data.
type blockPlan struct {
	model    schema
	decimals map[string]bool
	rules    []rule
	index    map[key][]int
}

// Scale without a floating-point intermediate. Parse the sign together with
// the digits so the minimum signed 64-bit value remains representable.
func millionths(v string) (string, bool) {
	sign := ""
	if strings.HasPrefix(v, "-") {
		sign = "-"
		v = v[1:]
	}
	whole, frac, dot := strings.Cut(v, ".")
	if whole == "" || len(whole) > 13 || len(whole) > 1 && whole[0] == '0' || dot && (len(frac) < 1 || len(frac) > 6) {
		return "", false
	}
	for _, c := range whole + frac {
		if c < '0' || c > '9' {
			return "", false
		}
	}
	n, err := strconv.ParseInt(sign+whole+frac+strings.Repeat("0", 6-len(frac)), 10, 64)
	return strconv.FormatInt(n, 10), err == nil
}

func (b *blockPlan) attributes(attrs map[string]string) (map[string]string, bool) {
	if len(b.decimals) == 0 {
		return attrs, true
	}
	out := make(map[string]string, len(attrs))
	for k, v := range attrs {
		if b.decimals[k] {
			var ok bool
			v, ok = millionths(v)
			if !ok {
				return nil, false
			}
		}
		out[k] = v
	}
	return out, true
}

func (p *blockParser) graphModel() (schema, map[key][]derivation) {
	s := schema{principal: "_", relations: map[key]map[string]bool{}}
	derives := map[key][]derivation{}
	for _, w := range p.graph {
		if w[0] == "derive" {
			continue
		}
		if !s.declare(w) {
			p.fail("duplicate or invalid relation %s.%s", w[1], w[2])
		}
		for _, sub := range w[3:] {
			typ, _, _ := strings.Cut(sub, "#")
			if p.entities[typ] == nil {
				p.fail("unknown subject type %s", typ)
			}
		}
	}
	for _, w := range p.graph {
		if w[0] != "derive" {
			continue
		}
		k := key{w[1], w[2]}
		d := derivation{target: w[3]}
		if len(w) == 6 {
			d.parent = w[5]
		}
		if !s.derive(k, d) {
			p.fail("invalid derivation for %s.%s", w[1], w[2])
		}
		derives[k] = append(derives[k], d)
	}
	if !s.validGraph(derives) {
		p.fail("unresolved userset or computed relation")
	}
	for k := range p.plans {
		typ := kind(k.object)
		if s.relations[key{typ, k.relation}] == nil || len(p.entities[typ].actions) == 0 {
			p.fail("invalid preparation %s.%s", k.object, k.relation)
		}
	}
	return s, derives
}

func (p *blockParser) roleRules() ([]blockRule, map[string]map[string]bool) {
	parents := map[string]string{}
	descendants := map[string]map[string]bool{}
	for _, r := range p.roles {
		if _, ok := parents[r.name]; ok {
			p.fail("duplicate role %s", r.name)
		}
		parents[r.name] = r.parent
	}
	for _, r := range p.roles {
		seen := map[string]bool{}
		for n := r.name; n != ""; n = parents[n] {
			if _, ok := parents[n]; !ok || seen[n] {
				p.fail("unknown or cyclic role %s", n)
			}
			seen[n] = true
			if descendants[n] == nil {
				descendants[n] = map[string]bool{}
			}
			descendants[n][r.name] = true
		}
	}
	var rules []blockRule
	for _, r := range p.roles {
		for _, k := range r.grants {
			id := "role_" + r.name + "_" + k.object + "_" + k.relation
			t := test{op: "role", right: r.name}
			rules = append(rules, blockRule{principal: "*", rule: rule{"permit", id, k.relation, k.object, []test{t}}})
		}
	}
	return rules, descendants
}

func (p *blockParser) compilePlan(s schema, principal, resource *blockEntity, roles bool, rules []blockRule, matched map[string]bool) *blockPlan {
	s.principal = principal.name
	s.resource = resource.name
	s.tenant = p.tenant
	s.fields = map[string]string{}
	s.actions = map[string]bool{}
	for _, a := range resource.actions {
		s.actions[a] = true
	}
	b := &blockPlan{decimals: map[string]bool{}, index: map[key][]int{}}
	for prefix, fields := range map[string]map[string]string{"principal": principal.fields, "resource": resource.fields, "context": p.context} {
		for name, typ := range fields {
			path := prefix + "." + name
			if typ == "decimal" {
				b.decimals[path] = true
				typ = "int"
			}
			s.fields[path] = typ
		}
	}
	b.model = s
	for _, src := range rules {
		roleGrant := strings.HasPrefix(src.id, "role_")
		if (src.principal != "*" && src.principal != principal.name) ||
			(src.kind != "*" && src.kind != resource.name) ||
			(src.action != "*" && !s.actions[src.action]) ||
			(roleGrant && !roles) {
			continue
		}
		matched[src.id] = true
		r := src.rule
		r.tests = append([]test(nil), src.tests...)
		for i, t := range r.tests {
			if t.op == "or" || t.op == "rel" || t.op == "role" {
				continue
			}
			if t.op == "bare" {
				if s.typ(t.left) != "bool" {
					p.fail("line %d: %s requires a Boolean", src.line, t.left)
				}
				r.tests[i].op = "=="
			}
			if field(t.right) && b.decimals[t.left] != b.decimals[t.right] {
				p.fail("line %d: incompatible Decimal comparison", src.line)
			}
			if b.decimals[t.left] && !field(t.right) {
				v, ok := millionths(t.right)
				if !ok || t.op == "in" || t.op == "notin" {
					p.fail("line %d: invalid Decimal operand", src.line)
				}
				r.tests[i].right = v
			} else if !field(t.right) && strings.Contains(t.right, ".") {
				p.fail("line %d: invalid operand %s", src.line, t.right)
			}
		}
		if !roleGrant && !s.validate(r) {
			p.fail("line %d: invalid condition in %s for %s and %s", src.line, r.id, s.principal, s.resource)
		}
		k := key{r.action, r.kind}
		b.index[k] = append(b.index[k], len(b.rules))
		b.rules = append(b.rules, r)
	}
	return b
}

func compileBlocks(src string) (out *Policy, err error) {
	tokens, err := lexBlocks(src)
	if err != nil {
		return nil, err
	}
	if len(tokens) == 0 {
		return nil, fmt.Errorf("empty schema")
	}
	defer func() {
		if v := recover(); v != nil {
			if problem, ok := v.(syntaxError); ok {
				out = nil
				err = problem.error
			} else {
				panic(v)
			}
		}
	}()
	p := blockParser{tokens: tokens, entities: map[string]*blockEntity{}, plans: map[key]int{}}
	p.parse()
	graph, derives := p.graphModel()
	var rules []blockRule
	for _, r := range p.resources {
		for _, a := range r.permissions {
			rules = append(rules, blockRule{principal: "*", rule: rule{"permit", "perm_" + r.name + "_" + a, a, r.name, []test{{op: "rel", right: a}}}})
		}
	}
	grants, descendants := p.roleRules()
	rules = append(rules, grants...)
	rules = append(rules, p.rules...)
	matched := map[string]bool{}
	for _, r := range rules {
		if _, ok := matched[r.id]; ok {
			p.fail("duplicate policy %s", r.id)
		}
		matched[r.id] = false
	}
	explicitRole := false
	for _, e := range p.principals {
		if t := e.fields["role"]; t != "" && len(p.roles) > 0 {
			if t != "string" {
				p.fail("role field must be String")
			}
			explicitRole = true
		}
	}
	e := policyData{roleMembers: descendants, model: graph, derives: derives, plans: p.plans, limit: p.limit, blocks: map[key]*blockPlan{}}
	for _, pr := range p.principals {
		roles := len(p.roles) > 0 && (!explicitRole || pr.fields["role"] == "string")
		for _, res := range p.resources {
			if len(res.actions) == 0 {
				continue
			}
			if len(e.blocks) >= 256 {
				p.fail("too many entity pairs")
			}
			e.blocks[key{pr.name, res.name}] = p.compilePlan(graph, pr, res, roles, rules, matched)
		}
	}
	if len(e.blocks) == 0 {
		p.fail("expected principal and resource with actions")
	}
	for _, r := range rules {
		if !matched[r.id] {
			p.fail("unknown policy scope for %s", r.id)
		}
	}
	return &Policy{data: e}, nil
}
