package sim

import (
	"context"
	"errors"
	"testing"

	"github.com/casaide/subroutine/sim/check"
	"github.com/casaide/subroutine/sim/trace"
)

func rule(t *testing.T, id, src string) check.Rule {
	t.Helper()
	c, err := check.Parse(src, 1)
	if err != nil {
		t.Fatal(err)
	}
	return check.Rule{ID: id, Title: id, Check: c}
}

// playNewest is a program in the shape a routine runner gives every program:
// it records each step, calls through the caller, and stops when a step fails.
// guarded checks the player is on before playing.
func playNewest(guarded bool) ProgramFunc {
	return func(ctx context.Context, c Caller) error {
		rec := trace.RecorderFrom(ctx)
		step := func(verb string, params map[string]any) (any, error) {
			ref := rec.Emit("program", "step.called", map[string]any{"verb": verb, "with": params})
			out, err := c.Call(trace.WithCause(ctx, ref), verb, params)
			if err != nil {
				rec.Emit("program", "step.failed", map[string]any{"verb": verb, "error": err.Error()}, ref)
				rec.Emit("program", "routine.stopped", map[string]any{"reason": err.Error()})
				return nil, err
			}
			return out, nil
		}
		if guarded {
			st, err := step("media.status", map[string]any{"target": "tv"})
			if err != nil {
				return err
			}
			if st.(map[string]any)["power"] != "on" {
				rec.Emit("program", "routine.stopped", map[string]any{"reason": "tv is off"})
				return nil
			}
		}
		_, err := step("media.play", map[string]any{"target": "tv", "id": "newest"})
		return err
	}
}

func situations() []Situation {
	return []Situation{
		{Name: "calm", Title: "Everything works", Setup: func(w *World) error { return w.Add(player("tv")) }},
		{Name: "tv-offline", Title: "The TV goes offline at a moment the seed picks", Setup: func(w *World) error {
			if err := w.Add(player("tv")); err != nil {
				return err
			}
			w.After(w.Rand.Int(0, 1), Fault{Kind: Offline, Twin: "tv"})
			return nil
		}},
	}
}

var offlineRules = []string{
	"forall fault.offline {twin: $t} on sim:\n  never twin.called {verb: media.play} on $t until fault.cleared {twin: $t, kind: offline}",
	"forall step.failed {verb: $v}:\n  expect routine.stopped {reason: _}",
}

func TestRehearseFindsTheMissingGuard(t *testing.T) {
	rules := []check.Rule{rule(t, "OFF-01", offlineRules[0]), rule(t, "OFF-02", offlineRules[1])}
	rep, err := Rehearse(context.Background(), playNewest(false), situations(), rules, Options{Seeds: Seeds(10)})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Green() {
		t.Fatal("an unguarded play should not be green")
	}
	v := rep.Verdicts[0]
	if v.Status != check.NotMet || v.Failures[0].Scenario != "tv-offline" {
		t.Fatalf("OFF-01 = %+v", v)
	}
	if rep.Verdicts[1].Status != check.Met {
		t.Fatalf("OFF-02 = %+v", rep.Verdicts[1])
	}
	if len(rep.Runs) != 20 {
		t.Fatalf("runs = %d, want 2 situations x 10 seeds", len(rep.Runs))
	}
}

func TestRehearseIsDeterministic(t *testing.T) {
	a, _ := Rehearse(context.Background(), playNewest(true), situations(), nil, Options{Seeds: []int{3}})
	b, _ := Rehearse(context.Background(), playNewest(true), situations(), nil, Options{Seeds: []int{3}})
	for i := range a.Runs {
		if trace.StrictHash(a.Runs[i].Events) != trace.StrictHash(b.Runs[i].Events) {
			t.Fatalf("run %d differs between two rehearsals of the same seed", i)
		}
	}
}

func TestAProgramThatPanicsCrashesItsRun(t *testing.T) {
	boom := ProgramFunc(func(ctx context.Context, c Caller) error { panic("boom") })
	rep, err := Rehearse(context.Background(), boom, situations()[:1], []check.Rule{rule(t, "R", "expect step.called")}, Options{Seeds: []int{1}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Runs[0].Crashed != "panic: boom" || rep.Verdicts[0].Status != check.NotMet {
		t.Fatalf("run %+v verdict %+v", rep.Runs[0], rep.Verdicts[0])
	}
}

func TestAProgramThatNeverStopsIsStuck(t *testing.T) {
	loop := ProgramFunc(func(ctx context.Context, c Caller) error {
		for {
			if _, err := c.Call(ctx, "media.status", nil); err != nil {
				return err
			}
		}
	})
	rep, _ := Rehearse(context.Background(), loop, situations()[:1], nil, Options{Seeds: []int{1}, MaxCalls: 50})
	if rep.Runs[0].Crashed != "stuck: more than 50 calls" {
		t.Fatalf("crashed = %q", rep.Runs[0].Crashed)
	}
}

func TestASituationThatCannotBeSetUpIsAnError(t *testing.T) {
	bad := []Situation{{Name: "bad", Setup: func(w *World) error { return errors.New("no snapshot") }}}
	if _, err := Rehearse(context.Background(), playNewest(true), bad, nil, Options{Seeds: []int{1}}); err == nil {
		t.Fatal("want an error")
	}
}
