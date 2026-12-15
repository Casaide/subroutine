package diag

import (
	"strings"
	"testing"
)

func TestNear(t *testing.T) {
	if got := Near("feild", []string{"in", "field", "desc"}); len(got) != 1 || got[0] != "field" {
		t.Errorf("Near = %v", got)
	}
	if got := Near("zzz", []string{"in", "field"}); len(got) != 0 {
		t.Errorf("Near far = %v", got)
	}
}

// Render points under the source at the field, else the verb, and ends with how many stop it.
func TestRender(t *testing.T) {
	src := Source{Name: "inline", Text: "a.b x=1", Spans: map[string]Range{"0 call": {0, 3}, "0 with.x": {4, 7}}}
	var b strings.Builder
	Render(&b, src, List{{Severity: Error, Code: "c", Message: "m", Step: "0", Field: "with.x", Label: "here",
		Notes: []string{"n"}, Fixes: []Fix{{Say: "do it"}}}}, Plain)
	want := "error[c]: m\n --> inline\n  |\n1 | a.b x=1\n  |     ^^^ here\n  |\n  = note: n\nhelp: do it\n\nerror: 1 problem stops it running\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}
