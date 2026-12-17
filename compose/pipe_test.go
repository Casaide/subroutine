package compose

import (
	"strings"
	"testing"
)

// A step named only so the next can read its list is a pipe: the line leaves out the name
// and the fed param; read anywhere else, the name stays.
func TestPipes(t *testing.T) {
	cat := catalog(t)
	d := Draft{Steps: []any{
		map[string]any{"call": "volume.list", "as": "around"},
		map[string]any{"call": "list.sort", "with": map[string]any{"in": "$around.volumes", "field": "percent"}, "as": "near"},
		map[string]any{"call": "list.first", "with": map[string]any{"in": "$near.items", "n": 3.0}},
		map[string]any{"call": "task.create", "with": map[string]any{"title": "${near.items}"}},
	}}
	p := d.Pipes(cat)
	if p["1"] != "with.in" || p["2"] != "" {
		t.Fatalf("pipes: %v", p)
	}
	var line []string
	for _, tk := range d.Tokens(cat, "4") {
		if tk.Kind != "gap" {
			line = append(line, tk.Text)
		}
	}
	got := strings.Join(line, " ")
	if strings.Contains(got, "around") || !strings.Contains(got, "near =") {
		t.Errorf("line: %s", got)
	}
}
