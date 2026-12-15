package routine

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// fake answers verbs from canned results and records every call.
type fake struct {
	results map[string]any
	calls   []string
}

func (f *fake) Call(_ context.Context, verb string, params map[string]any) (any, error) {
	f.calls = append(f.calls, fmt.Sprintf("%s %v", verb, params))
	return f.results[verb], nil
}

func volumes() *fake {
	return &fake{results: map[string]any{
		"volume.list": map[string]any{"kind": "volumes", "volumes": []any{
			map[string]any{"label": "Films", "percent": 93.5},
			map[string]any{"label": "System", "percent": 40},
			map[string]any{"label": "TV", "percent": 90},
		}},
	}}
}

func load(t *testing.T, src string) *Routine {
	t.Helper()
	r, err := catalog(t).Load([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRunDriveCheck(t *testing.T) {
	r := load(t, string(driveCheck(t)))
	f := volumes()
	if err := r.Run(context.Background(), nil, f); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"volume.list map[]",
		"task.create map[list:House tags:[house] title:Free space on Films]",
		"task.create map[list:House tags:[house] title:Free space on TV]",
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls\n%q\nwant\n%q", f.calls, want)
	}
}

func TestRunWithArgs(t *testing.T) {
	r := load(t, string(driveCheck(t)))
	f := volumes()
	if err := r.Run(context.Background(), map[string]any{"threshold": 91}, f); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 2 || !strings.Contains(f.calls[1], "Films") {
		t.Fatalf("calls %q", f.calls)
	}
}

func TestRunRefusesBadArgs(t *testing.T) {
	r := load(t, string(driveCheck(t)))
	for args, want := range map[string]map[string]any{
		"threshold": {"threshold": 120},
		"colour":    {"colour": "red"},
	} {
		f := volumes()
		err := r.Run(context.Background(), want, f)
		if err == nil || !strings.Contains(err.Error(), args) {
			t.Fatalf("args %v: error %v", want, err)
		}
		if len(f.calls) != 0 {
			t.Fatalf("args %v: called %q", want, f.calls)
		}
	}
}

func TestRunEachStopsAtMax(t *testing.T) {
	src := strings.Replace(string(driveCheck(t)), `as: "vol", do:`, `as: "vol", max: 2, do:`, 1)
	err := load(t, src).Run(context.Background(), nil, volumes())
	if err == nil || !strings.Contains(err.Error(), "max") {
		t.Fatalf("error %v", err)
	}
}

const playOn = `name:  "play-latest"
title: "Play the newest"
params: device: #Device
steps: [
	{call: "media.latest", with: {limit: 1}, as: "new"},
	{if: {value: "$new.media", op: "empty"}, then: [
		{call: "task.create", with: {title: "Nothing new to play"}},
	], else: [
		{set: "film", to: "$new.media.0"},
		{call: "media.play", with: {id: "$film.id", device: "$device"}},
	]},
]
`

func TestRunSetIfElse(t *testing.T) {
	r := load(t, playOn)
	f := &fake{results: map[string]any{
		"media.latest": map[string]any{"kind": "media", "media": []any{map[string]any{"id": "f1", "name": "Heat"}}},
	}}
	if err := r.Run(context.Background(), map[string]any{"device": "bedroom"}, f); err != nil {
		t.Fatal(err)
	}
	want := []string{"media.latest map[limit:1]", "media.play map[device:bedroom id:f1]"}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %q", f.calls)
	}

	f = &fake{results: map[string]any{"media.latest": map[string]any{"kind": "media", "media": []any{}}}}
	if err := r.Run(context.Background(), map[string]any{"device": "bedroom"}, f); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 2 || !strings.HasPrefix(f.calls[1], "task.create") {
		t.Fatalf("calls %q", f.calls)
	}
}

func TestRunRefusesUnknownDevice(t *testing.T) {
	err := load(t, playOn).Run(context.Background(), map[string]any{"device": "kitchen"}, &fake{})
	if err == nil || !strings.Contains(err.Error(), "device") {
		t.Fatalf("error %v", err)
	}
}

// A value read at run time still has to meet the verb's constraint before the call.
func TestRunChecksEachCall(t *testing.T) {
	src := strings.Replace(playOn, `device: "$device"`, `device: "$film.name"`, 1)
	f := &fake{results: map[string]any{
		"media.latest": map[string]any{"kind": "media", "media": []any{map[string]any{"id": "f1", "name": "Heat"}}},
	}}
	err := load(t, src).Run(context.Background(), map[string]any{"device": "bedroom"}, f)
	if err == nil || !strings.Contains(err.Error(), "device") {
		t.Fatalf("error %v", err)
	}
	if len(f.calls) != 1 {
		t.Fatalf("calls %q", f.calls)
	}
}
