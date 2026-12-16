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
	if partial, err := ImportCedar(c + "forbid(principal,action,resource);"); err == nil || partial != "" {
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
