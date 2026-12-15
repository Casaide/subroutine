package compose

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/casaide/subroutine/diag"
	"github.com/casaide/subroutine/routine"
)

// Diagnose finds what stops the draft running, or will likely go wrong, before it runs:
// verbs no adapter has, params it doesn't take or misses, and names it reads that aren't
// there. seen are what steps gave on a rehearsal, by path (nil if none ran): with them, a
// missing field names the fields the items really have.
func (d Draft) Diagnose(cat *routine.Catalog, seen map[string]any) diag.List {
	var out diag.List
	d.walk(d.Steps, "", func(path string, s Step) {
		out = append(out, d.diagnoseStep(cat, seen, path, s)...)
	})
	return out
}

// walk visits every step, inner ones too, with its path.
func (d Draft) walk(list []any, base string, f func(path string, s Step)) {
	for i, x := range list {
		s, ok := x.(Step)
		if !ok {
			m, _ := x.(map[string]any)
			s = m
		}
		if s == nil {
			continue
		}
		p := join(base, strconv.Itoa(i))
		f(p, s)
		for _, b := range blocks {
			if inner, ok := s[b].([]any); ok {
				d.walk(inner, p+"."+b, f)
			}
		}
	}
}

func (d Draft) diagnoseStep(cat *routine.Catalog, seen map[string]any, path string, s Step) diag.List {
	var out diag.List
	scope := d.Scope(cat, path)
	with, _ := s["with"].(map[string]any)
	if id, ok := s["call"].(string); ok {
		if _, known := cat.Verb(id); !known {
			dg := diag.Diagnostic{Severity: diag.Error, Code: "unknown-verb", Step: path, Field: "call",
				Message: fmt.Sprintf("no adapter here has `%s`", id), Label: "not a verb here"}
			for _, v := range diag.Near(id, catVerbs(cat)) {
				dg.Fixes = append(dg.Fixes, diag.Fix{Say: "use " + v, Step: path, Field: "call", Value: v})
			}
			if len(dg.Fixes) == 0 {
				dg.Notes = append(dg.Notes, "its adapter may not be installed: sub finds plugins in -plugins, $SUBROUTINE_PLUGINS or ~/.local/share/subroutine/plugins")
			}
			return append(out, dg)
		}
		params := cat.Params(id)
		takes := takesNote(id, params)
		var names []string
		for _, p := range params {
			names = append(names, p.Name)
		}
		for _, k := range sortedKeys(with) { // a value written in that the param can't take
			if !slices.Contains(names, k) || isRef(with[k]) {
				continue
			}
			if pe := cat.ExplainParam(id, k, with[k]); pe != nil {
				out = append(out, diag.Diagnostic{Severity: diag.Error, Code: "bad-value", Step: path, Field: "with." + k,
					Message: pe.Error(), Label: "it can't take this", Notes: []string{takes}})
			}
		}
		meant := map[string]bool{} // a misspelt param's fix fills the one it meant
		for _, k := range sortedKeys(with) {
			if slices.Contains(names, k) {
				continue
			}
			dg := diag.Diagnostic{Severity: diag.Error, Code: "unknown-param", Step: path, Field: "with." + k,
				Message: fmt.Sprintf("%s has no param `%s`", id, k), Label: "not one of its params", Notes: []string{takes}}
			for _, n := range diag.Near(k, names) {
				meant[n] = true
				dg.Fixes = append(dg.Fixes, diag.Fix{Say: fmt.Sprintf("did you mean `%s`? write %s: %s", n, n, sayValue(with[k])), Step: path, Field: "with." + n, Value: with[k]})
			}
			out = append(out, dg)
		}
		for _, p := range params {
			if _, given := with[p.Name]; given || p.Optional || meant[p.Name] {
				continue
			}
			if _, isList := p.Default.([]any); p.Default != nil && !isList {
				continue
			}
			dg := diag.Diagnostic{Severity: diag.Error, Code: "missing-param", Step: path, Field: "with." + p.Name,
				Message: fmt.Sprintf("%s needs param `%s` (%s), and it isn't given", id, p.Name, p.Type),
				Label:   fmt.Sprintf("`%s` is missing", p.Name), Notes: []string{takes}}
			for _, c := range p.Choices {
				dg.Fixes = append(dg.Fixes, diag.Fix{Say: fmt.Sprintf("add %s: %s", p.Name, sayValue(c)), Step: path, Field: "with." + p.Name, Value: c})
			}
			if p.Name == "field" { // a field of the items that come in
				fields, where := itemFields(cat, scope, seen, with)
				if len(fields) > 0 {
					dg.Notes = append(dg.Notes, fmt.Sprintf("the items of %s have: %s", where, strings.Join(fields, ", ")))
					for _, f := range fields {
						dg.Fixes = append(dg.Fixes, diag.Fix{Say: fmt.Sprintf("add field: %s", f), Step: path, Field: "with.field", Value: f})
					}
				}
			}
			if len(dg.Fixes) == 0 { // what in scope would do, latest first
				for i := len(scope) - 1; i >= 0 && len(dg.Fixes) < 3; i-- {
					n := scope[i]
					ref := ""
					switch {
					case p.Type == "a list" && n.Items != "":
						ref = "$" + n.Name + "." + n.Items
					case p.Type == "a map" && n.Items == "" && !n.Item:
						ref = "$" + n.Name
					case p.Type == "a map" && n.Item:
						ref = "$" + n.Name
					}
					if ref != "" {
						dg.Fixes = append(dg.Fixes, diag.Fix{Say: fmt.Sprintf("add %s: %s", p.Name, ref), Step: path, Field: "with." + p.Name, Value: ref})
					}
				}
			}
			if len(dg.Fixes) == 0 && p.Type != "a list" && p.Type != "a map" {
				dg.Fixes = append(dg.Fixes, diag.Fix{Say: fmt.Sprintf("add %s: … (%s)", p.Name, p.Type), Step: path})
			}
			if len(dg.Fixes) == 0 {
				dg.Notes = append(dg.Notes, fmt.Sprintf("nothing before it gives %s: put a step that does first, or write one like %s: %s", p.Type, p.Name, map[string]string{"a list": "[1, 2, 3]", "a map": "{name: \"x\"}"}[p.Type]))
			}
			out = append(out, dg)
		}
	}
	// What it reads must be there, and be what the param takes.
	var params []routine.Param
	if id, ok := s["call"].(string); ok {
		params = cat.Params(id)
	}
	for _, k := range sortedKeys(with) {
		ref, ok := with[k].(string)
		if !ok || !strings.HasPrefix(ref, "$") {
			continue
		}
		if dg, bad := checkRef(scope, seen, path, "with."+k, ref); bad {
			if dg.Code == "unknown-name" {
				dg.Fixes = append(dg.Fixes, d.nameIt(cat, seen, path, k, ref)...)
			}
			out = append(out, dg)
			continue
		}
		for _, p := range params {
			if p.Name != k || p.Type != "a list" || strings.Contains(ref, ".") {
				continue
			}
			for _, n := range scope {
				if "$"+n.Name == ref && n.Items != "" {
					fix := ref + "." + n.Items
					out = append(out, diag.Diagnostic{Severity: diag.Error, Code: "wrong-type", Step: path, Field: "with." + k,
						Message: fmt.Sprintf("`%s` takes a list, and `%s` is the whole answer of %s", k, ref, n.Verb),
						Label:   "the answer, not its list",
						Notes:   []string{fmt.Sprintf("%s's list is in its field `%s`", ref, n.Items)},
						Fixes:   []diag.Fix{{Say: fmt.Sprintf("write %s: %s", k, fix), Step: path, Field: "with." + k, Value: fix}}})
				}
			}
		}
	}
	return out
}

// checkRef says what is wrong with $root.field..., if anything.
func checkRef(scope []Name, seen map[string]any, path, field, ref string) (diag.Diagnostic, bool) {
	parts := strings.Split(strings.TrimPrefix(ref, "$"), ".")
	var names []string
	byName := map[string]Name{}
	for _, n := range scope {
		names = append(names, n.Name)
		byName[n.Name] = n
	}
	if parts[0] == "error" || parts[0] == "state" {
		return diag.Diagnostic{}, false
	}
	n, ok := byName[parts[0]]
	if !ok {
		dg := diag.Diagnostic{Severity: diag.Error, Code: "unknown-name", Step: path, Field: field,
			Message: fmt.Sprintf("there is no `$%s` here", parts[0]), Label: "not a name in scope"}
		if len(names) > 0 {
			dg.Notes = append(dg.Notes, "names here: $"+strings.Join(names, ", $"))
		} else {
			dg.Notes = append(dg.Notes, "nothing has been named before this step")
		}
		var fixes []string
		for _, s := range scope { // a field of an answer that has that name: $wifi1.networks
			if v, ok := seen[s.stepPath(seen)].(map[string]any); ok {
				if _, has := v[parts[0]]; has {
					fixes = append(fixes, "$"+s.Name+"."+strings.Join(parts, "."))
				}
			}
			if s.Items == parts[0] {
				fixes = append(fixes, "$"+s.Name+"."+strings.Join(parts, "."))
			}
		}
		for _, near := range diag.Near(parts[0], names) {
			fixes = append(fixes, "$"+near+strings.TrimPrefix(ref, "$"+parts[0]))
		}
		for _, f := range uniq(fixes) {
			dg.Fixes = append(dg.Fixes, diag.Fix{Say: "write " + strings.TrimPrefix(field, "with.") + ": " + f, Step: path, Field: field, Value: f})
		}
		return dg, true
	}
	// A field it reads must be in what that name gave, when a rehearsal shows it.
	v, ok := seen[n.stepPath(seen)].(map[string]any)
	if !ok || len(parts) < 2 {
		return diag.Diagnostic{}, false
	}
	if _, has := v[parts[1]]; has {
		return diag.Diagnostic{}, false
	}
	keys := sortedKeys(v)
	dg := diag.Diagnostic{Severity: diag.Error, Code: "unknown-field", Step: path, Field: field,
		Message: fmt.Sprintf("`$%s` has no field `%s`", parts[0], parts[1]), Label: "not in what it gave",
		Notes: []string{fmt.Sprintf("$%s has: %s", parts[0], strings.Join(keys, ", "))}}
	for _, near := range diag.Near(parts[1], keys) {
		f := "$" + parts[0] + "." + near
		dg.Fixes = append(dg.Fixes, diag.Fix{Say: "write " + strings.TrimPrefix(field, "with.") + ": " + f, Step: path, Field: field, Value: f})
	}
	return dg, true
}

// nameIt helps where $root names nothing but an earlier unnamed step gave a root field:
// name that step, then read its field.
func (d Draft) nameIt(cat *routine.Catalog, seen map[string]any, path, param, ref string) []diag.Fix {
	root, rest, _ := strings.Cut(strings.TrimPrefix(ref, "$"), ".")
	parts := strings.Split(path, ".")
	n, _ := strconv.Atoi(parts[len(parts)-1])
	var out []diag.Fix
	for i := n - 1; i >= 0; i-- {
		before := strings.Join(append(parts[:len(parts)-1:len(parts)-1], strconv.Itoa(i)), ".")
		s := d.Step(before)
		id, _ := s["call"].(string)
		if _, named := s["as"]; named || id == "" {
			continue
		}
		vb, _ := cat.Verb(id)
		v, _ := seen[before].(map[string]any)
		_, has := v[root]
		if vb.Items != root && !has {
			continue
		}
		_, fn, _ := strings.Cut(id, ".")
		name := "around"
		if fn != "scan" {
			name = fn
		}
		what, read := "its "+root, "$"+name+"."+root
		if root == "" { // a bare $: the whole result
			what, read = "it", "$"+name
		}
		if rest != "" {
			read += "." + rest
		}
		out = append(out, diag.Fix{Say: fmt.Sprintf("name the step that gives it, then read %s: %s = %s › … %s: %s", what, name, id, param, read),
			Step: before, Field: "as", Value: name})
		break
	}
	return out
}

// stepPath is where a name was given: the seen map is keyed by path, and names are kept on
// Name by the path that gave them (set by Scope's caller through seenNames); without it, "".
func (n Name) stepPath(seen map[string]any) string {
	if p, ok := seen["$"+n.Name].(string); ok {
		return p
	}
	return ""
}

// Seen turns what a rehearsal's steps gave, by path, into what Diagnose takes: each path's
// value, and each name's path.
func (d Draft) Seen(values map[string]any) map[string]any {
	out := map[string]any{}
	for p, v := range values {
		out[p] = v
	}
	d.walk(d.Steps, "", func(path string, s Step) {
		if as, _ := s["as"].(string); as != "" {
			out["$"+as] = path
		}
	})
	return out
}

// itemFields are the fields of the items the step takes in (with.in), from a rehearsal when
// one ran, else from what the entity declares.
func itemFields(cat *routine.Catalog, scope []Name, seen map[string]any, with map[string]any) ([]string, string) {
	in, _ := with["in"].(string)
	if !strings.HasPrefix(in, "$") {
		return nil, ""
	}
	parts := strings.Split(strings.TrimPrefix(in, "$"), ".")
	for _, n := range scope {
		if n.Name != parts[0] {
			continue
		}
		var v any = seen[n.stepPath(seen)]
		if len(parts) == 1 && n.Items != "" { // the whole answer: its list
			parts = append(parts, n.Items)
			in += "." + n.Items
		}
		for _, f := range parts[1:] {
			m, _ := v.(map[string]any)
			v = m[f]
		}
		if l, ok := v.([]any); ok && len(l) > 0 {
			set := map[string]bool{}
			var nums, rest []string
			for _, it := range l {
				m, _ := it.(map[string]any)
				for _, k := range sortedKeys(m) {
					if set[k] {
						continue
					}
					set[k] = true
					if isNumber(m[k]) {
						nums = append(nums, k)
					} else {
						rest = append(rest, k)
					}
				}
			}
			return append(nums, rest...), in // numbers first: what sorting and comparing want
		}
		if e, ok := cat.Entity(n.Entity); ok {
			var fields []string
			for k := range e.Fields {
				fields = append(fields, k)
			}
			sort.Strings(fields)
			return fields, in
		}
	}
	return nil, ""
}

func takesNote(id string, params []routine.Param) string {
	var p []string
	for _, x := range params {
		opt := ""
		if x.Optional {
			opt = "?"
		}
		p = append(p, fmt.Sprintf("%s%s (%s)", x.Name, opt, x.Type))
	}
	if len(p) == 0 {
		return id + " takes nothing"
	}
	return id + " takes: " + strings.Join(p, ", ")
}

func sayValue(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case nil:
		return "…"
	}
	return fmt.Sprint(v)
}

func catVerbs(cat *routine.Catalog) []string { return cat.Verbs() }

func sortedKeys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func uniq(l []string) []string {
	var out []string
	for _, s := range l {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func isNumber(v any) bool {
	switch v.(type) {
	case float64, float32, int, int64, int32:
		return true
	}
	return false
}

// isRef: a value read from a name ($x.y) or written with one (${x.y}), known only at run.
func isRef(v any) bool {
	s, ok := v.(string)
	return ok && strings.Contains(s, "$")
}
