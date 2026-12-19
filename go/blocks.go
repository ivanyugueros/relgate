package relgate

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type blockToken struct {
	text      string
	line, col int
}

var blockLexeme = regexp.MustCompile(`^(?:[A-Za-z0-9_-]+|==|!=|<=|>=|[][{}.:,*|<>])`)

// IsBlockPolicy distinguishes named schemas from line policies.
func IsBlockPolicy(source string) bool {
	for source != "" {
		line, rest, _ := strings.Cut(source, "\n")
		source = rest
		line, _, _ = strings.Cut(line, "//")
		if strings.TrimSpace(line) != "" {
			return strings.Contains(line, "{") || (strings.HasPrefix(strings.TrimSpace(line), "schema") && strings.Contains(source, "{") && len(strings.Fields(line)) < 4)
		}
	}
	return false
}

func lexBlocks(source string) ([]blockToken, error) {
	var out []blockToken
	for i, line := range strings.Split(source, "\n") {
		line, _, _ = strings.Cut(line, "//")
		for pos := 0; pos < len(line); {
			switch line[pos] {
			case ' ', '\r', '\t':
				pos++
				continue
			}
			word := blockLexeme.FindString(line[pos:])
			if word == "" {
				return nil, fmt.Errorf("%d:%d: unexpected character", i+1, pos+1)
			}
			out = append(out, blockToken{word, i + 1, pos + 1})
			pos += len(word)
		}
	}
	return out, nil
}

type blockEntity struct {
	name                 string
	fields               map[string]string
	actions, permissions []string
}
type blockRole struct {
	name, parent string
	grants       []key
}
type blockRule struct {
	principal string
	rule
	line int
}
type blockParser struct {
	tokens                []blockToken
	at                    int
	principals, resources []*blockEntity
	entities              map[string]*blockEntity
	context               map[string]string
	roles                 []blockRole
	rules                 []blockRule
	graph                 [][]string
	tenant                string
	limit                 int
	plans                 map[key]int
}

// syntaxError unwinds only this parser. compileBlocks turns these into
// diagnostics and propagates any unrelated panic.
type syntaxError struct{ error }

func (p *blockParser) fail(format string, args ...any) {
	index := p.at
	if index == len(p.tokens) {
		index--
	}
	tok := p.tokens[index]
	panic(syntaxError{fmt.Errorf("%d:%d: %s", tok.line, tok.col, fmt.Sprintf(format, args...))})
}

func (p *blockParser) peek() string {
	if p.at == len(p.tokens) {
		return ""
	}
	return p.tokens[p.at].text
}

func (p *blockParser) take(s string) bool {
	if p.peek() != s {
		return false
	}
	p.at++
	return true
}

func (p *blockParser) need(s string) {
	if !p.take(s) {
		p.fail("expected %q, got %q", s, p.peek())
	}
}

func (p *blockParser) name() string {
	s := p.peek()
	if !atom(s) {
		p.fail("expected name, got %q", s)
	}
	p.at++
	return s
}

func (p *blockParser) scope() string {
	if p.take("*") {
		return "*"
	}
	return p.name()
}

func (p *blockParser) number(max int) int {
	s := p.name()
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > max || strconv.Itoa(n) != s {
		p.fail("invalid limit %q", s)
	}
	return n
}

func (p *blockParser) fieldDecl(fields map[string]string) {
	n := p.name()
	p.need(":")
	t := p.name()
	if n == "__role" || fields[n] != "" {
		p.fail("reserved or duplicate field %s", n)
	}
	typ := map[string]string{"String": "string", "Boolean": "bool", "Integer": "int", "Decimal": "decimal", "DateTime": "time"}[t]
	if typ == "" {
		p.fail("unknown type %s", t)
	}
	fields[n] = typ
}

func (p *blockParser) entityDecl(resource bool) {
	n := p.name()
	if p.entities[n] != nil {
		p.fail("duplicate entity %s", n)
	}
	e := &blockEntity{name: n, fields: map[string]string{}}
	p.entities[n] = e
	if resource {
		p.resources = append(p.resources, e)
	} else {
		p.principals = append(p.principals, e)
	}
	sections := map[string]bool{}
	p.need("{")
	for !p.take("}") {
		if !resource || p.at+1 >= len(p.tokens) || p.tokens[p.at+1].text != "{" {
			p.fieldDecl(e.fields)
			continue
		}
		section := p.name()
		if sections[section] {
			p.fail("duplicate section %s", section)
		}
		if section != "relations" && section != "computed" && section != "permissions" {
			p.fail("unknown section %s", section)
		}
		sections[section] = true
		p.need("{")
		for !p.take("}") {
			rel := p.name()
			switch section {
			case "relations":
				p.need(":")
				row := []string{"relation", n, rel}
				for {
					sub := p.name()
					if p.take(".") {
						sub += "#" + p.name()
					}
					row = append(row, sub)
					if !p.take("|") {
						break
					}
				}
				p.graph = append(p.graph, row)
			case "computed", "permissions":
				p.graph = append(p.graph, []string{"computed", n, rel})
				if section == "computed" {
					continue
				}
				e.permissions = append(e.permissions, rel)
				p.need(":")
				for {
					row := []string{"derive", n, rel, p.name()}
					if p.take(".") {
						parent := row[3]
						row[3] = p.name()
						row = append(row, "from", parent)
					}
					p.graph = append(p.graph, row)
					if (p.at+1 < len(p.tokens) && p.tokens[p.at+1].text == ":") || !p.take("or") {
						break
					}
				}
			}
		}
	}
}

func (p *blockParser) list() []string {
	p.need("[")
	var items []string
	for {
		s := p.name()
		if p.take(":") {
			s += ":" + p.name()
		}
		items = append(items, s)
		if !p.take(",") {
			break
		}
	}
	p.need("]")
	return items
}

func (p *blockParser) roleDecl() {
	r := blockRole{name: p.name()}
	p.need("{")
	if p.take("inherits") {
		r.parent = p.name()
	}
	if p.take("permissions") {
		p.need("{")
		for !p.take("}") {
			resource := p.name()
			p.need(":")
			for _, a := range p.list() {
				r.grants = append(r.grants, key{resource, a})
			}
		}
	}
	p.need("}")
	p.roles = append(p.roles, r)
}

func (p *blockParser) operand() string {
	s := p.name()
	if p.take(".") {
		v := p.name()
		if v == "__role" {
			p.fail("reserved field")
		}
		s += "." + v
	} else if p.take(":") {
		s += ":" + p.name()
	}
	return s
}

func (p *blockParser) condition() test {
	left := p.operand()
	if !field(left) {
		p.fail("unknown field %s", left)
	}
	op := p.peek()
	switch op {
	case "in", "notin":
		p.at++
		if left == "principal" && op == "in" && p.take("resource") {
			p.need(".")
			return test{op: "rel", right: p.name()}
		}
		return test{left, op, strings.Join(p.list(), ",")}
	case "==", "!=", "<", ">", "<=", ">=":
		p.at++
		return test{left, op, p.operand()}
	default:
		return test{left, "bare", "true"}
	}
}

func (p *blockParser) policyDecl() {
	r := blockRule{line: p.tokens[p.at-1].line}
	r.id = p.name()
	if strings.HasPrefix(r.id, "perm_") || strings.HasPrefix(r.id, "role_") {
		p.fail("reserved policy prefix")
	}
	p.need("{")
	r.effect = p.name()
	if r.effect != "permit" && r.effect != "forbid" {
		p.fail("expected permit or forbid")
	}
	r.principal = p.scope()
	p.need("to")
	r.action = p.scope()
	p.need("on")
	r.kind = p.scope()
	if p.take("when") {
		p.need("{")
		for {
			r.tests = append(r.tests, p.condition())
			if p.take("}") {
				break
			}
			if p.take("or") {
				r.tests = append(r.tests, test{op: "or"})
			} else {
				p.need("and")
			}
		}
	}
	p.need("}")
	p.rules = append(p.rules, r)
}

func (p *blockParser) parse() {
	p.need("schema")
	p.name()
	p.need("{")
	actions := map[string][]string{}
	for !p.take("}") {
		switch p.name() {
		case "principal":
			p.entityDecl(false)
		case "resource":
			p.entityDecl(true)
		case "actions":
			n := p.name()
			if actions[n] != nil {
				p.fail("duplicate actions for %s", n)
			}
			p.need("{")
			for !p.take("}") {
				actions[n] = append(actions[n], p.name())
			}
			if len(actions[n]) == 0 {
				p.fail("empty actions")
			}
		case "context":
			if p.context != nil {
				p.fail("duplicate context")
			}
			p.context = map[string]string{}
			p.need("{")
			for !p.take("}") {
				p.fieldDecl(p.context)
			}
		case "tenant":
			if p.tenant != "" {
				p.fail("duplicate tenant")
			}
			p.tenant = p.name()
		case "limit":
			if p.limit != 0 {
				p.fail("duplicate limit")
			}
			p.limit = p.number(1000000000)
		case "prepare":
			typ := p.name()
			p.need(":")
			k := key{typ + ":" + p.name(), p.name()}
			if p.plans[k] != 0 {
				p.fail("duplicate preparation")
			}
			p.plans[k] = p.number(1000000)
		case "derive":
			row := []string{"derive", p.name(), p.name(), p.name()}
			if p.take("from") {
				row = append(row, "from", p.name())
			}
			p.graph = append(p.graph, row)
		default:
			p.fail("unknown schema declaration")
		}
	}
	for _, r := range p.resources {
		r.actions = actions[r.name]
		delete(actions, r.name)
		seen := map[string]bool{}
		for _, a := range r.actions {
			if seen[a] {
				p.fail("duplicate action %s", a)
			}
			seen[a] = true
		}
		for _, a := range r.permissions {
			if !seen[a] {
				r.actions = append(r.actions, a)
			}
		}
	}
	if len(actions) > 0 {
		p.fail("actions require a declared resource")
	}
	for p.peek() != "" {
		if p.take("role") {
			p.roleDecl()
		} else {
			p.need("policy")
			p.policyDecl()
		}
	}
}
