package plugintest_test

import (
	"context"
	"testing"

	"github.com/casaide/subroutine/plugin"
	"github.com/casaide/subroutine/plugin/plugintest"
	"github.com/casaide/subroutine/std"
)

// Every standard plugin keeps the contract a plugin from anywhere else has to.
func TestStandardPlugins(t *testing.T) {
	all := std.Plugins()
	for name, f := range std.Effects(std.Real()) {
		all[name] = f
	}
	for name, f := range all {
		t.Run(name, func(t *testing.T) { plugintest.Contract(t, name, f) })
	}
}

// A manifest that names another plugin, or no verbs, breaks the contract.
func TestContractRefuses(t *testing.T) {
	for name, m := range map[string]string{
		"wrong name": `name: "other", version: "0.1.0", verbs: {"other.x": {title: "X", tier: "read", result: "number", params: {}}}`,
		"no verbs":   `name: "dice", version: "0.1.0", verbs: {}`,
		"not cue":    `name: "dice" verbs {`,
	} {
		f := plugin.New([]byte(m), nil)
		if err := plugintest.Check(context.Background(), "dice", f); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// A good manifest passes.
func TestContractPasses(t *testing.T) {
	m := `name: "dice", version: "0.1.0", verbs: {"dice.roll": {title: "Roll", tier: "read", result: "number", params: {}}}`
	plugintest.Contract(t, "dice", plugin.New([]byte(m), nil))
}
