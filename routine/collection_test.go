package routine

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// A collection is one routine for a set of items kept somewhere: how it is read, which ids
// it holds, how one is added and how one is taken off. A card offers Add or shows it is on,
// and lists narrow to it, all from this one file.
const watchList = `
name:  "watch-list"
title: "Watch list"
place: "collection"
on:    "media"
item:  "film"
steps: [{call: "task.list", with: lists: ["Ana/Watch list"], as: "list"}]
ids:   "$list.tasks.*.attrs.media"
add: [{call: "task.create", with: {list: "Ana/Watch list", title: "${film.title}", attrs: media: "$film.id"}}]
remove: [{call: "task.complete", with: id: "$entry.id"}]
`

func TestCollection(t *testing.T) {
	r := load(t, watchList)
	f := &fake{results: map[string]any{"task.list": map[string]any{"tasks": []any{
		map[string]any{"id": "Ana/Watch list:1", "title": "Dune", "attrs": map[string]any{"media": "8f3a"}},
		map[string]any{"id": "Ana/Watch list:2", "title": "a note"},
	}}}}
	ids, err := r.Ids(context.Background(), nil, f)
	if err != nil || !reflect.DeepEqual(ids, []string{"8f3a"}) {
		t.Fatalf("ids %v %v", ids, err)
	}
	film := map[string]any{"id": "8f3a", "title": "Dune"}
	if err := r.Add(context.Background(), film, f); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove(context.Background(), film, f); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"task.list map[lists:[Ana/Watch list]]",
		"task.create map[attrs:map[media:8f3a] list:Ana/Watch list title:Dune]",
		"task.list map[lists:[Ana/Watch list]]",
		"task.complete map[id:Ana/Watch list:1]",
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls\n%q", f.calls)
	}
	if err := r.Remove(context.Background(), map[string]any{"id": "nope"}, f); err == nil || !strings.Contains(err.Error(), "not on") {
		t.Fatalf("removing one that isn't on: %v", err)
	}
}

func TestCollectionRefused(t *testing.T) {
	for name, src := range map[string]string{
		"no add":           strings.Replace(watchList, `add: [{call: "task.create", with: {list: "Ana/Watch list", title: "${film.title}", attrs: media: "$film.id"}}]`, "", 1),
		"no *":             strings.Replace(watchList, `"$list.tasks.*.attrs.media"`, `"$list.tasks"`, 1),
		"remove reads $x":  strings.Replace(watchList, `"$entry.id"`, `"$x.id"`, 1),
		"add on a station": strings.Replace(watchList, `place: "collection"`, `place: "station"`, 1),
	} {
		if _, err := catalog(t).Load([]byte(src)); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}
