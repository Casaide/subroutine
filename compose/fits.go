package compose

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/casaide/subroutine/routine"
)

// Name is a name in scope at the cursor: what an earlier step called its result, or the
// item of an each the cursor is inside.
type Name struct {
	Name   string
	Verb   string // the call that gave it, if one did
	Entity string // what it is (or, for an item, what it is one of)
	Items  string // a list result's field holding its items
	Item   bool   // the item of an each
}

// Scope is every name the cursor can read, in the order they came.
func (d Draft) Scope(cat *routine.Catalog, cursor string) []Name {
	var out []Name
	byName := map[string]Name{}
	add := func(n Name) {
		if n.Name == "" {
			return
		}
		out = slices.DeleteFunc(out, func(o Name) bool { return o.Name == n.Name })
		out = append(out, n)
		byName[n.Name] = n
	}
	var outputs func(s Step)
	outputs = func(s Step) {
		switch {
		case s["call"] != nil:
			id, _ := s["call"].(string)
			as, _ := s["as"].(string)
			vb, _ := cat.Verb(id)
			ent := vb.Result
			if ent == "" { // a list part: its items are what came in
				with, _ := s["with"].(map[string]any)
				in, _ := with["in"].(string)
				root, _, _ := strings.Cut(strings.TrimPrefix(in, "$"), ".")
				ent = byName[root].Entity
			}
			add(Name{Name: as, Verb: id, Entity: ent, Items: vb.Items})
		case s["run"] != nil:
			as, _ := s["as"].(string)
			add(Name{Name: as})
		case s["set"] != nil:
			n, _ := s["set"].(string)
			add(Name{Name: n})
		case s["repeat"] != nil:
			for _, x := range s["repeat"].([]any) {
				if m, ok := x.(map[string]any); ok {
					outputs(m)
				}
			}
		}
	}
	for _, p := range d.Params { // what the routine is given
		add(Name{Name: p})
	}
	if d.On != "" { // the item it was pressed on
		add(Name{Name: cmpOr(d.Item, "item"), Entity: d.On, Item: true})
	}
	parts := split(cursor)
	list := d.Steps
	for i := 0; i < len(parts); i += 2 {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			break
		}
		for j := 0; j < n && j < len(list); j++ {
			if m, ok := list[j].(map[string]any); ok {
				outputs(m)
			}
		}
		if i+1 >= len(parts) || n >= len(list) {
			break
		}
		s, _ := list[n].(map[string]any)
		switch parts[i+1] {
		case "do":
			src, _ := s["each"].(string)
			as, _ := s["as"].(string)
			root, _, _ := strings.Cut(strings.TrimPrefix(src, "$"), ".")
			add(Name{Name: as, Entity: byName[root].Entity, Item: true})
		case "catch":
			add(Name{Name: "error"})
		}
		list, _ = s[parts[i+1]].([]any)
	}
	return out
}

// Key is one press that fits at the cursor: what it puts in, and how it is labelled.
type Key struct {
	ID   string // "volume.list", "flow.if", "my.bedtime", "time.every"
	Cat  string // "volume"
	Fn   string // "list"
	Note string // a word over it: the verb's title
	Hue  string // what it works on: its category, "flow" or "my"
	// Group is the family it is offered under as one key: "logic" (flow, var), "my" (the
	// person's own), else what the catalog says (the adapter's group, or its category).
	Group string
	Step  Step // what it inserts; nil for time.every, which starts the routine instead
	rank  int
}

// Fits are the presses that fit at the cursor, likeliest first: what works on an item in
// scope, then what takes the step before's list, the step before's own kind, flow, the
// person's own routines, and every other verb they may call. may says which verbs they
// may call; mine are their own routines by name.
func (d Draft) Fits(cat *routine.Catalog, cursor string, may func(verb string) bool, mine []string) []Key {
	scope := d.Scope(cat, cursor)
	var last *Name
	if len(scope) > 0 {
		last = &scope[len(scope)-1]
	}
	taken := map[string]bool{}
	for _, n := range scope {
		taken[n.Name] = true
	}
	for _, n := range d.names() {
		taken[n] = true
	}
	fresh := func(base string) string {
		base = cmp.Or(strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, base), "it")
		if !taken[base] {
			return base
		}
		for i := 2; ; i++ {
			if n := base + strconv.Itoa(i); !taken[n] {
				return n
			}
		}
	}
	var keys []Key
	seen := map[string]bool{}
	put := func(k Key) {
		if seen[k.ID] {
			return
		}
		if vb, ok := cat.Verb(k.ID); ok && strings.HasSuffix(k.ID, ".check") && vb.Title == k.ID { // an adapter's is-it-there probe, not a press
			return
		}
		seen[k.ID] = true
		c, f, _ := strings.Cut(k.ID, ".")
		k.Cat, k.Fn = c, f
		if k.Hue == "" {
			k.Hue = c
		}
		switch {
		case k.Hue == "flow":
			k.Group = "logic"
		case k.Hue == "my":
			k.Group = "my"
		default:
			k.Group = cat.Group(k.ID)
		}
		keys = append(keys, k)
	}
	call := func(id string, rank int, with map[string]any) {
		if !may(id) {
			return
		}
		vb, ok := cat.Verb(id)
		if !ok {
			return
		}
		s := Step{"call": id}
		if len(with) > 0 {
			s["with"] = with
		}
		switch kind, fn, _ := strings.Cut(id, "."); {
		case vb.Result != "" && vb.Result != "none":
			s["as"] = fresh(cmp.Or(vb.Items, vb.Result, kind)) // a list is named for its items
		case vb.Result == "" && vb.Tier == "read":
			// a part that reads what came in (list.first, list.count): named for what it does,
			// so the step after takes what it gave, not what came before it
			s["as"] = fresh(fn)
		}
		note := strings.ToLower(vb.Title)
		if note == id { // an untitled verb: its name is on the key already
			note = ""
		}
		put(Key{ID: id, Note: note, Step: s, rank: rank})
	}
	ref := func() string {
		if last == nil {
			return ""
		}
		return "$" + last.Name
	}
	// what works on an item in scope
	for i := len(scope) - 1; i >= 0; i-- {
		n := scope[i]
		if !n.Item || n.Entity == "" {
			continue
		}
		for _, iv := range cat.ItemVerbs(n.Entity) {
			call(iv.ID, 100, map[string]any{iv.Param: "$" + n.Name + ".id"})
		}
	}
	// what takes the step before's list
	if last != nil && last.Items != "" {
		kind, _, _ := strings.Cut(last.Verb, ".")
		put(Key{ID: "flow.each", Note: "every one", Hue: "flow", rank: 95,
			Step: Step{"each": ref() + "." + last.Items, "as": fresh(cmp.Or(last.Entity, kind)), "do": []any{}}})
		for i, id := range []string{"list.where", "list.count", "list.first", "list.sort"} {
			call(id, 90-i*5, map[string]any{"in": ref() + "." + last.Items})
		}
	}
	if last != nil {
		put(Key{ID: "flow.if", Note: "only if", Hue: "flow", rank: 85,
			Step: Step{"if": map[string]any{"value": ref(), "op": "notEmpty"}, "then": []any{}}})
		kind, _, _ := strings.Cut(last.Verb, ".")
		for _, id := range cat.Verbs() {
			if kind != "" && strings.HasPrefix(id, kind+".") {
				call(id, 60, nil)
			}
		}
		put(Key{ID: "flow.give", Note: "answer", Hue: "flow", rank: 35, Step: Step{"give": ref()}})
		put(Key{ID: "var.set", Note: "name it", Hue: "flow", rank: 25, Step: Step{"set": fresh("x"), "to": ref()}})
	}
	for _, name := range mine {
		put(Key{ID: "my." + name, Note: "yours", Hue: "my", rank: 50, Step: Step{"run": name}})
	}
	if cursor == "0" || cursor == "" {
		if d.Every == "" {
			put(Key{ID: "time.every", Note: "by itself", Hue: "time", rank: 70})
		}
	}
	put(Key{ID: "flow.repeat", Note: "until", Hue: "flow", rank: 40,
		Step: Step{"repeat": []any{}, "until": map[string]any{"value": cmp.Or(ref(), "$x"), "op": "notEmpty"}}})
	put(Key{ID: "flow.try", Note: "or else", Hue: "flow", rank: 30, Step: Step{"try": []any{}, "catch": []any{}}})
	put(Key{ID: "flow.stop", Note: "done", Hue: "flow", rank: 20, Step: Step{"stop": true}})
	for _, id := range cat.Verbs() {
		vb, _ := cat.Verb(id)
		if vb.Item != "" {
			continue // offered on an item in scope
		}
		r := 30
		if vb.Tier == "act" {
			r = 28
		}
		call(id, r, nil)
	}
	slices.SortStableFunc(keys, func(a, b Key) int {
		if a.rank != b.rank {
			return b.rank - a.rank
		}
		return strings.Compare(a.ID, b.ID)
	})
	return keys
}

// names are every name the draft gives anywhere, so a new one doesn't clash.
func (d Draft) names() []string {
	var out []string
	var walk func(steps []any)
	walk = func(steps []any) {
		for _, x := range steps {
			s, _ := x.(map[string]any)
			for _, f := range []string{"as", "set"} {
				if n, ok := s[f].(string); ok {
					out = append(out, n)
				}
			}
			for _, b := range blocks {
				if inner, ok := s[b].([]any); ok {
					walk(inner)
				}
			}
		}
	}
	walk(d.Steps)
	return out
}
