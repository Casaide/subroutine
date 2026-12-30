package syntax

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/casaide/subroutine/compose"
	"github.com/casaide/subroutine/host"
	"github.com/casaide/subroutine/routine"
	"github.com/casaide/subroutine/std"
)

const radios = `name: "radios", version: "0.1.0"
entities: radio: {label: "name"}
verbs: {
	"radio.scan": {title: "Radios", tier: "read", shape: "list", result: "radio", items: "devices", params: {}}
	"bluetooth.scan": {title: "Bluetooth", tier: "read", shape: "list", result: "radio", items: "devices", params: {}}
	"task.create": {title: "Add", tier: "act", params: {list: string, title: string}}
	"notice.tell": {title: "Tell", tier: "act", params: {title: string}}
	"phone.vibrate": {title: "Vibrate", tier: "act", params: {ms: int}}
	"radio.light": {title: "Light", tier: "read", result: "light", params: {}}
}
events: light: {title: "Light changed", read: "radio.light"}`

func catalog(t *testing.T) *routine.Catalog {
	t.Helper()
	h, err := host.NewIn(context.Background(), "", std.Real(), []byte(radios))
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
// form, one to one, but for the names of steps piped on (Parse names them afresh), so the
// steps read back print as the same text.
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
		if again := String(cat, back); again != text || len(back.Steps) != len(d.Steps) {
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
	want := `title "Car is near" › time.every 5m › bluetooth.scan › list.where field: name op: "=" value: Car › flow.if notEmpty once { notice.tell title: "The car is near" }`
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
	want := "radio.scan › list.sort field: rssi desc: true › list.first n: 3"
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
		"radio.scan > list.sort field=rssi":                   "radio.scan › list.sort field: rssi",
		"radio.scan > list.sort field=rssi desc=true":         "radio.scan › list.sort field: rssi desc: true",
		"radio.scan > list.sort field=rssi > list.first n=3":  "radio.scan › list.sort field: rssi › list.first n: 3",
		`notice.tell title="hi there"`:                        `notice.tell title: "hi there"`,
		"scan = radio.scan › list.count in=$scan.devices":     "radio.scan › list.count",
		`radio.scan > list.where field=rssi op=">" value=-70`: `radio.scan › list.where field: rssi op: ">" value: -70`,
		`radio.scan > list.where field=rssi op=> value=-70`:   `radio.scan › list.where field: rssi op: ">" value: -70`,
		`radio.scan > list.where field=rssi op=>= value=-70`:  `radio.scan › list.where field: rssi op: ">=" value: -70`,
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

// A read nothing reads carries no name: `bluetooth.scan`, not `devices = bluetooth.scan`.
func TestUnreadReadHasNoName(t *testing.T) {
	cat := catalog(t)
	d, _, errs := Parse(cat, "scan = radio.scan")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if got := String(cat, d); got != "radio.scan" {
		t.Errorf("got %q", got)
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
	want := "radio.scan › list.first › map.get key: items"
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
	want := "radio.scan › list.sort field: rssi › list.get at: 0 › map.get key: name"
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
	if !strings.Contains(text, "radio.scan › flow.if empty for 2 once {") {
		t.Errorf("printed: %s", text)
	}
	back, _, errs := Parse(cat, text)
	if len(errs) > 0 {
		t.Fatalf("%s: %v", text, errs)
	}
	// the scan is named again (scan1), and the rest is the same
	if again := String(cat, back); again != text {
		t.Errorf("doesn't read back:\n%s\n%s", text, again)
	}
	st, _ := back.Steps[1].(map[string]any)
	if st["for"] != 2.0 || st["once"] != "$scan1.devices" || st["if"].(map[string]any)["value"] != "$scan1.devices" {
		t.Errorf("read back as %v", st)
	}
	if _, _, errs := Parse(cat, "radio.scan > flow.if $scan1.devices empty for { }"); len(errs) == 0 {
		t.Error("for with no number read")
	}
}

// A flow.each over the list the step before gives reads without it, and back the same.
func TestEachPipe(t *testing.T) {
	cat := catalog(t)
	text := `radio.scan › flow.each as device { notice.tell title: ${device.name} }`
	d, _, errs := Parse(cat, text)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	st, _ := d.Steps[1].(map[string]any)
	if st["each"] != "$scan1.devices" {
		t.Errorf("each: %v", st)
	}
	if again := String(cat, d); !strings.Contains(again, text) {
		t.Errorf("printed back: %s", again)
	}
}

// when <event> as <name> starts a draft on an event, and for takes a time as well as runs;
// both read back the same, and as the routine file says them.
func TestWhenForTimeRoundTrip(t *testing.T) {
	cat := catalog(t)
	text := `title "Torch by light" › takes dark, bright › when radios.light as light › flow.if $light.lux < $dark for 2s once { phone.vibrate ms: 200 } › flow.if $light.lux > $bright for 2s once { phone.vibrate ms: 50 }`
	d, _, errs := Parse(cat, text)
	if len(errs) > 0 {
		t.Fatalf("%v", errs)
	}
	if d.When != "radios.light" || d.As != "light" {
		t.Errorf("when = %q as %q", d.When, d.As)
	}
	if st, _ := d.Steps[0].(map[string]any); st["for"] != "2s" || st["once"] != true {
		t.Errorf("for = %#v, once = %#v", st["for"], st["once"])
	}
	if again := String(cat, d); again != text {
		t.Errorf("doesn't read back:\n%s\n%s", text, again)
	}
	src := string(d.Source())
	for _, want := range []string{`when: {`, `event: "radios.light"`, `as: "light"`, `for: "2s"`, `once: true`} {
		if !strings.Contains(src, want) {
			t.Errorf("source lacks %s:\n%s", want, src)
		}
	}
	if _, err := cat.Load(d.Source()); err != nil {
		t.Errorf("source doesn't load: %v\n%s", err, src)
	}
	back, err := compose.FromSource(d.Source())
	back.Params = d.Params // they come back sorted
	if err != nil || String(cat, back) != text {
		t.Errorf("from the file: %v\n%s", err, String(cat, back))
	}
	// as left out is "event", and isn't printed
	plain, _, errs := Parse(cat, `when radios.light › phone.vibrate ms: $event.lux`)
	if len(errs) > 0 || plain.When != "radios.light" || plain.As != "" {
		t.Errorf("plain when: %+v %v", plain, errs)
	}
	if got := String(cat, plain); !strings.HasPrefix(got, "when radios.light › ") || strings.Contains(got, " as ") {
		t.Errorf("printed: %s", got)
	}
	for _, bad := range []string{"when", "when radios.light as", "radio.scan › flow.if $scan.devices empty for 2x { }"} {
		if _, _, errs := Parse(cat, bad); len(errs) == 0 {
			t.Errorf("read: %s", bad)
		}
	}
}

// time.at starts a draft at a time of day, on the days given or every day; it reads back
// the same, and as the routine file says it.
func TestTimeAtRoundTrip(t *testing.T) {
	cat := catalog(t)
	for _, c := range []struct{ text, at, days string }{
		{`title "Morning" › time.at 7:30 weekdays › phone.vibrate ms: 200`, "7:30", "weekdays"},
		{`title "Late" › time.at 22:05 › phone.vibrate ms: 50`, "22:05", ""},
		{`title "Weekend" › time.at 6:00 sat sun › phone.vibrate ms: 50`, "6:00", "sat,sun"},
	} {
		d, _, errs := Parse(cat, c.text)
		if len(errs) > 0 {
			t.Fatalf("%s: %v", c.text, errs)
		}
		if d.At != c.at || d.Days != c.days {
			t.Errorf("%s: at %q days %q", c.text, d.At, d.Days)
		}
		if again := String(cat, d); again != c.text {
			t.Errorf("doesn't read back:\n%s\n%s", c.text, again)
		}
		if _, err := cat.Load(d.Source()); err != nil {
			t.Errorf("source doesn't load: %v\n%s", err, d.Source())
		}
		back, err := compose.FromSource(d.Source())
		if err != nil || String(cat, back) != c.text {
			t.Errorf("from the file: %v\n%s", err, String(cat, back))
		}
	}
	for _, bad := range []string{"time.at", "time.at 7", "time.at 25:00", "time.at seven", "time.at 7:30 weekdays sat"} {
		if _, _, errs := Parse(cat, bad); len(errs) == 0 {
			t.Errorf("read: %s", bad)
		}
	}
}
