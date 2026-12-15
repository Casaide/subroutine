package parts

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

func call(t *testing.T, name, verb string, params any) any {
	t.Helper()
	in, _ := json.Marshal(map[string]any{"verb": verb, "params": params})
	out, err := Plugins()[name](context.Background(), in)
	if err != nil {
		t.Fatalf("%s: %v", verb, err)
	}
	var v map[string]any
	json.Unmarshal(out, &v)
	return v["value"]
}

func TestNum(t *testing.T) {
	for _, c := range []struct {
		verb string
		a, b float64
		want any
	}{{"num.add", 2, 3, 5.0}, {"num.sub", 2, 3, -1.0}, {"num.mul", 2, 3, 6.0}, {"num.div", 7, 2, 3.5}, {"num.mod", 7, 2, 1.0}, {"num.min", 2, 3, 2.0}, {"num.max", 2, 3, 3.0}} {
		if got := call(t, "num", c.verb, map[string]any{"a": c.a, "b": c.b}); got != c.want {
			t.Errorf("%s = %v", c.verb, got)
		}
	}
	if got := call(t, "num", "num.round", map[string]any{"a": 2.6}); got != 3.0 {
		t.Errorf("round = %v", got)
	}
}

func TestDivByZero(t *testing.T) {
	in, _ := json.Marshal(map[string]any{"verb": "num.div", "params": map[string]any{"a": 1, "b": 0}})
	if _, err := Plugins()["num"](context.Background(), in); err == nil {
		t.Error("divided by zero")
	}
}

func TestText(t *testing.T) {
	if got := call(t, "text", "text.join", map[string]any{"in": []any{"a", "b"}, "with": ", "}); got != "a, b" {
		t.Errorf("join = %v", got)
	}
	if got := call(t, "text", "text.split", map[string]any{"a": "a,b", "with": ","}); !reflect.DeepEqual(got, []any{"a", "b"}) {
		t.Errorf("split = %v", got)
	}
	if got := call(t, "text", "text.has", map[string]any{"a": "casa-rosa", "b": "rosa"}); got != true {
		t.Errorf("has = %v", got)
	}
	if got := call(t, "text", "text.length", map[string]any{"a": "rosa"}); got != 4.0 {
		t.Errorf("length = %v", got)
	}
}

func TestMap(t *testing.T) {
	m := map[string]any{"label": "Films", "percent": 94.0}
	if got := call(t, "map", "map.get", map[string]any{"in": m, "key": "label"}); got != "Films" {
		t.Errorf("get = %v", got)
	}
	got := call(t, "map", "map.set", map[string]any{"in": m, "key": "ok", "to": false}).(map[string]any)
	if got["ok"] != false || got["label"] != "Films" {
		t.Errorf("set = %v", got)
	}
	if got := call(t, "map", "map.keys", map[string]any{"in": m}); !reflect.DeepEqual(got, []any{"label", "percent"}) {
		t.Errorf("keys = %v", got)
	}
}

func TestValueManifestsLoad(t *testing.T) {
	for name, fn := range Plugins() {
		m, err := fn(context.Background(), nil, "manifest")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := routineCatalog(m); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestNumbersTakeNumbers(t *testing.T) {
	m, err := Plugins()["num"](context.Background(), nil, "manifest")
	if err != nil {
		t.Fatal(err)
	}
	c, err := routineCatalog(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range c.Params("num.div") {
		if !p.Number {
			t.Errorf("num.div %s: not a number", p.Name)
		}
	}
	tm, _ := Plugins()["text"](context.Background(), nil, "manifest")
	tc, _ := routineCatalog(tm)
	for _, p := range tc.Params("text.join") {
		if p.Number {
			t.Errorf("text.join %s: a number", p.Name)
		}
	}
}
