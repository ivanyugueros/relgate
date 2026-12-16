package relgate

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// CedarProjection defines the trusted type and hierarchy inputs for one snapshot.
// Parents are child-parent edges in tuple format. Bindings use Relgate entity IDs.
type CedarProjection struct {
	Schema, Parents, Principal, Resource string
}

var cedarTypedScope = regexp.MustCompile(`^(permit|forbid)\s*\(\s*principal([^,]*),\s*action(?:\s*==\s*Action::"([A-Za-z0-9_-]+)")?\s*,\s*resource([^)]*)\)\s*(?:(when|unless)\s*\{([^{}]+)\}\s*)?;`)
var cedarEntity = regexp.MustCompile(`^(==|in)\s*([A-Za-z_][A-Za-z_0-9]*)::"([A-Za-z_0-9-]+)"$`)
var cedarTest = regexp.MustCompile(`^(principal|resource|context)\.([A-Za-z_][A-Za-z_0-9]*)\s*(==|!=|>=|<=|>|<)\s*("[A-Za-z_0-9-]+"|true|false|-?[0-9]+|(?:principal|resource|context)\.[A-Za-z_][A-Za-z_0-9]*)$`)

func cedarCondition(s string, model schema, negate bool) (string, error) {
	m := cedarTest.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", fmt.Errorf("unsupported comparison %q", s)
	}
	left, op, right := m[1]+"."+m[2], m[3], m[4]
	typ := model.typ(left)
	expected := "int"
	switch {
	case field(right):
		expected = model.typ(right)
	case strings.HasPrefix(right, "\""):
		expected = "string"
		right = strings.Trim(right, "\"")
		if field(right) {
			return "", fmt.Errorf("ambiguous literal")
		}
	case right == "true" || right == "false":
		expected = "bool"
	}
	if typ == "" || typ != expected {
		return "", fmt.Errorf("undeclared or incompatible field %s", left)
	}
	if negate {
		op = map[string]string{"==": "!=", "!=": "==", ">": "<=", ">=": "<", "<": ">=", "<=": ">"}[op]
	}
	return left + " " + op + " " + right, nil
}

func (c CedarProjection) scope(fieldName, typ, raw string, children map[string][]string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.Join(strings.Fields(s), " ") == "is "+typ {
		return "", nil
	}
	if strings.HasPrefix(s, "==") && strings.TrimSpace(s[2:]) == "?"+fieldName {
		v := c.Principal
		if fieldName == "resource" {
			v = c.Resource
		}
		if !entity(v) || kind(v) != typ {
			return "", fmt.Errorf("invalid or unbound %s slot", fieldName)
		}
		return fieldName + " == " + v, nil
	}
	m := cedarEntity.FindStringSubmatch(s)
	if m == nil {
		return "", fmt.Errorf("unsupported %s scope %q", fieldName, s)
	}
	root := m[2] + ":" + m[3]
	if m[1] == "==" {
		if typ != m[2] {
			return "", fmt.Errorf("type outside projection")
		}
		return fieldName + " == " + root, nil
	}
	if children == nil {
		return "", fmt.Errorf("membership requires parent data")
	}
	pending := []string{root}
	seen := map[string]bool{}
	var members []string
	for len(pending) > 0 {
		v := pending[0]
		pending = pending[1:]
		if seen[v] {
			continue
		}
		seen[v] = true
		if kind(v) == typ {
			members = append(members, v)
		}
		pending = append(pending, children[v]...)
	}
	if len(members) == 0 {
		return "", fmt.Errorf("no members in projection for %s", root)
	}
	sort.Strings(members)
	return fieldName + " in " + strings.Join(members, ","), nil
}

// ImportCedarTyped translates validated Cedar policies for a fixed principal,
// resource and action schema. No policy is returned on partial translation.
func ImportCedarTyped(source string, c CedarProjection) (string, error) {
	for i, line := range strings.Split(c.Schema, "\n") {
		w := words(line)
		if len(w) > 0 && w[0] != "schema" && w[0] != "field" {
			return "", fmt.Errorf("expected schema or field at schema line %d", i+1)
		}
	}
	engine, err := Compile(c.Schema, "")
	if err != nil {
		return "", err
	}
	model := engine.model
	if model.principal == "" {
		return "", fmt.Errorf("missing projection schema")
	}
	var children map[string][]string
	if c.Parents != "" {
		children = map[string][]string{}
		for i, line := range strings.Split(c.Parents, "\n") {
			w := words(line)
			if len(w) == 0 {
				continue
			}
			if len(w) != 3 || w[1] != "parent" || !entity(w[0]) || !entity(w[2]) {
				return "", fmt.Errorf("invalid parent line %d", i+1)
			}
			children[w[2]] = append(children[w[2]], w[0])
		}
	}
	var out strings.Builder
	fmt.Fprintln(&out, strings.TrimSpace(c.Schema))
	original := source
	for n := 1; ; n++ {
		source = strings.TrimLeft(source, " \r\n\t")
		if source == "" {
			break
		}
		line := 1 + strings.Count(original[:len(original)-len(source)], "\n")
		m := cedarTypedScope.FindStringSubmatch(source)
		if m == nil {
			return "", fmt.Errorf("unsupported Cedar statement at line %d", line)
		}
		action := m[3]
		if action == "" {
			action = "*"
		} else if !model.actions[action] {
			return "", fmt.Errorf("unknown action at line %d", line)
		}
		var common []string
		for _, arg := range [][3]string{{"principal", model.principal, m[2]}, {"resource", model.resource, m[4]}} {
			expr, err := c.scope(arg[0], arg[1], arg[2], children)
			if err != nil {
				return "", fmt.Errorf("line %d: %w", line, err)
			}
			if expr != "" {
				common = append(common, expr)
			}
		}
		groups := []string{strings.Join(common, " and ")}
		if m[5] != "" {
			groups = nil
			negate := m[5] == "unless"
			// De Morgan swaps the separators as well as inverting each comparison.
			// Mixed operators under unless would need distributive expansion.
			alternatives, requirements := "||", "&&"
			if negate {
				if strings.Contains(m[6], "||") && strings.Contains(m[6], "&&") {
					return "", fmt.Errorf("unsupported mixed operators in unless at line %d", line)
				}
				alternatives, requirements = "&&", "||"
			}
			for _, part := range strings.Split(m[6], alternatives) {
				tests := append([]string{}, common...)
				for _, test := range strings.Split(part, requirements) {
					expr, err := cedarCondition(test, model, negate)
					if err != nil {
						return "", fmt.Errorf("line %d: %w", line, err)
					}
					tests = append(tests, expr)
				}
				groups = append(groups, strings.Join(tests, " and "))
			}
		}
		fmt.Fprintf(&out, "%s cedar_%d %s %s", m[1], n, action, model.resource)
		if expr := strings.Join(groups, " or "); expr != "" {
			out.WriteString(" when " + expr)
		}
		out.WriteByte('\n')
		source = source[len(m[0]):]
	}
	if _, err := Compile(out.String(), ""); err != nil {
		return "", err
	}
	return out.String(), nil
}
