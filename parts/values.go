package parts

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

//go:embed values.cue
var valuesCUE string

// manifestOf is one manifest from values.cue, which holds several after @@NAME lines.
func manifestOf(name string) []byte { return manifestIn(valuesCUE, name) }

type valueJob struct {
	Verb   string `json:"verb"`
	Params struct {
		A    any    `json:"a"`
		B    any    `json:"b"`
		In   any    `json:"in"`
		With string `json:"with"`
		Key  string `json:"key"`
		To   any    `json:"to"`
	} `json:"params"`
}

// value is a part that gives {value: ...}.
func value(name string, do func(verb string, p valueJob) (any, error)) Func {
	return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return manifestOf(name), nil
		}
		var job valueJob
		if err := json.Unmarshal(stdin, &job); err != nil {
			return nil, err
		}
		v, err := do(job.Verb, job)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"value": v})
	}
}

var errDivZero = errors.New("can't divide by zero")

func num() Func {
	return value("num", func(verb string, j valueJob) (any, error) {
		a, _ := j.Params.A.(float64)
		b, _ := j.Params.B.(float64)
		switch verb {
		case "num.add":
			return a + b, nil
		case "num.sub":
			return a - b, nil
		case "num.mul":
			return a * b, nil
		case "num.div", "num.mod":
			if b == 0 {
				return nil, errDivZero
			}
			if verb == "num.div" {
				return a / b, nil
			}
			return math.Mod(a, b), nil
		case "num.min":
			return math.Min(a, b), nil
		case "num.max":
			return math.Max(a, b), nil
		case "num.round":
			return math.Round(a), nil
		}
		return nil, fmt.Errorf("num: no verb %s", verb)
	})
}

func text() Func {
	return value("text", func(verb string, j valueJob) (any, error) {
		a, _ := j.Params.A.(string)
		b, _ := j.Params.B.(string)
		switch verb {
		case "text.join":
			xs, _ := j.Params.In.([]any)
			out := make([]string, len(xs))
			for i, x := range xs {
				out[i] = fmt.Sprint(x)
			}
			return strings.Join(out, j.Params.With), nil
		case "text.split":
			return strings.Split(a, j.Params.With), nil
		case "text.has":
			return strings.Contains(a, b), nil
		case "text.length":
			return len([]rune(a)), nil
		}
		return nil, fmt.Errorf("text: no verb %s", verb)
	})
}

func mapParts() Func {
	return value("map", func(verb string, j valueJob) (any, error) {
		m, _ := j.Params.In.(map[string]any)
		switch verb {
		case "map.get":
			return m[j.Params.Key], nil
		case "map.set":
			out := maps.Clone(m)
			if out == nil {
				out = map[string]any{}
			}
			out[j.Params.Key] = j.Params.To
			return out, nil
		case "map.keys":
			return slices.Sorted(maps.Keys(m)), nil
		}
		return nil, fmt.Errorf("map: no verb %s", verb)
	})
}
