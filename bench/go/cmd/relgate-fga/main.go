// Command relgate-fga compiles a bounded, fixed OpenFGA snapshot offline.
// Keeping upstream dependencies here leaves the embedded library independent.
package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	relgate "github.com/ivanyugueros/relgate/go"
	pb "github.com/openfga/api/proto/openfga/v1"
	"github.com/openfga/language/pkg/go/transformer"
	"github.com/openfga/openfga/internal/graph"
	"github.com/openfga/openfga/internal/validation"
	"github.com/openfga/openfga/pkg/storage"
	"github.com/openfga/openfga/pkg/storage/memory"
	"github.com/openfga/openfga/pkg/tuple"
	"github.com/openfga/openfga/pkg/typesystem"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
)

var atom = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
var entity = regexp.MustCompile(`^[a-zA-Z0-9_-]+:[a-zA-Z0-9_-]+$`)

func sorted(set map[string]bool) []string {
	var result []string
	for k := range set {
		result = append(result, k)
	}
	sort.Strings(result)
	return result
}
func modelFrom(data []byte) (*pb.AuthorizationModel, error) {
	if strings.HasPrefix(strings.TrimSpace(string(data)), "{") {
		m := new(pb.AuthorizationModel)
		if err := protojson.Unmarshal(data, m); err != nil {
			return nil, err
		}
		return m, nil
	}
	return transformer.TransformDSLToProto(string(data))
}
func compile(data, grants []byte, principal, resource string) (string, error) {
	m, err := modelFrom(data)
	if err != nil {
		return "", err
	}
	if m.GetSchemaVersion() != "1.1" || !atom.MatchString(principal) || !atom.MatchString(resource) {
		return "", fmt.Errorf("expected schema 1.1 and simple type names")
	}
	ctx := context.Background()
	ts, err := typesystem.NewAndValidate(ctx, m)
	if err != nil {
		return "", err
	}
	var writes pb.TupleKeys

	if err := protojson.Unmarshal(grants, &writes); err != nil {
		return "", err
	}
	if len(writes.TupleKeys) == 0 {
		return "", fmt.Errorf("expected nonempty tuple_keys")
	}
	fields, actions, users, objects := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	found := false
	for _, d := range m.TypeDefinitions {
		if d.Type == principal {
			found = true
		}
		if d.Type == resource {
			for a := range d.Relations {
				if !atom.MatchString(a) {
					return "", fmt.Errorf("unsupported action %q", a)
				}
				actions[a] = true
			}
		}
	}
	if !found || len(actions) == 0 {
		return "", fmt.Errorf("invalid projection")
	}
	for _, c := range m.Conditions {
		for k, v := range c.Parameters {
			if !atom.MatchString(k) || v.TypeName != pb.ConditionParamTypeRef_TYPE_NAME_BOOL {
				return "", fmt.Errorf("only boolean parameters supported: %s", k)
			}
			fields[k] = true
		}
	}
	for i, t := range writes.TupleKeys {
		if err := validation.ValidateTupleForWrite(ts, t); err != nil {
			return "", fmt.Errorf("tuple %d: %w", i+1, err)
		}
		if len(t.GetCondition().GetContext().GetFields()) != 0 {
			return "", fmt.Errorf("tuple %d: embedded context unsupported", i+1)
		}
		if !entity.MatchString(t.Object) {
			return "", fmt.Errorf("tuple %d: invalid object", i+1)
		}
		if strings.HasPrefix(t.Object, resource+":") {
			objects[t.Object] = true
		}
		u, _, _ := strings.Cut(t.User, "#")
		if !entity.MatchString(u) && !strings.HasSuffix(u, ":*") {
			return "", fmt.Errorf("tuple %d: unsupported subject", i+1)
		}
		for _, id := range []string{u, t.Object} {
			if strings.HasPrefix(id, principal+":") && !strings.HasSuffix(id, ":*") {
				users[id] = true
			}
		}
	}
	// For a fixed graph, all unnamed subjects of a given type have the same
	// relationships. A fresh representative captures typed wildcard access.
	other := principal + ":unlisted"
	for users[other] {
		other += "_"
	}
	ids := sorted(users)
	params, rels := sorted(fields), sorted(actions)
	if len(params) > 8 || len(objects) > 100000/len(rels)/(len(ids)+1)/(1<<len(params)) {
		return "", fmt.Errorf("projection exceeds 8 boolean fields or 100000 checks")
	}
	const store = "01JZ2NW5ET0NWKN9ZVW8NNXQ8X"
	ds := memory.New()
	defer ds.Close()
	ctx = storage.ContextWithRelationshipTupleReader(typesystem.ContextWithTypesystem(ctx, ts), ds)
	if len(writes.TupleKeys) > 0 {
		if err := ds.Write(ctx, store, nil, writes.TupleKeys); err != nil {
			return "", err
		}
	}
	checker := graph.NewLocalChecker(graph.WithMaxResolutionDepth(100))
	defer checker.Close()
	var out strings.Builder
	fmt.Fprintf(&out, "schema %s %s %s\n", principal, resource, strings.Join(rels, " "))
	for _, k := range params {
		fmt.Fprintf(&out, "field context.%s bool\n", k)
	}
	nr := 0
	for _, obj := range sorted(objects) {
		for _, a := range rels {
			for mask := 0; mask < 1<<len(params); mask++ {
				contextMap := map[string]any{}
				tests := []string{"resource == " + obj}
				for i, k := range params {
					v := mask&(1<<i) != 0
					contextMap[k] = v
					tests = append(tests, fmt.Sprintf("context.%s == %t", k, v))
				}
				input, err := structpb.NewStruct(contextMap)
				if err != nil {
					return "", err
				}
				var yes, no []string
				for _, id := range append(ids, other) {
					result, err := checker.ResolveCheck(ctx, &graph.ResolveCheckRequest{StoreID: store, TupleKey: tuple.NewTupleKey(obj, a, id), Context: input, RequestMetadata: graph.NewCheckRequestMetadata()})
					if err != nil {
						return "", fmt.Errorf("%s %s %s: %w", id, a, obj, err)
					}
					if id != other {
						if result.GetAllowed() {
							yes = append(yes, id)
						} else {
							no = append(no, id)
						}
						continue
					}
					if result.GetAllowed() {
						if len(no) > 0 {
							tests = append(tests, "principal notin "+strings.Join(no, ","))
						}
					} else if len(yes) > 0 {
						tests = append(tests, "principal in "+strings.Join(yes, ","))
					} else {
						continue
					}
					nr++
					fmt.Fprintf(&out, "permit fga_%d %s %s when %s\n", nr, a, resource, strings.Join(tests, " and "))
				}
			}
		}
	}
	if _, err := relgate.Compile(out.String(), ""); err != nil {
		return "", err
	}
	return out.String(), nil
}
func run(args []string) (string, error) {
	if len(args) != 4 {
		return "", fmt.Errorf("usage: relgate-fga MODEL TUPLES PRINCIPAL_TYPE RESOURCE_TYPE")
	}
	m, err := os.ReadFile(args[0])
	if err != nil {
		return "", err
	}
	t, err := os.ReadFile(args[1])
	if err != nil {
		return "", err
	}
	return compile(m, t, args[2], args[3])
}
func main() {
	output, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Print(output)
}
