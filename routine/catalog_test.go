package routine

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// calendarCUE is a domain Helm has no Go code for: it must work from its manifest alone.
const calendarCUE = `
name:    "calendar"
version: "0.1.0"
entities: {
	event: {label: "title", sub: "when", value: "where", text: "notes", rows: [{label: "With", field: "people"}]}
	person: {label: "name", state: "status"}
}
verbs: {
	"event.list": {
		title: "Events", tier: "read", result: "event", shape: "list", items: "events"
		params: {from?: string, before?: string, search?: string}
	}
	"event.get":    {title: "Event", tier: "read", result: "event", shape: "card", item: "id", params: id: string}
	"person.list":  {title: "People", tier: "read", result: "person", shape: "list", items: "people", params: {}}
	"event.invite": {
		title: "Invite", tier: "act", result: "event", item: "id"
		params: {id: string, who: string}
		pick: who: {from: "person.list", live: "status", liveIs: "free"}
	}
	"event.cancel": {title: "Cancel", tier: "act", confirm: true, wait: true, item: "id", params: id: string}
	"event.create": {title: "Add event", tier: "act", result: "event", params: {title: string & !="", when: string}}
}
`

func calendar(t *testing.T, people ...Choice) *Catalog {
	t.Helper()
	c, err := NewCatalog(Facts{Lists: map[string][]Choice{"person.list": people}}, []byte(calendarCUE))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// A param picked from another verb's list offers that list, live ones pressable, and a
// routine naming anyone else cannot be loaded.
func TestPicks(t *testing.T) {
	c := calendar(t, Choice{Value: "ann", Label: "Ann", Live: true}, Choice{Value: "bob", Label: "Bob"})
	s, err := c.Slot("event.invite", "who")
	if err != nil {
		t.Fatal(err)
	}
	if s.From != "person.list" || len(s.Options) != 2 || !s.Options[0].Live || s.Options[1].Live || s.Options[1].Label != "Bob" {
		t.Fatalf("slot %+v", s)
	}
	if !slices.Equal(s.Choices, []any{"ann"}) {
		t.Fatalf("pressable choices %v", s.Choices)
	}
	ok := `name: "inv", title: "Invite Ann", params: {}, steps: [{call: "event.invite", with: {id: "e1", who: "ann"}}]`
	if _, err := c.Load([]byte(ok)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Load([]byte(strings.Replace(ok, `"ann"`, `"bob"`, 1))); err == nil {
		t.Fatal("loaded an invite to someone who isn't free")
	}
	// Before the list is read, any non-empty value is allowed.
	if _, err := calendar(t).Load([]byte(strings.Replace(ok, `"ann"`, `"zed"`, 1))); err != nil {
		t.Fatal(err)
	}
}

// Verbs that take an item's id are offered on every item of that entity.
func TestItemVerbs(t *testing.T) {
	c := calendar(t)
	var got []string
	for _, v := range c.ItemVerbs("event") {
		got = append(got, v.ID+":"+v.Param)
	}
	if strings.Join(got, " ") != "event.cancel:id event.get:id event.invite:id" {
		t.Fatalf("item verbs %v", got)
	}
	if v, _ := c.Verb("event.cancel"); !v.Confirm || !v.Wait || v.Tier != "act" {
		t.Fatalf("cancel %+v", v)
	}
}

// A verb says what it returns and in which shape; the entity says which field goes where.
func TestResultShapes(t *testing.T) {
	c := calendar(t)
	v, ok := c.Verb("event.list")
	if !ok || v.Shape != "list" || v.Result != "event" || v.Items != "events" || !v.Browse {
		t.Fatalf("event.list %+v", v)
	}
	if v, _ := c.Verb("person.list"); v.Browse {
		t.Fatal("person.list has no range params, so no letter ranges")
	}
	e, ok := c.Entity("event")
	if !ok || e.ID != "id" || e.Label != "title" || e.Sub != "when" || e.Text != "notes" || len(e.Rows) != 1 || e.Rows[0].Field != "people" {
		t.Fatalf("event %+v", e)
	}
	if _, err := NewCatalog(Facts{}, []byte(strings.Replace(calendarCUE, `shape: "card"`, `shape: "poster"`, 1))); err == nil {
		t.Fatal("unknown shape accepted")
	}
	if _, err := NewCatalog(Facts{}, []byte(strings.Replace(calendarCUE, `from: "person.list"`, `from: "nobody.list"`, 1))); err == nil {
		t.Fatal("pick from a verb nobody offers accepted")
	}
}

// A param a verb can't take is said plainly, never as a CUE path: which param, and why.
func TestCheckSaysWhy(t *testing.T) {
	h, err := NewCatalog(Facts{}, []byte(`name: "parts", version: "0.1.0", verbs: {
	"rand.pick": {tier: "read", params: in: [_, ...]}
	"list.first": {tier: "read", params: {in: [...], n?: int & >=1 & <=500 | *1}}
	"num.add": {tier: "read", params: {a: number, b: number}}
	"list.sort": {tier: "read", params: {in: [...], field: string & =~"^[a-z]+$", desc?: bool}}
}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		verb   string
		params map[string]any
		want   string
	}{
		{"rand.pick", map[string]any{"in": []any{}}, "rand.pick: `in` is an empty list, and rand.pick needs at least one item: there is nothing to pick from"},
		{"list.first", map[string]any{"in": []any{1}, "n": 900}, "list.first: `n` is 900, out of its range (at most 500)"},
		{"num.add", map[string]any{"a": "x", "b": 1}, "num.add: `a` takes a number, not the text \"x\""},
		{"list.sort", map[string]any{"in": []any{}}, "list.sort: `field` is missing: it takes text"},
	} {
		err := h.Check(c.verb, c.params)
		var pe *ParamError
		if !errors.As(err, &pe) || err.Error() != c.want {
			t.Errorf("%s: %v\nwant %s", c.verb, err, c.want)
		}
	}
}

// Two plugins can share an entity kind (a "check" anything can report) when they declare it
// the same way; declared differently, it is still refused.
func TestSharedEntity(t *testing.T) {
	m := func(name, label string) []byte {
		return []byte(`name: "` + name + `", version: "0.1.0"
entities: check: {label: "` + label + `", state: "status"}
verbs: "` + name + `.list": {tier: "read", result: "check", shape: "list", items: "checks", params: {}}`)
	}
	if _, err := NewCatalog(Facts{}, m("disks", "name"), m("services", "name")); err != nil {
		t.Fatalf("the same entity twice: %v", err)
	}
	if _, err := NewCatalog(Facts{}, m("disks", "name"), m("services", "title")); err == nil || !strings.Contains(err.Error(), "entity check") {
		t.Fatalf("a different entity of the same name: %v", err)
	}
}
