package parts

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/casaide/subroutine/routine"
)

// caller runs Helm's own parts, as the adapter host would.
type caller struct{}

func (caller) Call(ctx context.Context, verb string, params map[string]any) (any, error) {
	name, _, _ := strings.Cut(verb, ".")
	in, _ := json.Marshal(map[string]any{"verb": verb, "params": params})
	out, err := Plugins()[name](ctx, in)
	if err != nil {
		return nil, err
	}
	var v any
	return v, json.Unmarshal(out, &v)
}

func parts(t *testing.T) *routine.Catalog {
	t.Helper()
	var ms [][]byte
	for _, fn := range Plugins() {
		m, _ := fn(context.Background(), nil, "manifest")
		ms = append(ms, m)
	}
	cat, err := routine.NewCatalog(routine.Facts{}, ms...)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

// A routine can call itself and give a result: the language is as complete as Lua's core,
// with the step budget as its fuse.
func TestRecursion(t *testing.T) {
	fact := `name: "fact", title: "Factorial", params: n: number, steps: [
		{if: {value: "$n", op: "<=", than: 1}, then: [{give: 1}]},
		{call: "num.sub", with: {a: "$n", b: 1}, as: "m"},
		{run: "fact", with: {n: "$m.value"}, as: "f"},
		{call: "num.mul", with: {a: "$n", b: "$f"}, as: "r"},
		{give: "$r.value"},
	]`
	use := `name: "use", title: "Use", steps: [
		{run: "fact", with: {n: 6}, as: "x"},
		{call: "text.join", with: {in: ["$x"]}, as: "said"},
		{give: "$said.value"},
	]`
	set, err := parts(t).LoadSet(map[string][]byte{"fact.cue": []byte(fact), "use.cue": []byte(use)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := set.Get("use").Give(context.Background(), nil, caller{})
	if err != nil || got != "720" {
		t.Errorf("fact 6 = %v, %v", got, err)
	}
	// without a base case it runs out of depth, not forever
	loop := `name: "loop", title: "Loop", steps: [{run: "loop"}]`
	set, _ = parts(t).LoadSet(map[string][]byte{"loop.cue": []byte(loop)})
	if _, err := set.Get("loop").Give(context.Background(), nil, caller{}); err == nil {
		t.Error("endless recursion ended well")
	}
}
