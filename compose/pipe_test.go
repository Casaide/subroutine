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

// A part named only so a step could read it, which none does, shows no name.
func TestPipesUnreadName(t *testing.T) {
	cat := catalog(t)
	d := Draft{Steps: []any{
		map[string]any{"call": "volume.list", "as": "volumes"},
		map[string]any{"call": "list.first", "with": map[string]any{"in": "$volumes.volumes"}, "as": "first"},
		map[string]any{"call": "list.count", "with": map[string]any{"in": "$first.items"}, "as": "count"},
	}}
	var line []string
	for _, tk := range d.Tokens(cat, "3") {
		if tk.Kind != "gap" {
			line = append(line, tk.Text)
		}
	}
	if got := strings.Join(line, " "); strings.Contains(got, "=") || strings.Contains(got, "$") {
		t.Errorf("line: %s", got)
	}
}
