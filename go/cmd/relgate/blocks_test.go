package main

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/ivanyugueros/relgate/go"
)

func TestFormatBlocks(t *testing.T) {
	source := `// Billing
schema Billing{principal Employee{}resource Invoice{amount:Decimal relations{approver:Employee}}actions Invoice{read approve}context{mfa:Boolean}} // schema
policy Review{permit Employee to approve on Invoice when{principal in resource.approver and resource.amount<=99.95 and context.mfa}}`
	got, err := relgate.FormatBlocks(source)
	if err != nil {
		t.Fatal(err)
	}
	const want = `// Billing
schema Billing {
    principal Employee {}

    resource Invoice {
        amount: Decimal

        relations {
            approver: Employee
        }
    }

    actions Invoice {
        read
        approve
    }

    context {
        mfa: Boolean
    }
} // schema

policy Review {
    permit Employee to approve on Invoice

    when {
        principal in resource.approver
        and resource.amount <= 99.95
        and context.mfa
    }
}
`
	if got != want {
		t.Fatalf("unexpected format:\n%s", got)
	}
	again, err := relgate.FormatBlocks(got)
	if err != nil || got != again {
		t.Fatalf("unstable format %v\n%s", err, again)
	}
	if out, err := relgate.FormatBlocks(source + " }"); err == nil || out != "" {
		t.Fatal("formatted invalid policy")
	}
	warns, err := relgate.LintPolicy(source + "\npolicy All {permit * to * on *}")
	if err != nil || len(warns) != 1 || !strings.Contains(warns[0], "All") {
		t.Fatal(warns, err)
	}
}

func TestMigrateBlocks(t *testing.T) {
	const policy = `// inherited grants
schema user doc read archive
limit 1000
tenant tenant
prepare doc:plan read 100
field context.level int
field context.mfa bool
relation group member user
relation doc viewer user group#member
computed doc read
derive doc read viewer
permit allow_read read doc when rel read and context.mfa == true or context.level in 3,4
forbid blocked * * when principal == user:2`
	const tuples = "group:staff#member viewer doc:plan\nuser:1 member group:staff\nuser:2 member group:staff"
	migrated, err := relgate.MigrateBlocks(policy, tuples)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"// inherited grants", "computed {", "derive doc read viewer", "prepare doc:plan read 100", "tenant tenant", "limit 1000", "group.member", "in [3, 4]"} {
		if !strings.Contains(migrated, text) {
			t.Fatalf("missing %s in %s", text, migrated)
		}
	}
	legacy, err := relgate.Compile(policy, tuples)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := relgate.Compile(migrated, tuples)
	if err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{"user:1", "user:2", "user:3"} {
		for _, act := range []string{"read", "archive", "unlisted"} {
			for _, attrs := range []map[string]string{
				{"principal.tenant": "a", "resource.tenant": "a", "context.level": "2", "context.mfa": "true"},
				{"principal.tenant": "a", "resource.tenant": "a", "context.level": "4", "context.mfa": "false"},
				{"principal.tenant": "a", "resource.tenant": "a", "context.level": "2"},
				{"principal.tenant": "a", "resource.tenant": "b"},
			} {
				want := legacy.Explain(who, act, "doc:plan", attrs)
				got := blocks.Explain(who, act, "doc:plan", attrs)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("%s %s %v expected %+v got %+v", who, act, attrs, want, got)
				}
			}
		}
	}
	for _, unsupported := range []string{"permit p * *", "schema user user read", "schema user doc read\nrelation user member user", "schema user doc read\npermit role_reserved * *", migrated} {
		if out, err := relgate.MigrateBlocks(unsupported, ""); err == nil || out != "" {
			t.Fatalf("migrated unsupported policy %s", unsupported)
		}
	}
}

func TestRequestJSON(t *testing.T) {
	const req = `{"principal":{"type":"Employee","id":"1042","department":"finance"},"action":"approve","resource":{"type":"Invoice","id":"001","amount":9007199254.740993},"context":{"mfa":true}}`
	path := t.TempDir() + "/request.json"
	if err := os.WriteFile(path, []byte(req), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := requestArgs([]string{path})
	if err != nil || r.Principal != "Employee:1042" || r.Resource != "Invoice:001" || r.Attrs["context.mfa"] != "true" || r.Attrs["resource.amount"] != "9007199254.740993" || r.Attrs["principal.department"] != "finance" {
		t.Fatal(r, err)
	}
	e, err := relgate.Compile(`schema Billing {
        principal Employee {} resource Invoice {amount: Decimal}
        actions Invoice {approve} context {mfa:Boolean}
    }
    policy Approve {permit Employee to approve on Invoice when {resource.amount == 9007199254.740993 and context.mfa}}`, "")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := batch(e, "["+req+","+strings.Replace(req, "true", "false", 1)+"]", &out)
	var results []relgate.Decision
	if err != nil || code != 1 || json.Unmarshal(out.Bytes(), &results) != nil || len(results) != 2 || !results[0].Allowed || results[1].Allowed {
		t.Fatal(code, err, out.String())
	}
	for _, invalid := range []string{"null", "{}", req + req, strings.Replace(req, `"action"`, `"action":"read","action"`, 1),
		strings.Replace(req, `"mfa"`, `"mfa":false,"mfa"`, 1), strings.Replace(req, `"mfa"`, `"a.b"`, 1),
		strings.Replace(req, "true", "null", 1), strings.Replace(req, "true", "[]", 1), strings.Replace(req, "true", "{}", 1),
		strings.Replace(req, `"principal"`, `"Principal"`, 1), strings.Replace(req, `"1042"`, `1042`, 1),
		strings.Replace(req, `"action"`, `"unknown":"x","action"`, 1)} {
		if _, err := jsonRequests(invalid, false); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
		out.Reset()
		code, err = batch(e, "["+req+","+invalid+"]", &out)
		if err == nil || code != 2 || out.Len() != 0 {
			t.Fatalf("unexpected output for %s", invalid)
		}
	}
}
