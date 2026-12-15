package plugin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/casaide/subroutine/plugin"
)

const manifest = `name: "dice", version: "0.1.0", verbs: {
	"dice.roll": {title: "Roll", tier: "read", result: "number", params: sides: int | *6}
	"dice.cup": {title: "Cup", tier: "read", result: "number", params: {}}
}`

func dice() plugin.Func {
	return plugin.New([]byte(manifest), map[string]plugin.Verb{
		"dice.roll": func(_ context.Context, p json.RawMessage) (any, error) {
			var in struct{ Sides int }
			if err := json.Unmarshal(p, &in); err != nil {
				return nil, err
			}
			return map[string]any{"value": in.Sides}, nil
		},
		"dice.cup": func(context.Context, json.RawMessage) (any, error) {
			return nil, plugin.Away("the cup is in the other room")
		},
	})
}

// A plugin written with New answers the same contract as an executable: its manifest
// for "manifest", otherwise one {verb, params} job in, JSON out.
func TestNew(t *testing.T) {
	f := dice()
	m, err := f(context.Background(), nil, "manifest")
	if err != nil || string(m) != manifest {
		t.Fatalf("manifest = %s, %v", m, err)
	}
	out, err := f(context.Background(), []byte(`{"verb": "dice.roll", "params": {"sides": 20}}`))
	if err != nil || string(out) != `{"value":20}` {
		t.Fatalf("roll = %s, %v", out, err)
	}
	if _, err := f(context.Background(), []byte(`{"verb": "dice.throw"}`)); err == nil || !strings.Contains(err.Error(), "dice.throw") {
		t.Fatalf("unknown verb: %v", err)
	}
	if _, err := f(context.Background(), []byte(`{"verb": "dice.cup"}`)); !errors.Is(err, plugin.ErrAway) {
		t.Fatalf("away: %v", err)
	}
}

// Run is what an executable plugin's main calls: the same Func, over args, stdin and
// stdout, with exit 75 when what it talks to is away.
func TestRun(t *testing.T) {
	var out, errs bytes.Buffer
	if code := plugin.Run(dice(), []string{"manifest"}, nil, &out, &errs); code != 0 || out.String() != manifest+"\n" {
		t.Fatalf("manifest: %d %q", code, out.String())
	}
	out.Reset()
	if code := plugin.Run(dice(), nil, strings.NewReader(`{"verb": "dice.roll", "params": {"sides": 4}}`), &out, &errs); code != 0 || out.String() != "{\"value\":4}\n" {
		t.Fatalf("roll: %d %q", code, out.String())
	}
	errs.Reset()
	if code := plugin.Run(dice(), nil, strings.NewReader(`{"verb": "dice.cup"}`), &out, &errs); code != 75 || !strings.Contains(errs.String(), "other room") {
		t.Fatalf("away: %d %q", code, errs.String())
	}
}
