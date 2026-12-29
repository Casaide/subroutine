package routine

import (
	"context"
	"strings"
	"testing"
	"time"
)

// sensors is an adapter that says an event: its bare name takes the adapter's.
const sensors = `name: "sensors", version: "0.1.0"
verbs: "sensors.light": {title: "Light", tier: "read", result: "light"}
events: light: {title: "Light changed", read: "sensors.light"}`

func whenCatalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := NewCatalog(Facts{}, helmManifest(t), []byte(sensors))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// The torch rule as approved: two ifs with a gap between their levels, each once.
const darkSrc = `name: "dark", title: "Torch by light"
start: when: {event: "sensors.light", as: "light"}
steps: [
	{if: {value: "$light.lux", op: "<", than: 5}, for: "2s", once: true, then: [
		{call: "task.create", with: {title: "on", list: "House"}},
	]},
	{if: {value: "$light.lux", op: ">", than: 40}, for: "2s", once: true, then: [
		{call: "task.create", with: {title: "off", list: "House"}},
	]},
]`

// when: a routine starts on an event, and its steps read the event's reading by its name.
func TestWhenLoads(t *testing.T) {
	cat := whenCatalog(t)
	e, ok := cat.Event("sensors.light")
	if !ok || e.Title != "Light changed" || e.Read != "sensors.light" || e.Adapter != "sensors" {
		t.Fatalf("event = %+v, %v", e, ok)
	}
	r, err := cat.Load([]byte(darkSrc))
	if err != nil {
		t.Fatal(err)
	}
	if r.When != "sensors.light" || r.WhenAs != "light" || r.WhenRead() != "sensors.light" {
		t.Errorf("when = %q as %q read %q", r.When, r.WhenAs, r.WhenRead())
	}
	plain, err := cat.Load([]byte(`name: "x", title: "X", start: when: event: "sensors.light", steps: [{call: "task.create", with: {title: "${event.lux}", list: "House"}}]`))
	if err != nil || plain.WhenAs != "event" {
		t.Errorf("as defaults to event: %v %v", plain, err)
	}
	for bad, says := range map[string]string{
		`name: "x", title: "X", start: when: event: "sensors.lite", steps: [{call: "volume.list"}]`:                                                  "sensors.lite isn't an event: help: sensors.light",
		`name: "x", title: "X", start: {when: event: "sensors.light", every: "5m"}, steps: [{call: "volume.list"}]`:                                  "when and time.every can't both start it",
		`name: "x", title: "X", start: when: event: "sensors.light", steps: [{call: "task.create", with: {title: "${light.lux}", list: "House"}}]`: "light",
	} {
		_, err := cat.Load([]byte(bad))
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	if _, err := NewCatalog(Facts{}, []byte(sensors), []byte(strings.Replace(sensors, `"sensors.light": {`, `"sensors.dark": {`, 1))); err == nil {
		t.Error("an event declared twice loaded")
	}
}

// for with a time: the branch runs once its condition has held that long, on every run
// since; a run in between that finds it not holding starts the wait again. Memory says
// when to run again so the wait ends on time.
func TestForTime(t *testing.T) {
	r, err := whenCatalog(t).Load([]byte(darkSrc))
	if err != nil {
		t.Fatal(err)
	}
	mem := NewMemory()
	now := time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC)
	ctx := WithClock(WithMemory(context.Background(), mem), func() time.Time { return now })
	run := func(at time.Duration, lux float64) string {
		now = time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC).Add(at)
		f := &fake{}
		if err := r.Run(ctx, map[string]any{"light": map[string]any{"lux": lux}}, f); err != nil {
			t.Fatal(err)
		}
		return strings.Join(f.calls, "; ")
	}
	on, off := "task.create map[list:House title:on]", "task.create map[list:House title:off]"
	// the level changes on every reading, as a light sensor's does: once still means once
	for _, c := range []struct {
		at   time.Duration
		lux  float64
		told string
		due  time.Duration // when memory says to run again; 0 for not waiting
	}{
		{0, 0.2, "", 2 * time.Second},
		{time.Second, 0.3, "", 2 * time.Second},
		{2 * time.Second, 0.1, on, 0},               // dark for 2s: on, once
		{3 * time.Second, 0.4, "", 0},               // still dark, another level: not again
		{4 * time.Second, 20, "", 0},                // between: neither
		{5 * time.Second, 0.2, "", 7 * time.Second}, // dark again: waits from now
		{6 * time.Second, 20, "", 0},                // lighter before 2s: no
		{7 * time.Second, 80, "", 9 * time.Second},
		{8 * time.Second, 90, "", 9 * time.Second},
		{9 * time.Second, 85, off, 0}, // bright for 2s: off, once
		{10 * time.Second, 95, "", 0},
	} {
		if got := run(c.at, c.lux); got != c.told {
			t.Errorf("at %v (%v lux): told %q, want %q", c.at, c.lux, got, c.told)
		}
		due, waiting := mem.Due("dark")
		want := time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC).Add(c.due)
		if waiting != (c.due > 0) || waiting && !due.Equal(want) {
			t.Errorf("at %v: due %v %v, want %v", c.at, due, waiting, c.due)
		}
	}
	if err := r.Run(ctx, nil, &fake{}); err == nil || !strings.Contains(err.Error(), "light") {
		t.Errorf("run without the event's reading: %v", err)
	}
	for _, bad := range []string{`"0s"`, `"2"`, `"1d"`, `"2 s"`} {
		src := `name: "x", title: "X", steps: [{if: {value: 1, op: ">", than: 0}, for: ` + bad + `, then: []}]`
		if _, err := whenCatalog(t).Load([]byte(src)); err == nil {
			t.Errorf("for %s loaded", bad)
		}
	}
}
