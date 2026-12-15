package compose

import (
	"strings"
	"testing"
)

// Every example reads as a draft, and a draft's routine file reads back as the same draft.
func TestExamples(t *testing.T) {
	ex := Examples()
	if len(ex) < 10 {
		t.Fatalf("only %d examples", len(ex))
	}
	for _, e := range ex {
		d, err := FromSource(e.Source)
		if err != nil || len(d.Steps) == 0 || e.Title == "" || e.About == "" {
			t.Errorf("%s: %v %+v", e.Name, err, e)
			continue
		}
		back, err := FromSource(d.Source())
		if err != nil || back.String() != d.String() {
			t.Errorf("%s: round trip: %v\n%s\n%s", e.Name, err, d, back)
		}
		if strings.Contains(e.About, "//") {
			t.Errorf("%s: about %q", e.Name, e.About)
		}
	}
}
