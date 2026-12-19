package relgate

import (
	"fmt"
	"strings"
)

// FormatBlocks formats validated block source, preserving every token and
// comment. It only changes whitespace. Trailing comments stay with their token.
func FormatBlocks(source string) (string, error) {
	if !IsBlockPolicy(source) {
		return "", fmt.Errorf("expected a block policy")
	}
	if _, err := CompilePolicy(source); err != nil {
		return "", err
	}
	tokens, err := lexBlocks(source)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	depth := 0
	at := func(i int) string {
		if i < 0 || i >= len(tokens) {
			return ""
		}
		return tokens[i].text
	}
	// Statement boundaries depend on their enclosing block. In particular
	// "permissions" contains lists in roles and relation paths in resources.
	stack := []string{""}
	pending := 0
	newline := func(n int) {
		if n > pending {
			pending = n
		}
	}
	emit := func(text string, space bool) {
		if pending > 0 {
			if b.Len() > 0 {
				b.WriteString(strings.Repeat("\n", pending))
			}
			b.WriteString(strings.Repeat("    ", depth))
			pending = 0
		} else if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(text)
	}
	schemaNext := -1
	schemaSection := ""
	i := 0
	for line, src := range strings.Split(source, "\n") {
		start := i
		for ; i < len(tokens) && tokens[i].line == line+1; i++ {
			prev, t, next := at(i-1), at(i), at(i+1)
			scope := stack[depth]
			if t == "}" {
				depth--
				stack = stack[:depth+1]
				if prev != "{" {
					newline(1)
				}
				emit("}", false)
				if next != "}" {
					newline(2)
				}
				if depth == 1 && stack[1] == "schema" {
					schemaNext = i + 1
				}
				continue
			}
			if prev == "{" {
				newline(1)
			}
			if t == "{" {
				section := prev
				switch scope {
				case "":
					section = at(i - 2)
				case "schema":
					section = schemaSection
				}
				emit(t, true)
				depth++
				stack = append(stack, section)
				if section == "schema" {
					schemaNext = i + 1
				}
				continue
			}
			switch scope {
			case "schema":
				if i == schemaNext {
					newline(1)
					switch t {
					case "limit", "tenant":
						schemaNext = i + 2
					case "prepare":
						schemaNext = i + 6
					case "derive":
						schemaNext = i + 4
						if at(i+4) == "from" {
							schemaNext += 2
						}
					default:
						schemaSection = t
						schemaNext = -1
					}
				}
			case "actions", "computed":
				newline(1)
			case "principal", "resource", "context", "relations", "permissions", "role", "policy":
				if next == ":" {
					newline(1)
				}
				if next == "{" && prev != "{" {
					newline(2)
				}
			case "when":
				if (t == "and" || t == "or") && prev != "." && prev != ":" && next != "}" &&
					prev != "==" && prev != "!=" && prev != "<" && prev != ">" && prev != "<=" && prev != ">=" {
					newline(1)
				}
			}
			tight := t == "." || prev == "." || t == ":" || t == "," || t == "]" || prev == "[" ||
				(prev == ":" && (scope == "schema" || scope == "when"))
			emit(t, !tight)
		}
		if _, comment, ok := strings.Cut(src, "//"); ok {
			// A comment ending a block belongs on the same line as the
			// closing brace. Carry the blank line over to the next block.
			trailing := i > start
			after := 1
			if trailing {
				after = pending
				pending = 0
			} else {
				newline(1)
			}
			emit("//"+strings.TrimRight(comment, " \t\r"), trailing)
			newline(1)
			newline(after)
		}
	}
	out := b.String() + "\n"
	if _, err := CompilePolicy(out); err != nil {
		return "", fmt.Errorf("formatted policy failed validation: %w", err)
	}
	return out, nil
}

// LintPolicy validates policy text and flags broad grants that may merit
// review. Warnings are advisory and never change the compiled behavior.
func LintPolicy(source string) ([]string, error) {
	if _, err := CompilePolicy(source); err != nil {
		return nil, err
	}
	var warnings []string
	if !IsBlockPolicy(source) {
		typed := false
		for i, line := range strings.Split(source, "\n") {
			w := words(line)
			if len(w) == 0 {
				continue
			}
			if w[0] == "schema" {
				typed = true
			}
			if len(w) == 4 && w[0] == "permit" && (w[2] == "*" || w[3] == "*") {
				warnings = append(warnings, fmt.Sprintf("line %d: %s grants unconditional wildcard access", i+1, w[1]))
			}
		}
		if !typed {
			warnings = append(warnings, "untyped policy has no schema checks")
		}
		return warnings, nil
	}
	tokens, err := lexBlocks(source)
	if err != nil {
		return nil, err
	}
	depth := 0
	for i, t := range tokens {
		// A validated unconditional policy has exactly the ten tokens
		// policy ID { permit PRINCIPAL to ACTION on RESOURCE }.
		if depth == 0 && t.text == "policy" && i+9 < len(tokens) {
			w := tokens[i:]
			if w[3].text == "permit" && w[9].text == "}" && (w[4].text == "*" || w[6].text == "*" || w[8].text == "*") {
				warnings = append(warnings, fmt.Sprintf("line %d: %s grants unconditional wildcard access", t.line, w[1].text))
			}
		}
		switch t.text {
		case "{":
			depth++
		case "}":
			depth--
		}
	}
	return warnings, nil
}
