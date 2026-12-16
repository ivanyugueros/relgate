package relgate

import (
	"fmt"
	"regexp"
	"strings"
)

var modelType = regexp.MustCompile(`^type ([a-zA-Z_][a-zA-Z0-9_]*)$`)
var definition = regexp.MustCompile(`^define ([a-zA-Z_][a-zA-Z0-9_]*) *: *(.+)$`)
var modelName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// ImportModel converts one principal/object projection of a validated OpenFGA
// 1.1 model. Each relation of the selected object becomes a check action.
// Intersections and differences of named relations may be terminal actions.
func ImportModel(source, principal, resource string) (string, error) {
	var lines []string
	for _, line := range strings.Split(source, "\n") {
		if s := strings.Join(strings.Fields(line), " "); s != "" {
			lines = append(lines, s)
		}
	}
	if len(lines) < 3 || lines[0] != "model" || lines[1] != "schema 1.1" {
		return "", fmt.Errorf("expected OpenFGA schema 1.1")
	}
	types := map[string]bool{}
	required := map[string]bool{}
	var decl, derive, rules strings.Builder
	var actions []string
	terminals := map[string]bool{}
	var typ string
	section := false
	for i, line := range lines[2:] {
		if m := modelType.FindStringSubmatch(line); m != nil {
			typ = m[1]
			if types[typ] {
				return "", fmt.Errorf("duplicate type %s", typ)
			}
			types[typ] = true
			section = false
			continue
		}
		if line == "relations" && typ != "" && !section {
			section = true
			continue
		}
		m := definition.FindStringSubmatch(line)
		if !section || m == nil {
			return "", fmt.Errorf("unsupported OpenFGA declaration %q at statement %d", line, i+3)
		}
		name := m[1]
		if typ == resource {
			actions = append(actions, name)
			if strings.Contains(m[2], " and ") || strings.Contains(m[2], " but not ") {
				// Terminal actions can be lowered to scoped rules. No declared relation
				// remains for direct writes or other rewrites to reference.
				fail := func() (string, error) { return "", fmt.Errorf("unsupported terminal expression at statement %d", i+3) }
				if terminals[name] || strings.Contains(m[2], " or ") {
					return fail()
				}
				terminals[name] = true
				base, excluded, difference := strings.Cut(m[2], " but not ")
				seen := map[string]bool{}
				var checks []string
				for _, v := range strings.Split(base, " and ") {
					if !modelName.MatchString(v) || seen[v] {
						return fail()
					}
					seen[v] = true
					checks = append(checks, "rel "+v)
				}
				fmt.Fprintf(&rules, "permit check_%s %s %s when %s\n", name, name, typ, strings.Join(checks, " and "))
				if difference {
					if !modelName.MatchString(excluded) || len(checks) != 1 {
						return fail()
					}
					fmt.Fprintf(&rules, "forbid exclude_%s %s %s when rel %s\n", name, name, typ, excluded)
				}
				continue
			}
			fmt.Fprintf(&rules, "permit check_%s %s %s when rel %s\n", name, name, typ, name)
		}
		direct := false
		for _, term := range strings.Split(m[2], " or ") {
			if strings.HasPrefix(term, "[") && strings.HasSuffix(term, "]") && !direct {
				direct = true
				subjects := strings.Split(term[1:len(term)-1], ",")
				for i, v := range subjects {
					v = strings.TrimSpace(v)
					t, r, set := strings.Cut(v, "#")
					if !modelName.MatchString(t) || set && !modelName.MatchString(r) {
						return "", fmt.Errorf("unsupported subject %q", v)
					}
					required[t] = true
					subjects[i] = v
				}
				fmt.Fprintf(&decl, "relation %s %s %s\n", typ, name, strings.Join(subjects, " "))
				continue
			}
			parts := strings.Split(term, " from ")
			if len(parts) > 2 || !modelName.MatchString(parts[0]) || len(parts) == 2 && !modelName.MatchString(parts[1]) {
				return "", fmt.Errorf("unsupported rewrite %q", term)
			}
			fmt.Fprintf(&derive, "derive %s %s %s\n", typ, name, term)
		}
		if !direct {
			fmt.Fprintf(&decl, "computed %s %s\n", typ, name)
		}
	}
	if !types[principal] || !types[resource] || len(actions) == 0 {
		return "", fmt.Errorf("unknown or empty model projection")
	}
	for t := range required {
		if !types[t] {
			return "", fmt.Errorf("unknown subject type %s", t)
		}
	}
	used := map[string]bool{}
	for _, a := range actions {
		if used[a] {
			return "", fmt.Errorf("duplicate action %s", a)
		}
		used[a] = true
	}
	out := fmt.Sprintf("schema %s %s %s\n", principal, resource, strings.Join(actions, " ")) + decl.String() + derive.String() + rules.String()
	if _, err := Compile(out, ""); err != nil {
		return "", err
	}
	return out, nil
}
