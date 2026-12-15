package routine

import "testing"

// A routine may name the least role that sees it.
func TestRoutineRole(t *testing.T) {
	r := load(t, `name: "x", title: "X", place: "station", role: "admin", steps: [{call: "task.list"}]`)
	if r.Role != "admin" {
		t.Fatalf("role %q", r.Role)
	}
	if r := load(t, `name: "x", title: "X", steps: [{call: "task.list"}]`); r.Role != "" {
		t.Fatalf("no role: %q", r.Role)
	}
	if _, err := catalog(t).Load([]byte(`name: "x", title: "X", role: "guest", steps: [{call: "task.list"}]`)); err == nil {
		t.Fatal("a role that isn't one loads")
	}
}
