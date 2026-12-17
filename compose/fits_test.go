package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/casaide/subroutine/host"
	"github.com/casaide/subroutine/routine"
	"github.com/casaide/subroutine/std"
)

const disks = `name: "disks", version: "0.1.0"
entities: volume: {label: "label"}
verbs: {
	"volume.list": {title: "Drives", tier: "read", result: "volume", items: "volumes", params: {}}
	"volume.clean": {title: "Clean", tier: "act", item: "id", params: id: string}
	"task.create": {title: "Add task", tier: "act", result: "task", params: {title: string, list?: string}}
}`

func catalog(t *testing.T) *routine.Catalog {
	t.Helper()
	h, err := host.NewIn(context.Background(), "", std.Real(), []byte(disks))
	if err != nil {
		t.Fatal(err)
	}
	return h.Cat
}

func all(string) bool { return true }

func ids(keys []Key, n int) string {
	var out []string
	for i, k := range keys {
		if i == n {
			break
		}
		out = append(out, k.ID)
	}
	return strings.Join(out, " ")
}

// What fits comes from what is in scope at the cursor: after a list, going through it;
// inside an each, what works on its item; and every press inserts a step that loads.
func TestFits(t *testing.T) {
	cat := catalog(t)
	var d Draft
	keys := d.Fits(cat, "0", all, []string{"bedtime"})
	if !strings.HasPrefix(ids(keys, 2), "time.every my.bedtime") {
		t.Errorf("empty draft: %s", ids(keys, 6))
	}
	d, cur := d.Insert("0", find(t, keys, "volume.list").Step)
	keys = d.Fits(cat, cur, all, nil)
	if got := ids(keys, 6); got != "flow.each list.where flow.if list.count list.first list.sort" {
		t.Errorf("after a list: %s", got)
	}
	// a list part is named, so the step after it takes what it gave
	first, cur1 := d.Insert(cur, find(t, keys, "list.first").Step)
	if c := find(t, first.Fits(cat, cur1, all, nil), "list.count"); c.Step["with"].(map[string]any)["in"] != "$first.items" {
		t.Errorf("after list.first, count takes %v", c.Step)
	}
	d, cur = d.Insert(cur, find(t, keys, "flow.each").Step)
	keys = d.Fits(cat, cur, all, nil)
	if k := keys[0]; k.ID != "volume.clean" || k.Step["with"].(map[string]any)["id"] != "$volume.id" {
		t.Errorf("inside each: %s %v", ids(keys, 3), k.Step)
	}
	d, _ = d.Insert(cur, keys[0].Step)
	if _, err := cat.Load(d.Source()); err != nil {
		t.Errorf("the draft doesn't load: %v\n%s", err, d.Source())
	}
	got := tokens(d.Tokens(cat, "1.do.1"))
	want := "› volumes = volume.list › flow.each $volumes.volumes as volume { › volume.clean id: $volume.id [›] } ›"
	if got != want {
		t.Errorf("tokens:\n%s\n%s", got, want)
	}
	if keys := d.Fits(cat, "0", func(v string) bool { return !strings.HasPrefix(v, "volume.") }, nil); find(t, keys, "flow.stop").ID == "" || has(keys, "volume.list") {
		t.Error("a verb the person may not call is offered")
	}
}

// A hole shows a value a step still needs.
func TestTokensHoles(t *testing.T) {
	cat := catalog(t)
	d, _ := Draft{}.Insert("0", Step{"call": "task.create", "as": "task"})
	got := tokens(d.Tokens(cat, ""))
	if got != "› task = task.create ‹title› ›" {
		t.Errorf("%s", got)
	}
}

func tokens(ts []Tok) string {
	var b strings.Builder
	for i, t := range ts {
		if i > 0 && t.Kind != "name" {
			b.WriteByte(' ')
		}
		if t.Here {
			b.WriteString("[" + t.Text + "]")
			continue
		}
		b.WriteString(t.Text)
	}
	return b.String()
}

func find(t *testing.T, keys []Key, id string) Key {
	t.Helper()
	for _, k := range keys {
		if k.ID == id {
			return k
		}
	}
	t.Fatalf("no key %s in %s", id, ids(keys, 40))
	return Key{}
}

func has(keys []Key, id string) bool {
	for _, k := range keys {
		if k.ID == id {
			return true
		}
	}
	return false
}

// A list part passes its items on: what list.where gives is still volumes.
func TestScopeThroughListParts(t *testing.T) {
	cat := catalog(t)
	var d Draft
	d, cur := d.Insert("0", Step{"call": "volume.list", "as": "volumes"})
	d, cur = d.Insert(cur, Step{"call": "list.where", "as": "full", "with": map[string]any{"in": "$volumes.volumes", "field": "percent", "op": ">", "value": 90.0}})
	sc := d.Scope(cat, cur)
	if n := sc[len(sc)-1]; n.Name != "full" || n.Entity != "volume" || n.Items != "items" {
		t.Errorf("after list.where: %+v", n)
	}
}

// A routine offered on items has the item in scope from the start, as what it is.
func TestScopeOnItem(t *testing.T) {
	d := Draft{On: "media", Item: "film"}
	got := d.Scope(nil, "0")
	if len(got) != 1 || got[0].Name != "film" || got[0].Entity != "media" || !got[0].Item {
		t.Errorf("scope: %+v", got)
	}
}

// An untitled verb's key doesn't say its name twice.
func TestUntitledKeyNote(t *testing.T) {
	cat, err := routine.NewCatalog(routine.Facts{}, []byte(`name: "nas", version: "0.1.0", verbs: "nas.space": {tier: "read", params: {}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range (Draft{}).Fits(cat, "0", func(string) bool { return true }, nil) {
		if k.ID == "nas.space" && k.Note != "" {
			t.Errorf("note %q", k.Note)
		}
	}
}

// An adapter's availability probe (an untitled x.check) is no key.
func TestFitsLeavesOutChecks(t *testing.T) {
	h, err := host.NewIn(context.Background(), "", std.Real(), []byte(`name: "wifi", version: "0.1.0", verbs: {"wifi.check": {tier: "read", params: {}}, "wifi.scan": {title: "Wi-Fi around", tier: "read", params: {}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cat := h.Cat
	for _, k := range (Draft{}).Fits(cat, "0", func(string) bool { return true }, nil) {
		if k.ID == "wifi.check" {
			t.Error("wifi.check is offered as a key")
		}
	}
}

// A routine run inside the draft opens in place: closed it reads {…}; open, its steps in
// { }, read only, and one it runs opens inside it in turn. One that runs itself stops.
func TestTokensInside(t *testing.T) {
	cat := catalog(t)
	lib := map[string][]any{
		"tidy":  {Step{"call": "volume.list", "as": "v"}, Step{"run": "clean"}},
		"clean": {Step{"call": "volume.clean", "with": map[string]any{"id": "x"}}, Step{"run": "clean"}},
	}
	steps := func(n string) []any { return lib[n] }
	d := Draft{Steps: []any{Step{"run": "tidy"}}}
	read := func(open ...string) string {
		in := Inside{Open: map[string]bool{}, Steps: steps}
		for _, o := range open {
			in.Open[o] = true
		}
		return tokens(d.TokensInside(cat, "1", in))
	}
	for _, c := range []struct {
		open []string
		want string
	}{
		{nil, "› my.tidy {…} [›]"},
		{[]string{"0"}, "› my.tidy { v = volume.list › my.clean {…} } [›]"},
		{[]string{"0", "0/1"}, "› my.tidy { v = volume.list › my.clean { volume.clean id: x › my.clean {…} } } [›]"},
		{[]string{"0", "0/1", "0/1/1"}, "› my.tidy { v = volume.list › my.clean { volume.clean id: x › my.clean {…} } } [›]"},
	} {
		if got := read(c.open...); got != c.want {
			t.Errorf("open %v:\n%s\n%s", c.open, got, c.want)
		}
	}
	for _, tk := range d.TokensInside(cat, "1", Inside{Open: map[string]bool{"0": true}, Steps: steps}) {
		if tk.Text == "volume" && (!tk.Inner || tk.Step != "0/0" || tk.Field != "") {
			t.Errorf("a part inside: %+v", tk)
		}
		if tk.Text == "{…}" && tk.Open != "0/1" {
			t.Errorf("the inner toggle opens %q", tk.Open)
		}
	}
	if got := tokens(d.Tokens(cat, "1")); got != "› my.tidy [›]" {
		t.Errorf("without Inside: %s", got)
	}
}
