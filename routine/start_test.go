package routine

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"
)

const watchSrc = `
name:  "nearly-full"
title: "Disk nearly full"
start: every: "15m"
steps: [
	{call: "volume.list", as: "vols"},
	{each: "$vols.volumes", as: "vol", do: [
		{if: {value: "$vol.percent", op: ">", than: 90}, once: "$vol.label", then: [
			{call: "task.create", with: {title: "Free space on ${vol.label}", list: "House"}},
		]},
	]},
]
`

// A routine that starts by itself says how often.
func TestStartEvery(t *testing.T) {
	r := load(t, watchSrc)
	if r.Every != 15*time.Minute {
		t.Errorf("every = %v", r.Every)
	}
	for _, bad := range []string{`"0m"`, `"15"`, `"1w"`} {
		src := `name: "x", title: "X", start: every: ` + bad + `, steps: [{call: "volume.list"}]`
		if _, err := catalog(t).Load([]byte(src)); err == nil {
			t.Errorf("start every %s loaded", bad)
		}
	}
}

// once: a branch runs when its condition turns true for that key, not again while it stays
// true, and again after it has cleared.
func TestOnce(t *testing.T) {
	r := load(t, watchSrc)
	mem := NewMemory()
	ctx := WithMemory(context.Background(), mem)
	run := func(films float64) []string {
		f := &fake{results: map[string]any{"volume.list": map[string]any{"volumes": []any{
			map[string]any{"label": "Films", "percent": films}, map[string]any{"label": "System", "percent": 40},
		}}}}
		if err := r.Run(ctx, nil, f); err != nil {
			t.Fatal(err)
		}
		return f.calls[1:]
	}
	told := []string{"task.create map[list:House title:Free space on Films]"}
	if got := run(94); !reflect.DeepEqual(got, told) {
		t.Errorf("first run: %q", got)
	}
	if got := run(95); len(got) != 0 {
		t.Errorf("still full, told again: %q", got)
	}
	run(60)
	if got := run(93); !reflect.DeepEqual(got, told) {
		t.Errorf("full again after clearing: %q", got)
	}
	// with no memory (a try) once is a plain if
	plain := &fake{results: map[string]any{"volume.list": map[string]any{"volumes": []any{map[string]any{"label": "Films", "percent": 99.0}}}}}
	r.Run(context.Background(), nil, plain)
	r.Run(context.Background(), nil, plain)
	if len(plain.calls) != 4 {
		t.Errorf("without memory: %q", plain.calls)
	}
}

// once is only for an if.
func TestOnceOnlyOnIf(t *testing.T) {
	src := `name: "x", title: "X", steps: [{call: "volume.list", once: "$x"}]`
	if _, err := catalog(t).Load([]byte(src)); err == nil {
		t.Error("once on a call loaded")
	}
}

// While a once condition stays true, neither branch runs: else is for when it doesn't hold.
func TestOnceKeepsElseForFalse(t *testing.T) {
	src := `name: "x", title: "X", steps: [
		{call: "volume.list", as: "vols"},
		{if: {value: "$vols.volumes", op: "notEmpty"}, once: "$vols.volumes", then: [{call: "task.create", with: {title: "a", list: "House"}}],
		 else: [{call: "task.create", with: {title: "b", list: "House"}}]},
	]`
	r := load(t, src)
	ctx := WithMemory(context.Background(), NewMemory())
	f := &fake{results: map[string]any{"volume.list": map[string]any{"volumes": []any{"v"}}}}
	r.Run(ctx, nil, f)
	r.Run(ctx, nil, f)
	if len(f.calls) != 3 {
		t.Errorf("calls: %q", f.calls)
	}
}

// A once key clears whenever it isn't found holding on a run: an outer check failing, or
// the item gone from the list, counts as cleared.
func TestOnceClearsWhenNotReached(t *testing.T) {
	src := `name: "x", title: "X", steps: [
		{call: "volume.list", as: "vols"},
		{each: "$vols.volumes", as: "vol", do: [
			{if: {value: "$vol.percent", op: ">", than: 50}, then: [
				{if: {value: "$vol.percent", op: ">", than: 90}, once: "$vol.label", then: [{call: "task.create", with: {title: "$vol.label", list: "House"}}]},
			]},
		]},
	]`
	r := load(t, src)
	ctx := WithMemory(context.Background(), NewMemory())
	run := func(vols ...any) int {
		f := &fake{results: map[string]any{"volume.list": map[string]any{"volumes": append([]any{}, vols...)}}}
		if err := r.Run(ctx, nil, f); err != nil {
			t.Fatal(err)
		}
		return len(f.calls) - 1
	}
	films := func(p float64) any { return map[string]any{"label": "Films", "percent": p} }
	if n := run(films(95)); n != 1 {
		t.Fatalf("first: %d", n)
	}
	run(films(40)) // the outer check fails: the inner is never reached
	if n := run(films(95)); n != 1 {
		t.Errorf("after the outer check failed: %d", n)
	}
	run() // gone from the list
	if n := run(films(95)); n != 1 {
		t.Errorf("after it was gone: %d", n)
	}
}

// for N, on an if, takes then only once the condition has held on N runs in a row: "down
// for 2 checks", so one missed answer tells no one. A run where it doesn't hold starts the
// count again. With once too, it tells once when the count is reached. With no memory (a
// try) it is a plain if.
func TestForNRuns(t *testing.T) {
	src := `name: "x", title: "X", steps: [
		{call: "volume.list", as: "vols"},
		{if: {value: "$vols.volumes", op: "notEmpty"}, for: 2, once: "$vols.volumes", then: [{call: "task.create", with: {title: "down", list: "House"}}]},
	]`
	r := load(t, src)
	ctx := WithMemory(context.Background(), NewMemory())
	run := func(down bool) int {
		vols := []any{}
		if down {
			vols = append(vols, "v")
		}
		f := &fake{results: map[string]any{"volume.list": map[string]any{"volumes": vols}}}
		if err := r.Run(ctx, nil, f); err != nil {
			t.Fatal(err)
		}
		return len(f.calls) - 1
	}
	for i, c := range []struct {
		down bool
		told int
	}{{true, 0}, {false, 0}, {true, 0}, {true, 1}, {true, 0}, {false, 0}, {true, 0}, {true, 1}} {
		if got := run(c.down); got != c.told {
			t.Errorf("run %d (down %v): told %d times, want %d", i+1, c.down, got, c.told)
		}
	}
	f := &fake{results: map[string]any{"volume.list": map[string]any{"volumes": []any{"v"}}}}
	r.Run(context.Background(), nil, f)
	if len(f.calls) != 2 {
		t.Errorf("without memory: %q", f.calls)
	}
	for _, bad := range []string{
		`name: "x", title: "X", steps: [{call: "volume.list", for: 2}]`,
		`name: "x", title: "X", steps: [{if: {value: 1, op: ">", than: 0}, for: 1, then: []}]`,
	} {
		if _, err := catalog(t).Load([]byte(bad)); err == nil {
			t.Errorf("loaded: %s", bad)
		}
	}
}

// A routine can start at a time of day, on some days; only one start may run it, and days
// need a time.
func TestStartAt(t *testing.T) {
	r := load(t, `name: "morning", title: "Morning", start: {at: "7:30", days: "weekdays"}, steps: [{call: "volume.list"}]`)
	if r.At != "7:30" || r.Days != "weekdays" {
		t.Errorf("at %q days %q", r.At, r.Days)
	}
	if p := r.Pseudo(); !strings.HasPrefix(p, "time.at 7:30 weekdays › ") {
		t.Errorf("pseudo: %s", p)
	}
	for _, bad := range []string{`{at: "24:00"}`, `{at: "7.30"}`, `{at: "7:30", days: "someday"}`, `{days: "weekdays"}`, `{at: "7:30", every: "1d"}`} {
		src := `name: "x", title: "X", start: ` + bad + `, steps: [{call: "volume.list"}]`
		if _, err := catalog(t).Load([]byte(src)); err == nil {
			t.Errorf("start %s loaded", bad)
		}
	}
}
