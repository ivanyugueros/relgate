package relgate

import "testing"

func TestImport(t *testing.T) {
	c := `permit(principal == User::"alice", action == Action::"read", resource == Doc::"one");`
	p, err := ImportCedar(c)
	if err != nil {
		t.Fatal(err)
	}
	e, err := Compile(p, "")
	if err != nil || !e.Check("User:alice", "read", "Doc:one", nil).Allowed || e.Check("User:alice", "read", "Doc:two", nil).Allowed {
		t.Fatal(p, err)
	}
	if partial, err := ImportCedar(c + "forbid(principal,action,resource) when { context.blocked };"); err == nil || partial != "" {
		t.Fatal("partial import")
	}
	tuples, err := ImportTuples(`{"tuple_keys":[{"user":"group:g#member","relation":"viewer","object":"doc:d"}]}`)
	if err != nil || tuples != "group:g#member viewer doc:d\n" {
		t.Fatal(tuples, err)
	}
	if _, err := ImportTuples(`{"tuple_keys":[{"user":"user:x","relation":"viewer","object":"doc:d","condition":"bad"}]}`); err == nil {
		t.Fatal("condition dropped")
	}
}

func TestModel(t *testing.T) {
	base := "model\nschema 1.1\ntype user\ntype doc\nrelations\ndefine editor: [user]\ndefine viewer: "
	for _, rewrite := range []string{"[user:*]", "editor but not blocked", "[user with paid]", "[missing]", "editor and editor", "[user] or typo"} {
		if out, err := ImportModel(base+rewrite, "user", "doc"); err == nil || out != "" {
			t.Fatalf("accepted %q", rewrite)
		}
	}
	policy, err := ImportModel(base+"editor", "user", "doc")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Compile(policy, "user:a viewer doc:d"); err == nil {
		t.Fatal("computed grant accepted")
	}
	engine, err := Compile(policy, "user:a editor doc:d")
	if err != nil || !engine.Check("user:a", "viewer", "doc:d", nil).Allowed {
		t.Fatal(err)
	}
}

func TestCedarProjection(t *testing.T) {
	c := CedarProjection{Schema: "schema User Doc read\nfield context.mfa bool"}
	base := "permit(principal is User, action, resource is Doc) when { context.mfa == true };"
	for _, s := range []string{"forbid(principal == ?principal, action, resource);", "forbid(principal in Group::\"staff\", action, resource);", "forbid(principal,action,resource) when { context.mfa == \"true\" };", "forbid(principal,action,resource) when { context.mfa == true || unknown };"} {
		if out, err := ImportCedarTyped(base+"\n"+s, c); err == nil || out != "" {
			t.Fatal("partial translation", out)
		}
	}
	p, err := ImportCedarTyped(base, c)
	if err != nil {
		t.Fatal(err)
	}
	e, err := Compile(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if d := e.Check("User:1", "read", "Doc:1", nil); d.Allowed || d.Error != "missing attribute" {
		t.Fatal(d)
	}
}
