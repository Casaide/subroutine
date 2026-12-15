// Package std is the standard plugins: list, num, text and map for the pieces that sit
// between reads and acts in a chain (narrowing, sorting, counting, sums), and time and rand
// over a World. They are ordinary plugins written against package plugin and checked by
// plugintest like any other; a host loads them the way it loads a folder of executables.
package std

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/casaide/subroutine/plugin"
)

//go:embed list.cue
var listManifest []byte

// Func is a plugin, as package plugin defines it.
type Func = plugin.Func

// Plugins are the standard plugins that need no World, by name.
func Plugins() map[string]Func {
	return map[string]Func{"list": List(), "num": num(), "text": text(), "map": mapParts()}
}

type listJob struct {
	Verb   string `json:"verb"`
	Params struct {
		In    []any  `json:"in"`
		Field string `json:"field"`
		Op    string `json:"op"`
		Value any    `json:"value"`
		Desc  bool   `json:"desc"`
		N     int    `json:"n"`
		At    int    `json:"at"`
	} `json:"params"`
}

// List is the list.* parts.
func List() Func {
	return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return listManifest, nil
		}
		var job listJob
		if err := json.Unmarshal(stdin, &job); err != nil {
			return nil, err
		}
		p := job.Params
		in := p.In
		if in == nil {
			in = []any{}
		}
		switch job.Verb {
		case "list.where":
			out := []any{}
			for _, x := range in {
				if holds(field(x, p.Field), p.Op, p.Value) {
					out = append(out, x)
				}
			}
			return json.Marshal(map[string]any{"items": out})
		case "list.sort":
			out := slices.Clone(in)
			slices.SortStableFunc(out, func(a, b any) int {
				c := compare(field(a, p.Field), field(b, p.Field))
				if p.Desc {
					return -c
				}
				return c
			})
			return json.Marshal(map[string]any{"items": out})
		case "list.first":
			n := max(p.N, 1)
			return json.Marshal(map[string]any{"items": in[:min(n, len(in))]})
		case "list.get":
			at := p.At
			if at < 0 {
				at += len(in)
			}
			if at < 0 || at >= len(in) {
				return nil, fmt.Errorf("list.get: no item at %d of %d", p.At, len(in))
			}
			return json.Marshal(map[string]any{"value": in[at]})
		case "list.count":
			return json.Marshal(map[string]any{"count": len(in)})
		}
		return nil, fmt.Errorf("list: no verb %s", job.Verb)
	}
}

func field(x any, name string) any {
	m, _ := x.(map[string]any)
	return m[name]
}

func holds(v any, op string, want any) bool {
	switch op {
	case "=":
		return equal(v, want)
	case "!=":
		return !equal(v, want)
	}
	a, ok1 := v.(float64)
	b, ok2 := want.(float64)
	if !ok1 || !ok2 {
		return false
	}
	if op == ">" {
		return a > b
	}
	return a < b
}

func equal(a, b any) bool { return fmt.Sprint(a) == fmt.Sprint(b) }

func compare(a, b any) int {
	x, ok1 := a.(float64)
	y, ok2 := b.(float64)
	if ok1 && ok2 {
		return cmp.Compare(x, y)
	}
	return cmp.Compare(fmt.Sprint(a), fmt.Sprint(b))
}
