package routine

import (
	"reflect"
	"testing"
)

// Lint finds what loads and runs but is likely a mistake, each said on its step.
func TestLint(t *testing.T) {
	cases := []struct {
		name, src string
		want      []string
	}{
		{"clean", watchSrc, nil},
		{"after stop", `name: "x", title: "X", steps: [
			{call: "volume.list", as: "v"},
			{if: {value: "$v.full", op: "==", than: true}, then: [{stop: true}, {call: "task.create", with: {title: "a"}}]},
		]`, []string{"steps.1.then.1: never runs: the step before it ends the routine"}},
		{"after give", `name: "x", title: "X", steps: [{give: 1}, {call: "volume.list"}]`,
			[]string{"steps.1: never runs: the step before it ends the routine"}},
		{"unread", `name: "x", title: "X", steps: [{call: "volume.list", as: "v"}, {call: "task.list"}]`,
			[]string{"steps.0: $v is never read"}},
		{"last result is the answer", `name: "x", title: "X", steps: [{call: "volume.list", as: "v"}]`, nil},
		{"repeat reads nothing", `name: "x", title: "X", steps: [
			{set: "n", to: 1},
			{repeat: [{set: "m", to: "$n"}], until: {value: "$m", op: ">", than: 3}},
		]`, []string{"steps.1: the repeat reads nothing from the world, so its until never changes: only the step budget ends it"}},
		{"tells every time", `name: "x", title: "X", start: every: "5m", steps: [
			{call: "volume.list", as: "v"},
			{if: {value: "$v.full", op: "==", than: true}, then: [{call: "task.create", with: {title: "full"}}]},
		]`, []string{"steps.1: acts every 5m while this holds: add once to act when it turns true"}},
		{"by hand is fine", `name: "x", title: "X", steps: [
			{call: "volume.list", as: "v"},
			{if: {value: "$v.full", op: "==", than: true}, then: [{call: "task.create", with: {title: "full"}}]},
		]`, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, w := range load(t, c.src).Lint() {
				got = append(got, w.String())
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

// A routine that runs itself with nothing around it to stop never ends; under an if it can.
func TestLintEndlessRecursion(t *testing.T) {
	set, err := catalog(t).LoadSet(map[string][]byte{
		"loop.cue": []byte(`name: "loop", title: "Loop", steps: [{run: "loop"}]`),
		"down.cue": []byte(`name: "down", title: "Down", steps: [
			{call: "volume.list", as: "v"},
			{if: {value: "$v.full", op: "==", than: true}, then: [{run: "down"}]},
		]`),
		"base.cue": []byte(`name: "base", title: "Base", steps: [
			{call: "volume.list", as: "v"},
			{if: {value: "$v.full", op: "==", than: true}, then: [{give: 1}]},
			{run: "base"},
		]`),
	})
	if err != nil {
		t.Fatal(err)
	}
	got := set.Get("loop").Lint()
	if len(got) != 1 || got[0].String() != "steps.0: runs itself every time, so it never ends: put it under an if" {
		t.Errorf("loop: %q", got)
	}
	for _, n := range []string{"down", "base"} {
		if got := set.Get(n).Lint(); len(got) != 0 {
			t.Errorf("%s: %q", n, got)
		}
	}
}
