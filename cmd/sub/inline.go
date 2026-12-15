package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/casaide/subroutine/compose"
)

// isInline: an argument that is no file is a program written inline.
func isInline(arg string) bool {
	if strings.HasSuffix(arg, ".cue") {
		return false
	}
	_, err := os.Stat(arg)
	return err != nil
}

// givesLast makes a program that gives nothing give what its last step gave, so a
// one-liner prints its answer.
func givesLast(d compose.Draft) compose.Draft {
	if len(d.Steps) == 0 {
		return d
	}
	last, _ := d.Steps[len(d.Steps)-1].(map[string]any)
	if last["call"] == nil && last["run"] == nil {
		return d
	}
	as, _ := last["as"].(string)
	if as == "" {
		as = "answer"
		d, _ = d.Set(fmt.Sprint(len(d.Steps)-1), "as", as)
	}
	d.Steps = append(d.Steps, compose.Step{"give": "$" + as})
	return d
}

// defaultPlugins is where installed plugins live unless -plugins says: $SUBROUTINE_PLUGINS,
// else ~/.local/share/subroutine/plugins when it is there. HELM_PLUGINS and
// ~/.local/share/helm/plugins, from before Subroutine was its own module, still work.
func defaultPlugins() string {
	for _, env := range []string{"SUBROUTINE_PLUGINS", "HELM_PLUGINS"} {
		if p := os.Getenv(env); p != "" {
			return p
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	for _, name := range []string{"subroutine", "helm"} {
		p := filepath.Join(home, ".local", "share", name, "plugins")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
