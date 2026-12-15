package suite

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/casaide/subroutine/host"
	"github.com/casaide/subroutine/parts"
	"github.com/casaide/subroutine/sim/check"
)

func rehearse(t *testing.T, routineSrc string, seeds int) (map[string]check.Verdict, int) {
	t.Helper()
	src, err := os.ReadFile("testdata/tidy.test.cue")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	h, err := host.NewIn(ctx, "", parts.Real(), s.Manifests()...)
	if err != nil {
		t.Fatal(err)
	}
	set, err := h.LoadSet(map[string][]byte{"tidy.cue": []byte(routineSrc)})
	if err != nil {
		t.Fatal(err)
	}
	s.Seeds = seeds
	rep, err := s.Run(ctx, h.Cat, set)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]check.Verdict{}
	for _, v := range rep.Verdicts {
		out[v.ID] = v
	}
	return out, len(rep.Runs)
}

// A test file rehearses a routine against twins written in the language, in every
// situation with every seed, and judges its rules.
func TestSuite(t *testing.T) {
	good, err := os.ReadFile("testdata/tidy.cue")
	if err != nil {
		t.Fatal(err)
	}
	v, runs := rehearse(t, string(good), 5)
	if runs != 15 {
		t.Errorf("runs = %d, want 3 situations x 5 seeds", runs)
	}
	for _, id := range []string{"leaves-room", "cleans-full", "stops-on-failure"} {
		if v[id].Status != check.Met {
			t.Errorf("%s: %s %s %+v", id, v[id].Status, v[id].Reason, v[id].Failures)
		}
	}
	// a bug: tidies anything over 30
	bad := strings.Replace(string(good), `than: "$over"`, `than: 30`, 1)
	v, _ = rehearse(t, bad, 5)
	if v["leaves-room"].Status != check.NotMet || len(v["leaves-room"].Failures) == 0 {
		t.Errorf("bug not found: %+v", v["leaves-room"])
	}
}

// The same seed gives the same run.
func TestSuiteIsDeterministic(t *testing.T) {
	good, _ := os.ReadFile("testdata/tidy.cue")
	a, _ := rehearse(t, string(good), 3)
	b, _ := rehearse(t, string(good), 3)
	for id := range a {
		if a[id].Status != b[id].Status || a[id].Runs != b[id].Runs {
			t.Errorf("%s: %+v then %+v", id, a[id], b[id])
		}
	}
}

// A test file that is wrong says where.
func TestParseRefuses(t *testing.T) {
	for _, bad := range []string{
		`twins: {}`, // no test
		`test: "x", rules: r: {title: "R", check: "expect"}`, // bad check
		`test: "x", situations: s: {title: "S", faults: [{kind: "melted", twin: "a"}]}`,
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("parsed %s", bad)
		}
	}
}
