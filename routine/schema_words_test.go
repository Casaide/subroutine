package routine

import (
	"strings"
	"testing"
)

// A routine that breaks the schema says where, in its own file, and how to fix it: not CUE
// paths and positions in Helm's own schema.
func TestSchemaErrorsSayHowToFix(t *testing.T) {
	cases := []struct{ src, want, not string }{
		{`name: "cal", title: "Cal", place: "station", params: {}
steps: [{call: "event.list", title: "Today", as: "watch-list"}]`,
			`cal.cue line 2: step 1 (Today) is named "watch-list", but a step's name starts with a small letter and has only letters and digits: write as: "watchList"`, "helm.cue"},
		{`name: "My Cal", title: "Cal", place: "station", params: {}
steps: [{call: "event.list", title: "Today"}]`,
			`cal.cue line 1: the routine is named "My Cal", but a routine's name has only small letters, digits and dashes: write name: "my-cal"`, "#Routine"},
	}
	for _, c := range cases {
		_, failed := calendar(t).LoadEach(map[string][]byte{"cal.cue": []byte(c.src)})
		if len(failed) != 1 {
			t.Fatalf("failed: %v", failed)
		}
		got := failed[0].Error()
		if !strings.Contains(got, c.want) || strings.Contains(got, c.not) {
			t.Errorf("got %q\nwant %q", got, c.want)
		}
	}
}
