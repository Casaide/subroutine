package routine

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

const benchSrc = `
name:  "bench"
title: "Bench"
on:    "media"
item:  "media"
steps: [
	{call: "media.latest", with: limit: 1, as: "new"},
	{call: "task.create", with: {title: "${new.media.0.title} after ${media.title}"}, as: "made"},
	{call: "task.list", with: lists: ["${made.list}"], as: "list"},
]
`

// On the bench reads run as soon as they can; an act runs only when it is the one asked
// for, and what needs its result waits for it.
func TestBench(t *testing.T) {
	r := load(t, benchSrc)
	f := &fake{results: map[string]any{
		"media.latest": map[string]any{"media": []any{map[string]any{"title": "Her"}}},
		"task.create":  map[string]any{"list": "Inbox"},
		"task.list":    map[string]any{"tasks": []any{}},
	}}
	film := map[string]any{"media": map[string]any{"title": "Dune"}}
	out := r.Bench(context.Background(), film, f, -1)
	if len(out) != 3 || !out[0].Ran || out[1].Ran || out[2].Ran {
		t.Fatalf("outcomes %+v", out)
	}
	if out[1].With["title"] != "Her after Dune" || out[2].Err == nil || !strings.Contains(out[2].Err.Error(), "step 2") {
		t.Fatalf("act %+v, after it %+v", out[1], out[2])
	}
	if !reflect.DeepEqual(f.calls, []string{"media.latest map[limit:1]"}) {
		t.Fatalf("calls %q", f.calls)
	}
	f.calls = nil
	out = r.Bench(context.Background(), film, f, 1)
	if !out[1].Ran || !out[2].Ran || len(f.calls) != 3 || f.calls[1] != "task.create map[title:Her after Dune]" {
		t.Fatalf("running the act: %+v %q", out, f.calls)
	}
}
