package parts

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/casaide/subroutine/routine"
)

func run(t *testing.T, verb string, params any) map[string]any {
	t.Helper()
	in, _ := json.Marshal(map[string]any{"verb": verb, "params": params})
	out, err := List()(context.Background(), in)
	if err != nil {
		t.Fatalf("%s: %v", verb, err)
	}
	var v map[string]any
	json.Unmarshal(out, &v)
	return v
}

var vols = []any{
	map[string]any{"label": "Films", "percent": 94.0, "ok": false},
	map[string]any{"label": "TV", "percent": 88.0, "ok": true},
	map[string]any{"label": "System", "percent": 40.0, "ok": true},
}

func labels(v map[string]any) []string {
	var out []string
	for _, x := range v["items"].([]any) {
		out = append(out, x.(map[string]any)["label"].(string))
	}
	return out
}

func TestWhere(t *testing.T) {
	for _, c := range []struct {
		field, op string
		value     any
		want      []string
	}{
		{"percent", ">", 90, []string{"Films"}},
		{"percent", "<", 90, []string{"TV", "System"}},
		{"label", "=", "TV", []string{"TV"}},
		{"label", "!=", "TV", []string{"Films", "System"}},
		{"ok", "=", false, []string{"Films"}},
	} {
		got := labels(run(t, "list.where", map[string]any{"in": vols, "field": c.field, "op": c.op, "value": c.value}))
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s %v: %v", c.field, c.op, c.value, got)
		}
	}
}

func TestSortFirstCount(t *testing.T) {
	if got := labels(run(t, "list.sort", map[string]any{"in": vols, "field": "percent"})); !reflect.DeepEqual(got, []string{"System", "TV", "Films"}) {
		t.Errorf("sort: %v", got)
	}
	if got := labels(run(t, "list.sort", map[string]any{"in": vols, "field": "percent", "desc": true})); got[0] != "Films" {
		t.Errorf("sort desc: %v", got)
	}
	if got := labels(run(t, "list.first", map[string]any{"in": vols, "n": 2})); len(got) != 2 {
		t.Errorf("first: %v", got)
	}
	if got := run(t, "list.count", map[string]any{"in": vols}); got["count"] != 3.0 {
		t.Errorf("count: %v", got)
	}
}

// list.get takes one item by its place, from 0; a negative place counts from the end.
func TestGet(t *testing.T) {
	for at, want := range map[int]string{0: "Films", 2: "System", -1: "System"} {
		got := run(t, "list.get", map[string]any{"in": vols, "at": at})
		if l, _ := got["value"].(map[string]any)["label"].(string); l != want {
			t.Errorf("at %d: %v", at, got)
		}
	}
	in, _ := json.Marshal(map[string]any{"verb": "list.get", "params": map[string]any{"in": vols, "at": 3}})
	if _, err := List()(context.Background(), in); err == nil {
		t.Error("past the end: no error")
	}
}

// The manifest says what each part takes and gives, for the composer.
func TestManifest(t *testing.T) {
	out, err := List()(context.Background(), nil, "manifest")
	if err != nil || len(out) == 0 {
		t.Fatal(err)
	}
}

// The manifests load into a catalog, and a routine can chain a read into the parts.
func TestInCatalog(t *testing.T) {
	cat, err := routine.NewCatalog(routine.Facts{}, listManifest, []byte(`name: "home", version: "0.1.0"
entities: volume: {label: "label"}
verbs: "volume.list": {tier: "read", result: "volume", shape: "list", items: "volumes", params: {}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cat.Load([]byte(`name: "x", title: "X", steps: [
		{call: "volume.list", as: "p0"},
		{call: "list.where", with: {in: "$p0.volumes", field: "percent", op: ">", value: 90}, as: "p1"},
		{call: "list.count", with: {in: "$p1.items"}},
	]`)); err != nil {
		t.Fatal(err)
	}
}

func routineCatalog(m []byte) (*routine.Catalog, error) {
	return routine.NewCatalog(routine.Facts{}, m)
}
