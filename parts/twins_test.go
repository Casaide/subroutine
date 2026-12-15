package parts

import (
	"context"
	"testing"

	"github.com/casaide/subroutine/sim"
)

// Time and chance in a rehearsal come from the world: virtual time from Epoch, waiting
// moves the clock, and the same seed picks the same numbers.
func TestTwinsAreTheWorlds(t *testing.T) {
	run := func(seed int) (any, any, int64) {
		w := sim.NewWorld(seed)
		for _, tw := range Twins() {
			if err := w.Add(tw); err != nil {
				t.Fatal(err)
			}
		}
		ctx := context.Background()
		if _, err := w.Call(ctx, "time.wait", map[string]any{"for": "90s"}); err != nil {
			t.Fatal(err)
		}
		now, err := w.Call(ctx, "time.now", nil)
		if err != nil {
			t.Fatal(err)
		}
		n, err := w.Call(ctx, "rand.int", map[string]any{"from": 1, "to": 1000})
		if err != nil {
			t.Fatal(err)
		}
		return now.(map[string]any)["text"], n.(map[string]any)["value"], w.Now()
	}
	text, a, ms := run(7)
	if text != "2026-01-01T00:01:30Z" || ms != 90000 {
		t.Errorf("after a 90s wait: %v at %d ms", text, ms)
	}
	if _, b, _ := run(7); a != b {
		t.Errorf("seed 7 picked %v then %v", a, b)
	}
	same := true
	for seed := 8; seed < 12; seed++ {
		if _, b, _ := run(seed); b != a {
			same = false
		}
	}
	if same {
		t.Error("every seed picked the same number")
	}
}
