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

const darkSrc = `name: "dark", title: "Torch when dark"
start: {when: "sensors.light", as: "reading"}
steps: [
	{if: {value: "$reading.lux", op: "<", than: 5}, for: "2s", once: "$reading.id", then: [
		{call: "task.create", with: {title: "dark", list: "House"}},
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
	if r.When != "sensors.light" || r.WhenAs != "reading" || r.WhenRead() != "sensors.light" {
		t.Errorf("when = %q as %q read %q", r.When, r.WhenAs, r.WhenRead())
	}
	plain, err := cat.Load([]byte(`name: "x", title: "X", start: when: "sensors.light", steps: [{call: "task.create", with: {title: "${event.lux}", list: "House"}}]`))
	if err != nil || plain.WhenAs != "event" {
		t.Errorf("as defaults to event: %v %v", plain, err)
	}
	for bad, says := range map[string]string{
		`name: "x", title: "X", start: when: "sensors.lite", steps: [{call: "volume.list"}]`:                                                  "did you mean sensors.light",
		`name: "x", title: "X", start: {when: "sensors.light", every: "5m"}, steps: [{call: "volume.list"}]`:                                  "",
		`name: "x", title: "X", start: when: "sensors.light", steps: [{call: "task.create", with: {title: "${reading.lux}", list: "House"}}]`: "reading",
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
	run := func(at time.Duration, lux float64) int {
		now = time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC).Add(at)
		f := &fake{}
		if err := r.Run(ctx, map[string]any{"reading": map[string]any{"id": "light", "lux": lux}}, f); err != nil {
			t.Fatal(err)
		}
		return len(f.calls)
	}
	for _, c := range []struct {
		at   time.Duration
		lux  float64
		told int
		due  time.Duration // when memory says to run again; 0 for not waiting
	}{
		{0, 0.2, 0, 2 * time.Second},
		{time.Second, 0.2, 0, 2 * time.Second},
		{2 * time.Second, 0.2, 1, 0},               // held 2s: turns on, once
		{3 * time.Second, 0.2, 0, 0},               // still dark: not again
		{4 * time.Second, 80, 0, 0},                // light: clears
		{5 * time.Second, 0.2, 0, 7 * time.Second}, // dark again: waits from now
		{6 * time.Second, 80, 0, 0},                // light before 2s: no
		{7 * time.Second, 0.2, 0, 9 * time.Second},
		{9 * time.Second, 0.2, 1, 0},
	} {
		if got := run(c.at, c.lux); got != c.told {
			t.Errorf("at %v (%v lux): told %d, want %d", c.at, c.lux, got, c.told)
		}
		due, waiting := mem.Due("dark")
		want := time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC).Add(c.due)
		if waiting != (c.due > 0) || waiting && !due.Equal(want) {
			t.Errorf("at %v: due %v %v, want %v", c.at, due, waiting, c.due)
		}
	}
	if err := r.Run(ctx, nil, &fake{}); err == nil || !strings.Contains(err.Error(), "reading") {
		t.Errorf("run without the event's reading: %v", err)
	}
	for _, bad := range []string{`"0s"`, `"2"`, `"1d"`, `"2 s"`} {
		src := `name: "x", title: "X", steps: [{if: {value: 1, op: ">", than: 0}, for: ` + bad + `, then: []}]`
		if _, err := whenCatalog(t).Load([]byte(src)); err == nil {
			t.Errorf("for %s loaded", bad)
		}
	}
}
