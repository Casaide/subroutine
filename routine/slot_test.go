package routine

import (
	"reflect"
	"testing"
)

// The phone never asks for typing when a constraint can be turned into a picker.
func TestSlots(t *testing.T) {
	c := catalog(t)
	for _, tc := range []struct {
		verb, param string
		want        Slot
	}{
		{"media.play", "device", Slot{Kind: "string", Choices: []any{"lounge-tv", "bedroom"}, From: "device.list",
			Options: []Choice{{Value: "lounge-tv", Live: true}, {Value: "bedroom", Live: true}}}},
		{"media.latest", "limit", Slot{Kind: "int", Min: ptr(1.0), Max: ptr(50.0), Optional: true}},
		{"task.create", "title", Slot{Kind: "string"}},
	} {
		got, err := c.Slot(tc.verb, tc.param)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s %s: %+v, want %+v", tc.verb, tc.param, got, tc.want)
		}
	}
	r := load(t, string(driveCheck(t)))
	got, err := r.Slot("threshold")
	if err != nil {
		t.Fatal(err)
	}
	want := Slot{Kind: "int", Min: ptr(50.0), Max: ptr(99.0), Default: int64(90)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("threshold: %+v, want %+v", got, want)
	}
}

func ptr[T any](v T) *T { return &v }

// Fits says whether one value suits one param, the rest left out.
func TestFits(t *testing.T) {
	c := catalog(t)
	for _, tc := range []struct {
		param string
		v     any
		want  bool
	}{
		{"title", "Dune", true}, {"title", 3, false}, {"title", "", false},
		{"attrs", map[string]any{"media": "8f3a"}, true}, {"attrs", "8f3a", false},
		{"due", "2026-12-20", true}, {"due", "soon", false}, {"colour", "red", false},
	} {
		if got := c.Fits("task.create", tc.param, tc.v); got != tc.want {
			t.Errorf("%s %v: %v", tc.param, tc.v, got)
		}
	}
}
