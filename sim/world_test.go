package sim

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/casaide/subroutine/sim/trace"
)

// player is a small twin used across these tests: a media player with power and
// what it is playing.
func player(name string) *FuncTwin {
	state := map[string]any{"power": "on", "playing": nil}
	return &FuncTwin{
		ID: name,
		Handlers: map[string]Handler{
			"media.play": func(w *World, p map[string]any) (any, error) {
				state["playing"] = p["id"]
				w.Record(name, "media.played", map[string]any{"device": name, "id": p["id"]})
				return map[string]any{"ok": true}, nil
			},
			"media.status": func(w *World, p map[string]any) (any, error) {
				return map[string]any{"power": state["power"], "playing": state["playing"]}, nil
			},
		},
	}
}

func types(events []trace.Event) string {
	var out []string
	for _, e := range events {
		out = append(out, e.Actor+":"+e.Type)
	}
	return strings.Join(out, " ")
}

func TestWorldRoutesCallsToTwinsAndRecordsThem(t *testing.T) {
	w := NewWorld(1)
	if err := w.Add(player("tv")); err != nil {
		t.Fatal(err)
	}
	rec := w.Recorder()
	cause := rec.Emit("routine", "step.called", map[string]any{"verb": "media.play"})
	ctx := trace.WithCause(context.Background(), cause)
	out, err := w.Call(ctx, "media.play", map[string]any{"id": "m1"})
	if err != nil || out.(map[string]any)["ok"] != true {
		t.Fatalf("call = %v, %v", out, err)
	}
	ev := rec.Events()
	if got := types(ev); got != "routine:step.called tv:twin.called tv:media.played tv:twin.answered" {
		t.Fatalf("events: %s", got)
	}
	if len(ev[1].Cause) != 1 || ev[1].Cause[0] != cause {
		t.Fatalf("twin.called should be caused by the step: %+v", ev[1])
	}
	if d := ev[1].Data.(map[string]any); d["verb"] != "media.play" || d["twin"] != "tv" {
		t.Fatalf("twin.called data %v", d)
	}
}

func TestWorldRefusesVerbsNoTwinAnswers(t *testing.T) {
	w := NewWorld(1)
	_, err := w.Call(context.Background(), "media.play", nil)
	if !errors.Is(err, ErrUnrouted) {
		t.Fatalf("err = %v", err)
	}
	if got := types(w.Recorder().Events()); got != "sim:call.unrouted" {
		t.Fatalf("events: %s", got)
	}
}

func TestTwoTwinsCannotAnswerTheSameVerb(t *testing.T) {
	w := NewWorld(1)
	w.Add(player("tv"))
	if err := w.Add(player("tv")); err == nil {
		t.Fatal("a second twin named tv should be refused")
	}
}

func TestOfflineTwinRefusesUntilCleared(t *testing.T) {
	w := NewWorld(1)
	w.Add(player("tv"))
	w.Start(Fault{Kind: Offline, Twin: "tv"})
	_, err := w.Call(context.Background(), "media.play", map[string]any{"id": "m1"})
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("err = %v", err)
	}
	w.Clear("tv", Offline)
	if _, err := w.Call(context.Background(), "media.play", map[string]any{"id": "m1"}); err != nil {
		t.Fatal(err)
	}
	got := types(w.Recorder().Events())
	want := "sim:fault.offline tv:twin.called tv:twin.refused sim:fault.cleared tv:twin.called tv:media.played tv:twin.answered"
	if got != want {
		t.Fatalf("events\n%s\nwant\n%s", got, want)
	}
}

func TestErrorAndExhaustedFaultsFailCalls(t *testing.T) {
	for _, kind := range []string{Error, Exhausted} {
		w := NewWorld(1)
		w.Add(player("tv"))
		w.Start(Fault{Kind: kind, Twin: "tv", Data: map[string]any{"verb": "media.play"}})
		if _, err := w.Call(context.Background(), "media.status", nil); err != nil {
			t.Fatalf("%s on media.play should leave media.status alone: %v", kind, err)
		}
		_, err := w.Call(context.Background(), "media.play", nil)
		var fe *FaultError
		if !errors.As(err, &fe) || fe.Kind != kind {
			t.Fatalf("%s: err = %v", kind, err)
		}
	}
}

func TestSlowTwinAdvancesTheVirtualClock(t *testing.T) {
	w := NewWorld(1)
	w.Add(player("tv"))
	w.Start(Fault{Kind: Slow, Twin: "tv", Data: map[string]any{"ms": 2500}})
	before := w.Now()
	w.Call(context.Background(), "media.status", nil)
	if w.Now()-before != 2500 {
		t.Fatalf("clock moved %d ms", w.Now()-before)
	}
}

func TestClockFaultJumpsTime(t *testing.T) {
	w := NewWorld(1)
	w.Start(Fault{Kind: Clock, Data: map[string]any{"ms": 3600000}})
	if w.Now() != 3600000 {
		t.Fatalf("now = %d", w.Now())
	}
}

type restarting struct {
	*FuncTwin
	restarts int
}

func (r *restarting) Fault(w *World, f Fault, on bool) {
	if f.Kind == Restart && on {
		r.restarts++
	}
}

func TestTwinsHearTheirFaults(t *testing.T) {
	w := NewWorld(1)
	tw := &restarting{FuncTwin: player("tv")}
	w.Add(tw)
	w.Start(Fault{Kind: Restart, Twin: "tv"})
	if tw.restarts != 1 {
		t.Fatalf("restarts = %d", tw.restarts)
	}
	// A restart is a moment, not a state: nothing to clear, calls go through
	if _, err := w.Call(context.Background(), "media.status", nil); err != nil {
		t.Fatal(err)
	}
}

func TestScheduledFaultsStartAfterACountOfCalls(t *testing.T) {
	w := NewWorld(1)
	w.Add(player("tv"))
	w.After(2, Fault{Kind: Offline, Twin: "tv"})
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := w.Call(ctx, "media.status", nil); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if _, err := w.Call(ctx, "media.status", nil); !errors.Is(err, ErrOffline) {
		t.Fatalf("third call err = %v", err)
	}
}

func TestFaultsNeedAKnownKindAndTwin(t *testing.T) {
	w := NewWorld(1)
	if err := w.Start(Fault{Kind: "melted", Twin: "tv"}); err == nil {
		t.Fatal("unknown kind accepted")
	}
	if err := w.Start(Fault{Kind: Offline, Twin: "nobody"}); err == nil {
		t.Fatal("unknown twin accepted")
	}
}
