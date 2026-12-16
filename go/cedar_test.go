package relgate

import "testing"

func TestCedarUnlessScope(t *testing.T) {
	projection := CedarProjection{Schema: "schema User Doc read\nfield context.mfa bool\nfield context.level int"}
	for _, op := range []string{"||", "&&"} {
		source := `permit(principal, action, resource);
forbid(principal == User::"1042", action == Action::"read", resource == Doc::"one")
unless { context.mfa == true ` + op + ` context.level >= 2 };`
		out, err := ImportCedarTyped(source, projection)
		if err != nil {
			t.Fatal(err)
		}
		e, err := Compile(out, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, mfa := range []string{"true", "false"} {
			for _, level := range []string{"1", "2"} {
				attrs := map[string]string{"context.mfa": mfa, "context.level": level}
				except := mfa == "true" || level == "2"
				if op == "&&" {
					except = mfa == "true" && level == "2"
				}
				for _, tc := range []struct {
					user, doc string
					allow     bool
				}{
					{"User:1042", "Doc:one", except},
					{"User:2087", "Doc:one", true},
					{"User:1042", "Doc:two", true},
				} {
					if d := e.Check(tc.user, "read", tc.doc, attrs); d.Error != "" || d.Allowed != tc.allow {
						t.Fatalf("unless %s %v %+v: %+v", op, attrs, tc, d)
					}
				}
			}
		}
	}
}

func TestCedarUnlessRejectsWholeImport(t *testing.T) {
	projection := CedarProjection{Schema: "schema User Doc read\nfield context.level int"}
	for _, expression := range []string{
		"context.level < 2 || context.level > 4 && context.level != 7",
		"context.level > 4 && context.level != 7 || context.level < 2",
		"context.level < 2 || (context.level > 4)",
		"context.level < 2 || context.other == 1",
		"context.level < 2 || context.level == false",
		"context.level < 2 ||",
		"|| context.level < 2",
	} {
		source := "permit(principal,action,resource);\nforbid(principal,action,resource) unless { " + expression + " };"
		if out, err := ImportCedarTyped(source, projection); err == nil || out != "" {
			t.Fatalf("accepted partial translation for %q: %q, %v", expression, out, err)
		}
	}
}
