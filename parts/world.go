package parts

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
)

//go:embed world.cue
var worldCUE string

// World is where time and chance come from. The language has neither of its own, so a
// host gives the real ones and a rehearsal gives a virtual clock and a seeded source.
type World struct {
	Now  func() time.Time
	Wait func(ctx context.Context, d time.Duration) error
	Int  func(lo, hi int) int // a whole number from lo to hi, both included
}

// Real is the world as it is: the wall clock, real waiting, unseeded chance.
func Real() World {
	return World{
		Now: time.Now,
		Wait: func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-t.C:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
		Int: func(lo, hi int) int { return lo + rand.IntN(hi-lo+1) },
	}
}

// Effects are the time and rand adapters over w.
func Effects(w World) map[string]Func {
	return map[string]Func{"time": timePart(w), "rand": randPart(w)}
}

type worldJob struct {
	Verb   string `json:"verb"`
	Params struct {
		For      string `json:"for"`
		From, To int
		In       []any `json:"in"`
	} `json:"params"`
}

func effect(name string, do func(ctx context.Context, job worldJob) (any, error)) Func {
	return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return manifestIn(worldCUE, name), nil
		}
		var job worldJob
		if err := json.Unmarshal(stdin, &job); err != nil {
			return nil, err
		}
		v, err := do(ctx, job)
		if err != nil {
			return nil, err
		}
		return json.Marshal(v)
	}
}

func timePart(w World) Func {
	return effect("time", func(ctx context.Context, job worldJob) (any, error) {
		switch job.Verb {
		case "time.now":
			t := w.Now()
			return map[string]any{"value": t.UnixMilli(), "text": t.Format(time.RFC3339), "hour": t.Hour(), "weekday": t.Weekday().String()}, nil
		case "time.wait":
			d, err := time.ParseDuration(job.Params.For)
			if err != nil {
				return nil, err
			}
			return map[string]any{}, w.Wait(ctx, d)
		}
		return nil, fmt.Errorf("time has no verb %s", job.Verb)
	})
}

func randPart(w World) Func {
	return effect("rand", func(ctx context.Context, job worldJob) (any, error) {
		p := job.Params
		switch job.Verb {
		case "rand.int":
			if p.To < p.From {
				return nil, fmt.Errorf("rand.int: to %d is below from %d", p.To, p.From)
			}
			return map[string]any{"value": w.Int(p.From, p.To)}, nil
		case "rand.pick":
			if len(p.In) == 0 {
				return nil, fmt.Errorf("rand.pick: nothing to pick from")
			}
			return map[string]any{"value": p.In[w.Int(0, len(p.In)-1)]}, nil
		}
		return nil, fmt.Errorf("rand has no verb %s", job.Verb)
	})
}

// manifestIn is one manifest from a file holding several after @@NAME lines.
func manifestIn(src, name string) []byte {
	for _, p := range strings.Split(src, "@@")[1:] {
		head, body, _ := strings.Cut(p, "\n")
		if strings.EqualFold(head, name) {
			return []byte(body)
		}
	}
	return nil
}
