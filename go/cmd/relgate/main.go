// Command relgate validates, formats and tests authorization snapshots.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ivanyugueros/relgate/go"
)

func load(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	if path == "-" {
		b, err := io.ReadAll(os.Stdin)
		return string(b), err
	}
	b, err := os.ReadFile(path)
	return string(b), err
}

func parseRequest(args []string) (relgate.Request, error) {
	if len(args) < 3 {
		return relgate.Request{}, fmt.Errorf("expected principal action resource [field=value ...]")
	}
	attrs := map[string]string{}
	for _, pair := range args[3:] {
		k, v, ok := strings.Cut(pair, "=")
		_, dup := attrs[k]
		if !ok || k == "" || dup {
			return relgate.Request{}, fmt.Errorf("invalid or duplicate attribute %q", k)
		}
		attrs[k] = v
	}
	return relgate.Request{Principal: args[0], Action: args[1], Resource: args[2], Attrs: attrs}, nil
}

func parseBatch(source string) ([]relgate.Request, error) {
	if strings.HasPrefix(strings.TrimSpace(source), "[") {
		return jsonRequests(source, true)
	}
	var requests []relgate.Request
	for i, line := range strings.Split(source, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "//") {
			continue
		}
		r, err := parseRequest(fields)
		if err != nil {
			return nil, fmt.Errorf("request line %d: %w", i+1, err)
		}
		requests = append(requests, r)
	}
	return requests, nil
}

func batch(engine *relgate.Engine, source string, out io.Writer) (int, error) {
	requests, err := parseBatch(source)
	if err != nil {
		return 2, err
	}
	if len(requests) == 0 {
		return 2, fmt.Errorf("empty request file")
	}
	results := engine.EvaluateBatch(requests)
	if err := json.NewEncoder(out).Encode(results); err != nil {
		return 2, err
	}
	code := 0
	for _, d := range results {
		if d.Error != "" {
			return 2, nil
		}
		if !d.Allowed {
			code = 1
		}
	}
	return code, nil
}

func translate(args []string) (string, error) {
	if len(args) < 2 {
		return "", fmt.Errorf("expected import command and file")
	}
	in, err := load(args[1])
	if err != nil {
		return "", err
	}
	switch args[0] {
	case "import-model":
		if len(args) != 4 {
			return "", fmt.Errorf("expected model, principal and resource types")
		}
		return relgate.ImportModel(in, args[2], args[3])
	case "import-openfga":
		if len(args) != 2 {
			return "", fmt.Errorf("expected one file")
		}
		return relgate.ImportTuples(in)
	case "import-cedar":
		if len(args) == 2 {
			return relgate.ImportCedar(in)
		}
		f := flag.NewFlagSet("import-cedar", flag.ContinueOnError)
		schema := f.String("schema", "", "projection schema")
		parents := f.String("parents", "", "parent edges")
		var c relgate.CedarProjection
		f.StringVar(&c.Principal, "principal", "", "principal slot")
		f.StringVar(&c.Resource, "resource", "", "resource slot")
		if err := f.Parse(args[2:]); err != nil {
			return "", err
		}
		if f.NArg() != 0 || *schema == "" {
			return "", fmt.Errorf("expected -schema FILE")
		}
		c.Schema, err = load(*schema)
		if err != nil {
			return "", err
		}
		c.Parents, err = load(*parents)
		if err != nil {
			return "", err
		}
		return relgate.ImportCedarTyped(in, c)
	}
	return "", fmt.Errorf("unknown converter")
}

func run(args []string) (int, error) {
	if len(args) == 0 {
		return 2, fmt.Errorf("usage: relgate validate|lint|migrate|check|evaluate|batch|explain|test|fmt|to-json|to-json-v1|to-policy|to-tuples -policy FILE [-tuples FILE] [-json FILE] [args] or relgate import-cedar|import-openfga FILE or relgate import-model FILE PRINCIPAL_TYPE RESOURCE_TYPE")
	}
	cmd := args[0]
	if cmd == "compatibility" || strings.HasPrefix(cmd, "import-") {
		report := cmd == "compatibility"
		if report {
			args = args[1:]
		}
		out, err := translate(args)
		if report {
			diagnostic := ""
			if err != nil {
				diagnostic = err.Error()
			}
			if x := json.NewEncoder(os.Stdout).Encode(map[string]any{"supported": err == nil, "diagnostic": diagnostic}); x != nil {
				return 2, x
			}
			if err != nil {
				return 2, nil
			}
			return 0, nil
		}
		if err != nil {
			return 2, err
		}
		fmt.Print(out)
		return 0, nil
	}
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	policy := f.String("policy", "", "policy file")
	tuples := f.String("tuples", "", "tuple file")
	snapshot := f.String("json", "", "v1, v2 or v3 JSON snapshot")
	if err := f.Parse(args[1:]); err != nil {
		return 2, err
	}
	if (*snapshot == "") == (*policy == "") || *snapshot != "" && *tuples != "" {
		return 2, fmt.Errorf("choose -policy with optional -tuples, or -json")
	}
	p, err := load(*policy)
	if err != nil {
		return 2, err
	}
	var e *relgate.Engine
	if *snapshot != "" {
		doc, x := load(*snapshot)
		if x != nil {
			return 2, x
		}
		if cmd == "to-policy" || cmd == "to-tuples" {
			if f.NArg() != 0 {
				return 2, fmt.Errorf("unexpected arguments")
			}
			policy, tuples, x := relgate.SnapshotText(doc)
			if x != nil {
				return 2, x
			}
			if cmd == "to-policy" {
				if relgate.IsBlockPolicy(policy) {
					policy, x = relgate.FormatBlocks(policy)
					if x != nil {
						return 2, x
					}
				}
				fmt.Print(policy)
			} else {
				fmt.Print(tuples)
			}
			return 0, nil
		}
		e, err = relgate.CompileJSON(doc)
	} else {
		t, x := load(*tuples)
		if x != nil {
			return 2, x
		}
		if cmd == "migrate" {
			if f.NArg() != 0 {
				return 2, fmt.Errorf("unexpected arguments")
			}
			data, x := relgate.MigrateBlocks(p, t)
			if x != nil {
				return 2, x
			}
			fmt.Print(data)
			return 0, nil
		}
		if cmd == "to-json" || cmd == "to-json-v1" {
			if f.NArg() != 0 {
				return 2, fmt.Errorf("unexpected arguments")
			}
			encode := relgate.TypedJSON
			if relgate.IsBlockPolicy(p) {
				if cmd == "to-json-v1" {
					return 2, fmt.Errorf("v1 cannot represent block policies")
				}
				encode = relgate.BlockJSON
			} else if cmd == "to-json-v1" {
				encode = relgate.LegacyJSON
			}
			data, x := encode(p, t)
			if x != nil {
				return 2, x
			}
			fmt.Println(data)
			return 0, nil
		}
		e, err = relgate.Compile(p, t)
	}
	if err != nil {
		return 2, err
	}
	switch cmd {
	case "lint":
		if *policy == "" || f.NArg() != 0 {
			return 2, fmt.Errorf("lint expects -policy")
		}
		warnings, err := relgate.LintPolicy(p)
		if err != nil {
			return 2, err
		}
		for _, w := range warnings {
			fmt.Fprintln(os.Stderr, "warning:", w)
		}
		fmt.Println("valid")
	case "validate":
		if f.NArg() != 0 {
			return 2, fmt.Errorf("unexpected arguments")
		}
		fmt.Println("valid")
	case "fmt":
		if *policy == "" || f.NArg() != 0 {
			return 2, fmt.Errorf("fmt expects -policy")
		}
		if relgate.IsBlockPolicy(p) {
			data, x := relgate.FormatBlocks(p)
			if x != nil {
				return 2, x
			}
			fmt.Print(data)
			return 0, nil
		}
		for _, line := range strings.Split(strings.TrimRight(p, "\n"), "\n") {
			line = strings.Trim(line, " \r\t")
			if !strings.HasPrefix(line, "//") {
				line = strings.Join(strings.Fields(line), " ")
			}
			fmt.Println(line)
		}
	case "batch":
		if f.NArg() != 1 {
			return 2, fmt.Errorf("expected a request file")
		}
		data, err := load(f.Arg(0))
		if err != nil {
			return 2, err
		}
		return batch(e, data, os.Stdout)
	case "check", "evaluate", "explain":
		r, err := requestArgs(f.Args())
		if err != nil {
			return 2, err
		}
		var d relgate.Decision
		var out any
		if cmd == "explain" {
			trace := e.Explain(r.Principal, r.Action, r.Resource, r.Attrs)
			d, out = trace.Decision, trace
		} else {
			d = e.Evaluate(r)
			out = d
		}
		if err = json.NewEncoder(os.Stdout).Encode(out); err != nil {
			return 2, err
		}
		if d.Error != "" {
			return 2, fmt.Errorf("%s", d.Error)
		}
		if !d.Allowed {
			return 1, nil
		}
	case "test", "compare":
		if f.NArg() != 1 {
			return 2, fmt.Errorf("expected cases file")
		}
		cases, err := load(f.Arg(0))
		if err != nil {
			return 2, err
		}
		count := 0
		for i, line := range strings.Split(cases, "\n") {
			if cmd == "compare" && strings.Contains(line, "|") {
				req, result, _ := strings.Cut(line, "|")
				line = result + " " + req
			}
			w := strings.Fields(line)
			if len(w) == 0 || strings.HasPrefix(w[0], "//") {
				continue
			}
			if w[0] != "allow" && w[0] != "deny" {
				return 2, fmt.Errorf("invalid case line %d", i+1)
			}
			r, err := parseRequest(w[1:])
			if err != nil {
				return 2, err
			}
			d := e.Evaluate(r)
			if d.Error != "" || d.Allowed != (w[0] == "allow") {
				return 1, fmt.Errorf("case line %d failed: %+v", i+1, d)
			}
			count++
		}
		if count == 0 {
			return 2, fmt.Errorf("no test cases")
		}
		fmt.Printf("%d cases passed\n", count)
	default:
		return 2, fmt.Errorf("unknown command %q", cmd)
	}
	return 0, nil
}
func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}
