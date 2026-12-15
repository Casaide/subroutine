package routine

import (
	"strings"
	"testing"
)

// A press made on the phone is written as a routine a person could have written: on the
// entity, its steps one line each, checked like any other.
func TestMakePress(t *testing.T) {
	r, err := catalog(t).MakePress(Made{Title: "Add to watch list", On: "media", Steps: []Press{
		{Verb: "task.create", With: map[string]any{"list": "Dominic/Watch list", "title": "${media.title} (${media.year})", "attrs": map[string]any{"media": "$media.id"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := r.Bytes()
	want := `// Add to watch list: a press on every media, made in Helm.
name:  "add-to-watch-list"
title: "Add to watch list"
on:    "media"
item:  "media"
steps: [
	{call: "task.create", with: {attrs: {media: "$media.id"}, list: "Dominic/Watch list", title: "${media.title} (${media.year})"}},
]
`
	if string(b) != want {
		t.Fatalf("got\n%s\nwant\n%s", b, want)
	}
	if r.Name != "add-to-watch-list" || r.On != "media" || r.Item != "media" {
		t.Fatalf("%+v", r)
	}
}

func TestMakeFilter(t *testing.T) {
	r, err := catalog(t).MakeFilter(Made{Title: "Watch list", On: "media", Steps: []Press{
		{Verb: "task.list", With: map[string]any{"lists": []any{"Dominic/Watch list"}}, As: "list"},
	}, IDs: "$list.tasks.*.attrs.media"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := r.Bytes()
	if !strings.Contains(string(b), `place: "filter"`) || !strings.Contains(string(b), `ids: "$list.tasks.*.attrs.media"`) || r.Place != "filter" {
		t.Fatalf("%s", b)
	}
}

// What can't run can't be made: a param the verb refuses, a name nothing gives.
func TestMakeRefused(t *testing.T) {
	c := catalog(t)
	for name, m := range map[string]Made{
		"no title":            {On: "media", Steps: []Press{{Verb: "task.create", With: map[string]any{"title": "x"}}}},
		"no steps":            {Title: "X", On: "media"},
		"missing":             {Title: "X", On: "media", Steps: []Press{{Verb: "task.create", With: map[string]any{"list": "W"}}}},
		"out of scope":        {Title: "X", On: "media", Steps: []Press{{Verb: "task.create", With: map[string]any{"title": "$film.title"}}}},
		"a name only symbols": {Title: "!!", On: "media", Steps: []Press{{Verb: "task.create", With: map[string]any{"title": "x"}}}},
	} {
		if _, err := c.MakePress(m); err == nil {
			t.Errorf("%s: made", name)
		}
	}
}

// A routine with no item is reached from Routines.
func TestMakeRoutine(t *testing.T) {
	r, err := catalog(t).MakeRoutine(Made{Title: "Newest", Steps: []Press{{Verb: "media.latest", With: map[string]any{"limit": 1}, As: "new"}}})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := r.Bytes(); r.On != "" || r.Place != "" || !strings.Contains(string(b), "// Newest: a routine, made in Helm.") {
		t.Fatalf("%s", b)
	}
}

// A press made with until is done for the items of that filter.
func TestMakeUntil(t *testing.T) {
	r, err := catalog(t).MakePress(Made{Title: "Add", On: "media", Until: "watch-list", Steps: []Press{{Verb: "task.create", With: map[string]any{"title": "${media.title}"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := r.Bytes(); r.Until != "watch-list" || !strings.Contains(string(b), `until: "watch-list"`) {
		t.Fatalf("%s", b)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"Add to watch list": "add-to-watch-list", "  Play: Dune!! ": "play-dune", "2nd go": "r-2nd-go"} {
		if got := Slug(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
