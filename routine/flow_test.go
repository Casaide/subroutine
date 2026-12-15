package routine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// counting answers volume.list with full: true from the nth call on, and fails task.list.
type counting struct {
	n, at int
	calls []string
}

func (c *counting) Call(_ context.Context, verb string, params map[string]any) (any, error) {
	c.calls = append(c.calls, fmt.Sprintf("%s %v", verb, params))
	switch verb {
	case "task.list":
		return nil, errors.New("notes are away")
	case "volume.list":
		c.n++
		return map[string]any{"full": c.n >= c.at, "volumes": []any{}}, nil
	}
	return nil, nil
}

// repeat runs its steps until its condition holds.
func TestRepeat(t *testing.T) {
	r := load(t, `name: "x", title: "X", steps: [
		{repeat: [{call: "volume.list", as: "v"}], until: {value: "$v.full", op: "==", than: true}},
	]`)
	c := &counting{at: 3}
	if err := r.Run(context.Background(), nil, c); err != nil {
		t.Fatal(err)
	}
	if len(c.calls) != 3 {
		t.Errorf("calls: %q", c.calls)
	}
}

// stop ends the whole routine, from however deep it is.
func TestStop(t *testing.T) {
	r := load(t, `name: "x", title: "X", steps: [
		{call: "volume.list", as: "v"},
		{if: {value: "$v.volumes", op: "empty"}, then: [{stop: true}]},
		{call: "volume.list"},
	]`)
	c := &counting{at: 9}
	if err := r.Run(context.Background(), nil, c); err != nil {
		t.Fatal(err)
	}
	if len(c.calls) != 1 {
		t.Errorf("calls: %q", c.calls)
	}
}

// try catches a failure: catch runs with $error, and the routine carries on.
func TestTry(t *testing.T) {
	r := load(t, `name: "x", title: "X", steps: [
		{try: [{call: "task.list"}], catch: [{call: "task.create", with: {title: "$error", list: "House"}}]},
		{call: "volume.list"},
	]`)
	c := &counting{at: 9}
	if err := r.Run(context.Background(), nil, c); err != nil {
		t.Fatal(err)
	}
	if len(c.calls) != 3 || !strings.Contains(c.calls[1], "notes are away") {
		t.Errorf("calls: %q", c.calls)
	}
}

// Every run has a step budget: a loop that never ends stops with a clear word.
func TestBudget(t *testing.T) {
	r := load(t, `name: "x", title: "X", steps: [
		{repeat: [{call: "volume.list", as: "v"}], until: {value: "$v.full", op: "==", than: true}},
	]`)
	c := &counting{at: 1 << 30}
	err := r.Run(WithBudget(context.Background(), 50), nil, c)
	if !errors.Is(err, ErrBudget) || len(c.calls) > 50 {
		t.Errorf("err = %v after %d calls", err, len(c.calls))
	}
}

// The parts of a flow are checked like any other: stop alone, catch only with try, until
// only with repeat.
func TestFlowChecked(t *testing.T) {
	for _, src := range []string{
		`name: "x", title: "X", steps: [{stop: false}]`,
		`name: "x", title: "X", steps: [{call: "volume.list", catch: []}]`,
		`name: "x", title: "X", steps: [{call: "volume.list", until: {value: 1, op: "==", than: 1}}]`,
		`name: "x", title: "X", steps: [{repeat: [{call: "volume.list"}]}]`,
	} {
		if _, err := catalog(t).Load([]byte(src)); err == nil {
			t.Errorf("loaded: %s", src)
		}
	}
}

// A watcher is told what each step did, by its path.
func TestWatch(t *testing.T) {
	r := load(t, `name: "x", title: "X", steps: [
		{call: "volume.list", as: "v"},
		{if: {value: "$v.full", op: "==", than: true}, then: [{set: "n", to: 1}], else: [{set: "n", to: 2}]},
		{each: "$v.volumes", as: "vol", do: []},
	]`)
	var got []string
	ctx := WithWatch(context.Background(), func(s Seen) {
		got = append(got, fmt.Sprintf("%s %s %v %s", s.Path, s.Verb, s.Value, s.Branch))
	})
	if err := r.Run(ctx, nil, &counting{at: 1}); err != nil {
		t.Fatal(err)
	}
	want := []string{"steps.0 volume.list map[full:true volumes:[]] ", "steps.1  <nil> then", "steps.1.then.0  1 ", "steps.2  0 "}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
