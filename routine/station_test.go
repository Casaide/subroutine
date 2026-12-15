package routine

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"
)

const calStation = `
// Calendar: the station for the calendar.
name:  "calendar"
title: "Calendar"
place: "station"
order: 2
params: {}
steps: [
	{call: "event.list", title: "Today", as: "today"},
	{call: "event.create", title: "Add event", with: {when: "today"}, ask: ["title"]},
	{run: "people", title: "People"},
]
`

const peopleRoutine = `
name:   "people"
title:  "People"
params: {}
steps: [{call: "person.list", as: "all"}]
`

// A station is a routine; its top-level calls and runs are its buttons.
func TestButtons(t *testing.T) {
	set, err := calendar(t).LoadSet(map[string][]byte{"calendar.cue": []byte(calStation), "people.cue": []byte(peopleRoutine)})
	if err != nil {
		t.Fatal(err)
	}
	cal := set.Get("calendar")
	if cal.Place != "station" || cal.Order != 2 {
		t.Fatalf("place %q order %d", cal.Place, cal.Order)
	}
	var got []string
	for _, b := range cal.Buttons() {
		got = append(got, b.ID+"="+b.Title+":"+b.Call+b.Run+":"+strings.Join(b.Ask, ","))
	}
	if strings.Join(got, " ") != "today=Today:event.list: step-2=Add event:event.create:title step-3=People:people:" {
		t.Fatalf("buttons %v", got)
	}
	if got := set.Placed("station"); len(got) != 1 || got[0].Name != "calendar" {
		t.Fatalf("stations %v", got)
	}
}

// A param asked of a person counts as given when checking, must be a param of the verb,
// and must be answered when the routine runs.
func TestAsk(t *testing.T) {
	c := calendar(t)
	if _, err := c.LoadSet(map[string][]byte{"c.cue": []byte(strings.Replace(calStation, `ask: ["title"]`, `ask: ["colour"]`, 1)), "people.cue": []byte(peopleRoutine)}); err == nil || !strings.Contains(err.Error(), "colour") {
		t.Fatalf("asked for a param the verb lacks: %v", err)
	}
	if _, err := c.LoadSet(map[string][]byte{"c.cue": []byte(strings.Replace(calStation, `, ask: ["title"]`, ``, 1)), "people.cue": []byte(peopleRoutine)}); err == nil || !strings.Contains(err.Error(), "needs param title") {
		t.Fatalf("missing param not refused: %v", err)
	}
}

// run calls another routine of the set; a run of a routine not in the set is refused.
func TestSubroutines(t *testing.T) {
	c := calendar(t)
	if _, err := c.LoadSet(map[string][]byte{"c.cue": []byte(calStation)}); err == nil || !strings.Contains(err.Error(), "people") {
		t.Fatalf("run of a missing routine: %v", err)
	}
	set, err := c.LoadSet(map[string][]byte{"people.cue": []byte(peopleRoutine), "outer.cue": []byte(`name: "outer", title: "Outer", params: {}, steps: [{run: "people"}]`)})
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	if err := set.Get("outer").Run(context.Background(), nil, rec); err != nil {
		t.Fatal(err)
	}
	if strings.Join(rec.calls, " ") != "person.list" {
		t.Fatalf("calls %v", rec.calls)
	}
}

type recorder struct{ calls []string }

func (r *recorder) Call(_ context.Context, verb string, _ map[string]any) (any, error) {
	r.calls = append(r.calls, verb)
	return map[string]any{}, nil
}

// A routine over a verb no adapter here offers is left out as absent, not as broken: the
// adapter may simply not be installed on this Helm. A routine that runs one left out so is
// absent too. A routine that is wrong in itself is still broken.
func TestAbsentAdapter(t *testing.T) {
	_, failed := calendar(t).LoadEach(map[string][]byte{
		"nas.cue":   []byte(`name: "nas", title: "NAS", params: {}, steps: [{call: "volume.list"}]`),
		"outer.cue": []byte(`name: "outer", title: "Outer", params: {}, steps: [{run: "nas"}]`),
		"bad.cue":   []byte(`name: "bad", title: "Bad", params: {}, steps: [{call: "event.list", with: {colour: "red"}}]`),
	})
	got := map[string]bool{}
	for _, f := range failed {
		got[f.File] = errors.Is(f, ErrNoAdapter)
	}
	if want := map[string]bool{"nas.cue": true, "outer.cue": true, "bad.cue": false}; !maps.Equal(got, want) {
		t.Fatalf("absent: %v, want %v", got, want)
	}
}

// A station's button over a verb no adapter here offers is left off the station, not the
// whole station: Media without the notes adapter is still Media, without Watch list.
func TestStationLeavesOutAbsentButtons(t *testing.T) {
	set, failed := calendar(t).LoadEach(map[string][]byte{"cal.cue": []byte(`name: "cal", title: "Cal", place: "station", params: {}
steps: [{call: "event.list", title: "Today", as: "today"}, {call: "volume.list", title: "Disks", as: "disks"}]`),
		"none.cue": []byte(`name: "none", title: "None", place: "station", params: {}, steps: [{call: "volume.list", title: "Disks"}]`)})
	if len(failed) != 1 || failed[0].File != "none.cue" || !errors.Is(failed[0], ErrNoAdapter) {
		t.Fatalf("failed: %v", failed)
	}
	var got []string
	for _, b := range set.Get("cal").Buttons() {
		got = append(got, b.Title)
	}
	if strings.Join(got, ",") != "Today" {
		t.Errorf("buttons %v", got)
	}
}

// A station's button that runs a routine this person doesn't have is left off the station,
// not the whole station: a shared Media with a Watch list only Dominic keeps is still Media
// for everyone else, without Watch list.
func TestStationLeavesOutMissingRuns(t *testing.T) {
	set, failed := calendar(t).LoadEach(map[string][]byte{"cal.cue": []byte(`name: "cal", title: "Cal", place: "station", params: {}
steps: [{call: "event.list", title: "Today", as: "today"}, {run: "watch-list", title: "Watch list", as: "watchList"}]`)})
	if len(failed) != 0 {
		t.Fatalf("failed: %v", failed)
	}
	var got []string
	for _, b := range set.Get("cal").Buttons() {
		got = append(got, b.Title)
	}
	if strings.Join(got, ",") != "Today" {
		t.Errorf("buttons %v", got)
	}
}

// A place is a host's word: any word loads, and the routine keeps only steps it can run.
func TestPlaceIsTheHosts(t *testing.T) {
	r := load(t, `name: "x", title: "X", place: "wall", steps: [{call: "task.list"}]`)
	if r.Place != "wall" || !r.Placed() {
		t.Fatalf("place %q placed %v", r.Place, r.Placed())
	}
	if r := load(t, `name: "x", title: "X", steps: [{call: "task.list"}]`); r.Placed() {
		t.Fatal("no place is placed")
	}
}
