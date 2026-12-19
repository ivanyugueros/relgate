package relgate

import (
	"fmt"
	"strings"
)

// MigrateBlocks lifts one typed line policy into a named schema. The original
// and generated policies must both compile against exactly the same tuples.
// Untyped rules cannot be migrated safely without guessing the entity types.
func MigrateBlocks(policy, tuples string) (string, error) {
	if IsBlockPolicy(policy) {
		return "", fmt.Errorf("already a block policy, use fmt")
	}
	if _, err := Compile(policy, tuples); err != nil {
		return "", err
	}
	var header []string
	var comments, controls, derives, rules []string
	var statements [][]string
	for _, line := range strings.Split(policy, "\n") {
		w := words(line)
		if len(w) == 0 {
			if comment := strings.TrimSpace(line); strings.HasPrefix(comment, "//") {
				comments = append(comments, comment)
			}
			continue
		}
		if w[0] == "schema" {
			header = w
		} else {
			statements = append(statements, w)
		}
	}
	if header == nil {
		return "", fmt.Errorf("migration requires a typed schema with explicit principal, resource and action names")
	}
	principal, resource := header[1], header[2]
	if principal == resource {
		return "", fmt.Errorf("block schemas require distinct principal and resource names")
	}
	var resources []string
	seen := map[string]bool{}
	addResource := func(name string) {
		if !seen[name] && name != principal {
			resources = append(resources, name)
			seen[name] = true
		}
	}
	addResource(resource)
	fields := map[string][]string{}
	relations := map[string][]string{}
	computed := map[string][]string{}
	types := map[string]string{"string": "String", "int": "Integer", "bool": "Boolean", "time": "DateTime"}
	for _, w := range statements {
		switch w[0] {
		case "tenant", "limit", "prepare":
			controls = append(controls, strings.Join(w, " "))
		case "field":
			scope, name, _ := strings.Cut(w[1], ".")
			if name == "__role" {
				return "", fmt.Errorf("cannot migrate reserved field %s", w[1])
			}
			fields[scope] = append(fields[scope], name+": "+types[w[2]])
		case "relation", "computed":
			if w[1] == principal {
				return "", fmt.Errorf("cannot declare relations on principal %s in block syntax", principal)
			}
			addResource(w[1])
			if w[0] == "computed" {
				computed[w[1]] = append(computed[w[1]], w[2])
				continue
			}
			var subjects []string
			for _, subject := range w[3:] {
				name, _, _ := strings.Cut(subject, "#")
				addResource(name)
				subjects = append(subjects, strings.ReplaceAll(subject, "#", "."))
			}
			relations[w[1]] = append(relations[w[1]], w[2]+": "+strings.Join(subjects, " | "))
		case "derive":
			// Keep explicit derivations and ordering. Converting these to
			// permission blocks would introduce implicit grants.
			derives = append(derives, strings.Join(w, " "))
		case "permit", "forbid":
			if strings.HasPrefix(w[1], "role_") || strings.HasPrefix(w[1], "perm_") {
				return "", fmt.Errorf("reserved policy prefix in %s", w[1])
			}
			tests, ok := parseTests(w[4:], true)
			if !ok {
				return "", fmt.Errorf("cannot migrate rule %s", w[1])
			}
			var rule strings.Builder
			fmt.Fprintf(&rule, "policy %s { %s %s to %s on %s", w[1], w[0], principal, w[2], w[3])
			if len(tests) > 0 {
				rule.WriteString(" when {")
				join := " "
				for _, c := range tests {
					if c.op == "or" {
						join = " or "
						continue
					}
					rule.WriteString(join)
					switch c.op {
					case "rel":
						rule.WriteString("principal in resource." + c.right)
					case "in", "notin":
						fmt.Fprintf(&rule, "%s %s [%s]", c.left, c.op, c.right)
					default:
						fmt.Fprintf(&rule, "%s %s %s", c.left, c.op, c.right)
					}
					join = " and "
				}
				rule.WriteString(" }")
			}
			rule.WriteString(" }")
			rules = append(rules, rule.String())
		default:
			return "", fmt.Errorf("unsupported declaration %s", w[0])
		}
	}
	var out strings.Builder
	for _, comment := range comments {
		fmt.Fprintln(&out, comment)
	}
	fmt.Fprintf(&out, "schema Migrated {\nprincipal %s { %s }\n", principal, strings.Join(fields["principal"], " "))
	group := func(name string, items []string) {
		if len(items) > 0 {
			fmt.Fprintf(&out, "%s { %s }\n", name, strings.Join(items, " "))
		}
	}
	for _, name := range resources {
		fmt.Fprintln(&out, "resource", name, "{")
		if name == resource {
			fmt.Fprintln(&out, strings.Join(fields["resource"], " "))
		}
		group("relations", relations[name])
		group("computed", computed[name])
		fmt.Fprintln(&out, "}")
	}
	group("actions "+resource, header[3:])
	group("context", fields["context"])
	fmt.Fprintln(&out, strings.Join(controls, "\n"))
	fmt.Fprintln(&out, strings.Join(derives, "\n"))
	fmt.Fprintln(&out, "}")
	fmt.Fprintln(&out, strings.Join(rules, "\n"))
	result, err := FormatBlocks(out.String())
	if err != nil {
		return "", fmt.Errorf("cannot migrate policy: %w", err)
	}
	if _, err = Compile(result, tuples); err != nil {
		return "", fmt.Errorf("cannot migrate snapshot: %w", err)
	}
	return result, nil
}
