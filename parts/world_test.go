package parts

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// Time and chance come from the world the host gives: here a fixed one.
func TestWorld(t *testing.T) {
	at := time.Date(2026, 12, 12, 16, 30, 0, 0, time.UTC)
	var waited time.Duration
	fs := Effects(World{
		Now:  func() time.Time { return at },
		Wait: func(_ context.Context, d time.Duration) error { waited += d; return nil },
		Int:  func(lo, hi int) int { return hi },
	})
	call := func(name, verb string, params map[string]any) map[string]any {
		t.Helper()
		in, _ := json.Marshal(map[string]any{"verb": verb, "params": params})
		out, err := fs[name](context.Background(), in)
		if err != nil {
			t.Fatalf("%s: %v", verb, err)
		}
		var m map[string]any
		json.Unmarshal(out, &m)
		return m
	}
	now := call("time", "time.now", nil)
	if now["value"] != float64(at.UnixMilli()) || now["hour"] != float64(16) || now["weekday"] != "Saturday" || now["text"] != "2026-12-12T16:30:00Z" {
		t.Errorf("now = %v", now)
	}
	call("time", "time.wait", map[string]any{"for": "5m"})
	if waited != 5*time.Minute {
		t.Errorf("waited %v", waited)
	}
	if v := call("rand", "rand.int", map[string]any{"from": 1, "to": 6})["value"]; v != float64(6) {
		t.Errorf("int = %v", v)
	}
	if v := call("rand", "rand.pick", map[string]any{"in": []any{"a", "b", "c"}})["value"]; v != "c" {
		t.Errorf("pick = %v", v)
	}
	for _, name := range []string{"time", "rand"} {
		if m, err := fs[name](context.Background(), nil, "manifest"); err != nil || len(m) == 0 {
			t.Errorf("%s manifest: %v", name, err)
		}
	}
	if w := Real(); w.Now().IsZero() || w.Int(3, 3) != 3 {
		t.Error("real world")
	}
}
