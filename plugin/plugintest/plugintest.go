// Package plugintest checks a plugin keeps the contract every host relies on.
package plugintest

import (
	"context"
	"fmt"
	"testing"

	"github.com/casaide/subroutine/plugin"
	"github.com/casaide/subroutine/routine"
)

// Check says what, if anything, is wrong with f as the plugin called name: its manifest
// must compile, name itself, and offer at least one verb.
func Check(ctx context.Context, name string, f plugin.Func) error {
	m, err := f(ctx, nil, "manifest")
	if err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	cat, err := routine.NewCatalog(routine.Facts{}, m)
	if err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	verbs := cat.Verbs()
	if len(verbs) == 0 {
		return fmt.Errorf("manifest offers no verbs")
	}
	for _, v := range verbs {
		if o, _ := cat.Owner(v); o.Adapter != name {
			return fmt.Errorf("%s belongs to %q, not %q", v, o.Adapter, name)
		}
	}
	return nil
}

// Contract fails t when f breaks the contract.
func Contract(t testing.TB, name string, f plugin.Func) {
	t.Helper()
	if err := Check(context.Background(), name, f); err != nil {
		t.Fatal(err)
	}
}
