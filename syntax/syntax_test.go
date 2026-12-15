package syntax

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/casaide/subroutine/compose"
	"github.com/casaide/subroutine/host"
	"github.com/casaide/subroutine/parts"
	"github.com/casaide/subroutine/routine"
)

const radios = `name: "radios", version: "0.1.0"
entities: radio: {label: "name"}
verbs: {
	"radio.scan": {title: "Radios", tier: "read", shape: "list", result: "radio", items: "devices", params: {}}
	"bluetooth.scan": {title: "Bluetooth", tier: "read", shape: "list", result: "radio", items: "devices", params: {}}
	"task.create": {title: "Add", tier: "act", params: {list: string, title: string}}
	"notice.tell": {title: "Tell", tier: "act", params: {title: string}}
	"phone.vibrate": {title: "Vibrate", tier: "act", params: {ms: int}}
}`

func catalog(t *testing.T) *routine.Catalog {
	t.Helper()
	h, err := host.NewIn(context.Background(), "", parts.Real(), []byte(radios))
	if err != nil {
		t.Fatal(err)
	}
	return h.Cat
}

func same(t *testing.T, a, b compose.Draft) bool {
	t.Helper()
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// Every example reads back as the same steps it was printed from: the text is the stored
// form, one to one.
func TestRoundTrip(t *testing.T) {
	cat := catalog(t)
	for _, ex := range compose.Examples() {
		d, err := compose.FromSource(ex.Source)
		if err != nil {
			t.Fatal(err)
		}
		d.Steps = normal(d.Steps)
		text := String(cat, d)
		back, _, errs := Parse(cat, text)
		if len(errs) > 0 {
			t.Errorf("%s: %s\n%v", ex.Name, text, errs)
			continue
		}
		back.Steps = normal(back.Steps)
		if !same(t, d, back) {
			ja, _ := json.Marshal(d)
			jb, _ := json.Marshal(back)
			t.Errorf("%s doesn't read back:\n%s\n%s\n%s", ex.Name, text, ja, jb)
		}
	}
}

// normal is steps as JSON makes them: numbers float64, maps map[string]any.
func normal(s []any) []any {
	b, _ := json.Marshal(s)
	var out []any
	json.Unmarshal(b, &out)
	return out
}

func TestPrint(t *testing.T) {
	cat := catalog(t)
	d := compose.Draft{Title: "Car is near", Every: "5m", Steps: []any{
		map[string]any{"call": "bluetooth.scan", "as": "around"},
		map[string]any{"call": "list.where", "with": map[string]any{"in": "$around.devices", "field": "name", "op": "=", "value": "Car"}, "as": "car"},
		map[string]any{"if": map[string]any{"value": "$car.items", "op": "notEmpty"}, "once": "$car.items", "then": []any{
			map[string]any{"call": "notice.tell", "with": map[string]any{"title": "The car is near"}},
		}},
	}}
	want := `title "Car is near" › time.every 5m › around = bluetooth.scan › car = list.where in: $around.devices field: name op: "=" value: Car › flow.if $car.items notEmpty once $car.items { notice.tell title: "The car is near" }`
	if got := String(cat, d); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// A one-liner reads as presses: a list param left out is fed from the step before.
func TestParseFeeds(t *testing.T) {
	cat := catalog(t)
	d, _, errs := Parse(cat, "radio.scan > list.sort field: rssi desc: true > list.first 3")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	got := String(cat, d)
	want := "scan1 = radio.scan › sort2 = list.sort in: $scan1.devices field: rssi desc: true › list.first in: $sort2.items n: 3"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// What can't be read says where and why.
func TestParseErrors(t *testing.T) {
	cat := catalog(t)
	for text, want := range map[string]string{
		"radio.scan > flow.if $x.count > { notice.tell title: hi }": "> needs a value after it",
		"flow.if $x.count { }":   "flow.if's condition needs one of",
		"flow.each $x { }":       "flow.each takes a list and a name",
		"hello":                  "`hello` isn't a step",
		"list.first in: [1] 2 3": "list.first takes no more values",
		"flow.try { flow.stop }": "needs catch",
	} {
		_, _, errs := Parse(cat, text)
		if len(errs) == 0 || !strings.Contains(errs[0].Message, want) {
			t.Errorf("%q: %v, want %q", text, errs, want)
		}
	}
}

// A routine that takes params says so first, and reads back with them.
func TestTakes(t *testing.T) {
	cat := catalog(t)
	d, _, errs := Parse(cat, "takes n › r = num.add a: $n b: 1 › flow.give $r.value")
	if len(errs) > 0 || len(d.Params) != 1 || d.Params[0] != "n" {
		t.Fatalf("%+v %v", d, errs)
	}
	if _, err := compose.FromSource(d.Source()); err != nil {
		t.Errorf("source: %v\n%s", err, d.Source())
	}
	if got := String(cat, d); got != "takes n › r = num.add a: $n b: 1 › flow.give $r.value" {
		t.Errorf("print: %s", got)
	}
}

// The composer's line is the same text: its parts, joined, read as Print writes it.
func TestComposerLineIsTheText(t *testing.T) {
	cat := catalog(t)
	for _, ex := range compose.Examples() {
		d, _ := compose.FromSource(ex.Source)
		d.Title, d.On, d.Item = "", "", "" // the composer says these above its line
		var b strings.Builder
		gap := false
		for _, tk := range d.Tokens(cat, "\x00") {
			if tk.Kind == "gap" {
				gap = true
				continue
			}
			if gap && b.Len() > 0 && !strings.HasSuffix(b.String(), "{") && tk.Text != "}" {
				b.WriteString(" ›")
			}
			gap = false
			if b.Len() > 0 && tk.Kind != "name" {
				b.WriteByte(' ')
			}
			b.WriteString(tk.Text)
		}
		if want := String(cat, d); b.String() != want {
			t.Errorf("%s:\nline %s\ntext %s", ex.Name, b.String(), want)
		}
	}
}

// The one-liners that worked before the one syntax still do: name=value fills a param, and
// the list a step takes is still fed from the step before.
func TestParseNameEqualsValue(t *testing.T) {
	cat := catalog(t)
	for text, want := range map[string]string{
		"radio.scan > list.sort field=rssi":                   "scan1 = radio.scan › list.sort in: $scan1.devices field: rssi",
		"radio.scan > list.sort field=rssi desc=true":         "scan1 = radio.scan › list.sort in: $scan1.devices field: rssi desc: true",
		"radio.scan > list.sort field=rssi > list.first n=3":  "scan1 = radio.scan › sort2 = list.sort in: $scan1.devices field: rssi › list.first in: $sort2.items n: 3",
		`notice.tell title="hi there"`:                        `notice.tell title: "hi there"`,
		"scan = radio.scan › list.count in=$scan.devices":     "scan = radio.scan › list.count in: $scan.devices",
		`radio.scan > list.where field=rssi op=">" value=-70`: `scan1 = radio.scan › list.where in: $scan1.devices field: rssi op: ">" value: -70`,
		`radio.scan > list.where field=rssi op=> value=-70`:   `scan1 = radio.scan › list.where in: $scan1.devices field: rssi op: ">" value: -70`,
		`radio.scan > list.where field=rssi op=>= value=-70`:  `scan1 = radio.scan › list.where in: $scan1.devices field: rssi op: ">=" value: -70`,
	} {
		d, _, errs := Parse(cat, text)
		if len(errs) > 0 {
			t.Errorf("%s: %v", text, errs)
			continue
		}
		if got := String(cat, d); got != want {
			t.Errorf("%s\ngot  %s\nwant %s", text, got, want)
		}
	}
}

// A name-shaped param given something else says what it takes, never an empty range.
func TestCheckSaysNameShape(t *testing.T) {
	e := catalog(t).ExplainParam("list.sort", "field", "field=rssi")
	if e == nil || strings.Contains(e.Says, "range ()") || !strings.Contains(e.Says, "field name") {
		t.Errorf("says %+v", e)
	}
}

// A step that takes a map is fed the whole answer of the step before, as a list step is fed
// its list: `list.first > map.get key=items`.
func TestParseFeedsMaps(t *testing.T) {
	cat := catalog(t)
	d, _, errs := Parse(cat, "radio.scan > list.first > map.get key=items")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	want := "scan1 = radio.scan › first2 = list.first in: $scan1.devices › map.get in: $first2 key: items"
	if got := String(cat, d); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// After one of Helm's own parts that gives {value} (list.get), a map step is fed that value.
func TestParseFeedsValue(t *testing.T) {
	cat := catalog(t)
	d, _, errs := Parse(cat, "radio.scan > list.sort field=rssi > list.get at=0 > map.get key=name")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	want := "scan1 = radio.scan › sort2 = list.sort in: $scan1.devices field: rssi › get3 = list.get in: $sort2.items at: 0 › map.get in: $get3.value key: name"
	if got := String(cat, d); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// A missing list or map says which names in scope would do, not "add in: …".
func TestMissingSaysWhatWouldDo(t *testing.T) {
	cat := catalog(t)
	d, _, errs := Parse(cat, "scan = radio.scan › n = num.add a: 1 b: 2 › list.get at: 0")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	var says []string
	for _, dg := range d.Diagnose(cat, nil) {
		for _, f := range dg.Fixes {
			says = append(says, f.Say)
		}
	}
	got := strings.Join(says, " | ")
	if !strings.Contains(got, "add in: $scan.devices") || strings.Contains(got, "…") {
		t.Errorf("fixes: %s", got)
	}
}

// "for 2" on an if reads back as the same steps: down for 2 checks, then tell once.
func TestForRoundTrip(t *testing.T) {
	cat := catalog(t)
	d := compose.Draft{Title: "Radio gone", Every: "5m", Steps: []any{
		map[string]any{"call": "radio.scan", "as": "scan"},
		map[string]any{"if": map[string]any{"value": "$scan.devices", "op": "empty"}, "for": 2, "once": "$scan.devices", "then": []any{
			map[string]any{"call": "notice.tell", "with": map[string]any{"title": "Nothing heard"}},
		}},
	}}
	text := String(cat, d)
	if !strings.Contains(text, "flow.if $scan.devices empty for 2 once $scan.devices {") {
		t.Errorf("printed: %s", text)
	}
	back, _, errs := Parse(cat, text)
	if len(errs) > 0 {
		t.Fatalf("%s: %v", text, errs)
	}
	d.Steps, back.Steps = normal(d.Steps), normal(back.Steps)
	if !same(t, d, back) {
		jb, _ := json.Marshal(back)
		t.Errorf("doesn't read back:\n%s\n%s", text, jb)
	}
	if _, _, errs := Parse(cat, "radio.scan > flow.if $scan1.devices empty for { }"); len(errs) == 0 {
		t.Error("for with no number read")
	}
}
