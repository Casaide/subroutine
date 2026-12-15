package routine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/casaide/subroutine/sim"
	"github.com/casaide/subroutine/sim/check"
	"github.com/casaide/subroutine/sim/trace"
)

// storage is a twin of a machine's volumes. Its fill levels come from the seed,
// biased to the edges of the routine's threshold, and it records which volumes
// are at or over the line as its truth.
func storage(line float64) *sim.FuncTwin {
	return &sim.FuncTwin{ID: "storage", Handlers: map[string]sim.Handler{
		"volume.list": func(w *sim.World, _ map[string]any) (any, error) {
			var vols []any
			for _, label := range []string{"Films", "TV", "System"} {
				pct := sim.Pick(w.Rand, []float64{12, line - 1, line, line + 1, 99})
				if pct >= line {
					w.Record("storage", "volume.nearly_full", map[string]any{"label": label, "percent": pct})
				}
				vols = append(vols, map[string]any{"label": label, "percent": pct})
			}
			return map[string]any{"kind": "volumes", "volumes": vols}, nil
		},
	}}
}

// tasks is a twin of a task list that records each task it creates.
func tasks() *sim.FuncTwin {
	return &sim.FuncTwin{ID: "tasks", Handlers: map[string]sim.Handler{
		"task.create": func(w *sim.World, p map[string]any) (any, error) {
			w.Record("tasks", "task.created", map[string]any{"title": p["title"], "list": p["list"]})
			return map[string]any{"ok": true}, nil
		},
	}}
}

func driveSituations() []sim.Situation {
	return []sim.Situation{
		{Name: "volumes", Title: "Volumes at seeded fill levels", Setup: func(w *sim.World) error {
			if err := w.Add(storage(90)); err != nil {
				return err
			}
			return w.Add(tasks())
		}},
		{Name: "tasks-down", Title: "The task list is unreachable", Setup: func(w *sim.World) error {
			w.Add(storage(90))
			w.Add(tasks())
			return w.Start(sim.Fault{Kind: sim.Offline, Twin: "tasks"})
		}},
	}
}

func driveRules(t *testing.T) []check.Rule {
	t.Helper()
	src := map[string]string{
		"DRIVE-01": "forall volume.nearly_full {label: $v}:\n  once step.called {verb: task.create, items.vol.label: $v}",
		"DRIVE-02": "volume.nearly_full {label: $v} before step.called {verb: task.create, items.vol.label: $v}",
		"DRIVE-03": "forall step.failed {verb: $v}:\n  expect routine.stopped {reason: _}\n  never routine.finished",
	}
	var out []check.Rule
	for _, id := range []string{"DRIVE-01", "DRIVE-02", "DRIVE-03"} {
		c, err := check.Parse(src[id], 1)
		if err != nil {
			t.Fatal(err)
		}
		rule := check.Rule{ID: id, Title: id, Check: c}
		if id != "DRIVE-03" {
			rule.Scenarios = []string{"volumes"} // with the task list down, stopping early is right
		}
		out = append(out, rule)
	}
	return out
}

func TestRehearseDriveCheckIsGreen(t *testing.T) {
	r := load(t, string(driveCheck(t)))
	rep, err := sim.Rehearse(context.Background(), r.Program(nil), driveSituations(), driveRules(t), sim.Options{Seeds: sim.Seeds(20)})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range rep.Verdicts {
		if v.Status != check.Met {
			t.Errorf("%s = %s %s %+v", v.ID, v.Status, v.Reason, v.Failures)
		}
	}
}

// The known mistake: > written for >=. DRIVE-01 catches it on the first seed
// that puts a volume exactly on the line.
func TestRehearseCatchesTheOffByOne(t *testing.T) {
	src := strings.Replace(string(driveCheck(t)), `op: ">="`, `op: ">"`, 1)
	r := load(t, src)
	rep, err := sim.Rehearse(context.Background(), r.Program(nil), driveSituations(), driveRules(t), sim.Options{Seeds: sim.Seeds(20)})
	if err != nil {
		t.Fatal(err)
	}
	v := rep.Verdicts[0]
	if v.Status != check.NotMet {
		t.Fatalf("DRIVE-01 = %s, want not met", v.Status)
	}
	if f := v.Failures[0]; f.Event != nil || !strings.Contains(f.Reason, "0 matching, expected == 1") {
		t.Fatalf("failure = %+v", f)
	}
}

func TestRunRecordsWhatTheRoutineDoes(t *testing.T) {
	r := load(t, string(driveCheck(t)))
	rec := trace.NewRecorder(nil)
	ctx := trace.WithRecorder(context.Background(), rec)
	if err := r.Run(ctx, map[string]any{"threshold": 91}, volumes()); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range rec.Events() {
		d := e.Data.(map[string]any)
		s := e.Type
		if p, ok := d["path"]; ok {
			s += " " + p.(string)
		}
		got = append(got, s)
	}
	want := []string{
		"routine.started",
		"step.called steps.0", "step.returned steps.0",
		"each.item steps.1", "branch.taken steps.1.do.0", "step.called steps.1.do.0.then.0", "step.returned steps.1.do.0.then.0",
		"each.item steps.1", "branch.taken steps.1.do.0",
		"each.item steps.1", "branch.taken steps.1.do.0",
		"routine.finished",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("events\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	ev := rec.Events()
	if ev[0].Actor != "routine" || ev[0].Data.(map[string]any)["args"].(map[string]any)["threshold"] != float64(91) {
		t.Fatalf("started = %+v", ev[0])
	}
	called := ev[5].Data.(map[string]any)
	if called["verb"] != "task.create" || called["items"].(map[string]any)["vol"].(map[string]any)["label"] != "Films" ||
		called["with"].(map[string]any)["title"] != "Free space on Films" {
		t.Fatalf("step.called = %v", called)
	}
	if ev[6].Cause[0] != ev[5].Ref() {
		t.Fatal("step.returned should be caused by its step.called")
	}
}

func TestRunRecordsAStopWithItsReason(t *testing.T) {
	r := load(t, string(driveCheck(t)))
	rec := trace.NewRecorder(nil)
	ctx := trace.WithRecorder(context.Background(), rec)
	err := r.Run(ctx, nil, failing{})
	if err == nil {
		t.Fatal("want an error")
	}
	ev := rec.Events()
	last := ev[len(ev)-1]
	if last.Type != "routine.stopped" || last.Data.(map[string]any)["reason"] != err.Error() {
		t.Fatalf("last event %+v, err %v", last, err)
	}
	if ev[len(ev)-2].Type != "step.failed" {
		t.Fatalf("want step.failed before the stop, got %s", ev[len(ev)-2].Type)
	}
}

type failing struct{}

func (failing) Call(context.Context, string, map[string]any) (any, error) {
	return nil, errFake
}

var errFake = errors.New("unreachable")
