package parts

import (
	"context"
	"encoding/json"
	"time"

	"github.com/casaide/subroutine/sim"
)

// Epoch is where a rehearsal's virtual clock starts: time 0 reads as this.
var Epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// In is a rehearsal's world as time and rand see it: virtual time from Epoch, waiting
// that moves the clock on, chance from the world's seed.
func In(w *sim.World) World {
	return World{
		Now: func() time.Time { return Epoch.Add(time.Duration(w.Now()) * time.Millisecond) },
		Wait: func(ctx context.Context, d time.Duration) error {
			w.Advance(d.Milliseconds())
			return ctx.Err()
		},
		Int: w.Rand.Int,
	}
}

// Twins are twins for time and chance ("clock" answers time.*, "chance" rand.*), so a
// routine that reads the time or rolls a die replays exactly for a seed, and a Clock
// fault moves what time.now says.
func Twins() []sim.Twin {
	return []sim.Twin{effectTwin{"clock", "time", []string{"time.now", "time.wait"}}, effectTwin{"chance", "rand", []string{"rand.int", "rand.pick"}}}
}

type effectTwin struct {
	name, part string
	verbs      []string
}

func (t effectTwin) Name() string    { return t.name }
func (t effectTwin) Verbs() []string { return t.verbs }

func (t effectTwin) Call(w *sim.World, verb string, params map[string]any) (any, error) {
	in, err := json.Marshal(map[string]any{"verb": verb, "params": params})
	if err != nil {
		return nil, err
	}
	out, err := Effects(In(w))[t.part](context.Background(), in)
	if err != nil {
		return nil, err
	}
	var v any
	return v, json.Unmarshal(out, &v)
}
