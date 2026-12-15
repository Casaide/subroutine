package routine

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

const addToWatchList = `
// Add to watch list: on every film, adds it to my own watch list.
name:  "add-to-watch-list"
title: "Add to watch list"
on:    "media"
item:  "film"
steps: [
	{call: "task.create", with: {list: "Dominic/Watch list", title: "${film.title} (${film.year})", attrs: media: "$film.id"}},
]
`

// A routine on an entity is offered on its items: the item is its param, read whole.
func TestItemRoutine(t *testing.T) {
	r := load(t, addToWatchList)
	if r.On != "media" || r.Item != "film" {
		t.Fatalf("on %q item %q", r.On, r.Item)
	}
	f := &fake{}
	film := map[string]any{"id": "8f3a", "title": "Dune", "year": 2021}
	if err := r.Run(context.Background(), map[string]any{"film": film}, f); err != nil {
		t.Fatal(err)
	}
	want := []string{"task.create map[attrs:map[media:8f3a] list:Dominic/Watch list title:Dune (2021)]"}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %q", f.calls)
	}
	if err := r.Run(context.Background(), nil, &fake{}); err == nil || !strings.Contains(err.Error(), "film") {
		t.Fatalf("run without its item: %v", err)
	}
}

func TestItemRoutineRefused(t *testing.T) {
	for name, src := range map[string]string{
		"on without item": `name: "x", title: "X", on: "media", steps: [{call: "task.list"}]`,
		"item without on": `name: "x", title: "X", item: "film", steps: [{call: "task.list"}]`,
		"item is a param": `name: "x", title: "X", on: "media", item: "film", params: film: string, steps: [{call: "task.list"}]`,
		"no such entity":  `name: "x", title: "X", on: "Media", item: "film", steps: [{call: "task.list"}]`,
	} {
		if _, err := catalog(t).Load([]byte(src)); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

const watchListFilter = `
// Watch list: narrows a list of media to what is on my watch list.
name:  "watch-list"
title: "Watch list"
place: "filter"
on:    "media"
steps: [{call: "task.list", with: lists: ["Dominic/Watch list"], as: "list"}]
ids: "$list.tasks.*.attrs.media"
`

// A filter routine gives the ids of the items it keeps; * reads a field of every item of a
// list, leaving out those without it.
func TestFilterRoutine(t *testing.T) {
	r := load(t, watchListFilter)
	f := &fake{results: map[string]any{"task.list": map[string]any{"tasks": []any{
		map[string]any{"title": "Dune", "attrs": map[string]any{"media": "8f3a"}},
		map[string]any{"title": "Milk"},
		map[string]any{"title": "Her", "attrs": map[string]any{"media": "77c1"}},
	}}}}
	ids, err := r.Ids(context.Background(), nil, f)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []string{"8f3a", "77c1"}) {
		t.Fatalf("ids %q", ids)
	}
}

func TestFilterRoutineRefused(t *testing.T) {
	for name, src := range map[string]string{
		"no ids":        `name: "x", title: "X", place: "filter", on: "media", steps: [{call: "task.list", as: "l"}]`,
		"no on":         `name: "x", title: "X", place: "filter", ids: "$l.tasks.*.id", steps: [{call: "task.list", as: "l"}]`,
		"ids not found": `name: "x", title: "X", place: "filter", on: "media", ids: "$m.tasks.*.id", steps: [{call: "task.list", as: "l"}]`,
	} {
		if _, err := catalog(t).Load([]byte(src)); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

// until names the filter whose items a press is done for; only a press has it.
func TestUntil(t *testing.T) {
	r := load(t, `name: "x", title: "X", on: "media", item: "film", until: "watch-list", steps: [{call: "task.list"}]`)
	if r.Until != "watch-list" {
		t.Fatalf("until %q", r.Until)
	}
	if _, err := catalog(t).Load([]byte(`name: "x", title: "X", place: "station", until: "watch-list", steps: [{call: "task.list"}]`)); err == nil {
		t.Fatal("until on a routine that isn't pressed on an item")
	}
}
