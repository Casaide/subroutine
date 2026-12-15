package compose

import (
	"reflect"
	"testing"
)

// A draft is changed with presses: steps go in at the cursor, a block step takes the
// cursor inside it, values are set on a step's fields, and a step goes with what it holds.
func TestDraft(t *testing.T) {
	var d Draft
	d, cur := d.Insert("0", Step{"call": "volume.list", "as": "volume"})
	if cur != "1" {
		t.Fatalf("cursor after a call = %q", cur)
	}
	d, cur = d.Insert(cur, Step{"each": "$volume.volumes", "as": "vol", "do": []any{}})
	if cur != "1.do.0" {
		t.Fatalf("cursor after each = %q", cur)
	}
	d, cur = d.Insert(cur, Step{"call": "task.create"})
	if cur != "1.do.1" {
		t.Fatalf("cursor inside = %q", cur)
	}
	d, err := d.Set("1.do.0", "with.title", "Free ${vol.label}")
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Get("1.do.0", "with.title"); got != "Free ${vol.label}" {
		t.Errorf("set: %v", got)
	}
	back := Read(d.String())
	if !reflect.DeepEqual(back, d) {
		t.Errorf("round trip:\n%v\n%v", back, d)
	}
	if got := d.Remove("1.do.0").Step("1")["do"]; len(got.([]any)) != 0 {
		t.Errorf("remove inside: %v", got)
	}
	if len(d.Remove("1").Steps) != 1 || len(d.Steps) != 2 {
		t.Error("remove changed the original or missed")
	}
	if _, cur := d.Insert("9.then.0", Step{"stop": true}); cur != "3" {
		t.Errorf("a cursor that leads nowhere goes to the end: %q", cur)
	}
	if _, err := d.Set("7", "with.a", 1); err == nil {
		t.Error("set on no step")
	}
	if string(Read("{broken").Source()) != "name:  \"draft\"\ntitle: \"Draft\"\nsteps: []\n" {
		t.Errorf("empty source: %s", Read("{broken").Source())
	}
}

// Backspace takes away the step before the cursor, as on a keyboard; at the start of a
// block it steps out to just before the block; at the very start it takes the start away.
func TestBackspace(t *testing.T) {
	d := Draft{Every: "15m"}
	d, _ = d.Insert("0", Step{"call": "volume.list", "as": "volume"})
	d, _ = d.Insert("1", Step{"each": "$volume.volumes", "as": "vol", "do": []any{}})
	d, cur := d.Insert("1.do.0", Step{"call": "task.create"})
	cases := []struct {
		cur, want string
		steps     int
	}{
		{cur, "1.do.0", 2}, // the task inside goes
	}
	for _, c := range cases {
		got, at := d.Backspace(c.cur)
		if at != c.want || len(got.Steps) != c.steps || len(got.Step("1")["do"].([]any)) != 0 {
			t.Errorf("backspace at %s: cursor %s, %v", c.cur, at, got.Steps)
		}
	}
	d2, at := d.Backspace("1.do.0")
	if at != "1" || !reflect.DeepEqual(d2, d) {
		t.Errorf("at a block's start: cursor %s, changed %v", at, !reflect.DeepEqual(d2, d))
	}
	d3, at := d.Backspace("2")
	if at != "1" || len(d3.Steps) != 1 {
		t.Errorf("after the each: cursor %s, %d steps", at, len(d3.Steps))
	}
	d4, at := d.Backspace("0")
	if at != "0" || d4.Every != "" || len(d4.Steps) != 2 {
		t.Errorf("at the start: cursor %s, every %q", at, d4.Every)
	}
}
