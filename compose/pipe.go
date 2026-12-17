package compose

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/casaide/subroutine/routine"
)

// Pipes are the steps fed by the one before, as a pipe: the step before is named only so
// this one can read it, in the param a key would fill by itself (a list's items, or the
// answer for a map). Reading those, the name and that param say nothing a › doesn't, so
// the line leaves them out (Parse puts them back). Each is the fed step's path and the
// field it is fed in ("with.in"); "each" or "if" for a flow step fed the list (flow.each
// as drive, flow.if notEmpty once); or "-" on the place after a part whose name nothing reads.
func (d Draft) Pipes(cat *routine.Catalog) map[string]string {
	refs := map[string]int{}
	countRefs(d.Steps, refs)
	out := map[string]string{}
	var walk func(list []any, base string)
	walk = func(list []any, base string) {
		for i, x := range list {
			s, _ := x.(map[string]any)
			path := join(base, strconv.Itoa(i))
			for _, b := range blocks {
				if l, ok := s[b].([]any); ok {
					walk(l, path+"."+b)
				}
			}
			if s == nil {
				continue
			}
			// a part of Subroutine's own (list.count) is named only so a step can read it;
			// nothing does, so the name says nothing either: "-" on the place after it
			if as, _ := s["as"].(string); as != "" && refs[as] == 0 {
				if vb, ok := cat.Verb(fmt.Sprint(s["call"])); ok && vb.Result == "" && vb.Tier == "read" {
					out[Next(path)] = "-"
				}
			}
			if i == 0 {
				continue
			}
			prev, _ := list[i-1].(map[string]any)
			if f := fed(cat, prev, s, refs); f != "" {
				out[path] = "with." + f
			} else if f := fedFlow(cat, prev, s, refs); f != "" {
				out[path] = f
			}
		}
	}
	walk(d.Steps, "")
	return out
}

// fed is the param of s that prev feeds as a pipe, or "".
func fed(cat *routine.Catalog, prev, s map[string]any, refs map[string]int) string {
	as, _ := prev["as"].(string)
	from, _ := prev["call"].(string)
	verb, _ := s["call"].(string)
	with, _ := s["with"].(map[string]any)
	if as == "" || from == "" || verb == "" || refs[as] != 1 {
		return ""
	}
	pv, _ := cat.Verb(from)
	mapDone := false
	for _, p := range cat.Params(verb) {
		if p.Optional {
			continue
		}
		v, _ := with[p.Name].(string)
		switch p.Type {
		case "a list":
			if pv.Items != "" && v == "$"+as+"."+pv.Items {
				return p.Name
			}
		case "a map":
			if !mapDone && (v == "$"+as || pv.Items == "" && v == "$"+as+".value") {
				return p.Name
			}
			mapDone = true
		}
	}
	return ""
}

// fedFlow is what of a flow step prev feeds as a pipe: "each" for flow.each over prev's
// list, "if" for flow.if testing whether prev's list is empty (and once on the same list).
func fedFlow(cat *routine.Catalog, prev, s map[string]any, refs map[string]int) string {
	as, _ := prev["as"].(string)
	from, _ := prev["call"].(string)
	if as == "" || from == "" {
		return ""
	}
	items := "$" + as
	if vb, _ := cat.Verb(from); vb.Items != "" {
		items += "." + vb.Items
	}
	if each, _ := s["each"].(string); each != "" {
		if each == items && refs[as] == 1 {
			return "each"
		}
		return ""
	}
	c, _ := s["if"].(map[string]any)
	if c == nil || c["value"] != items || c["op"] != "empty" && c["op"] != "notEmpty" {
		return ""
	}
	if n := refs[as]; n == 1 && s["once"] == nil || n == 2 && s["once"] == items {
		return "if"
	}
	return ""
}

// countRefs counts how often each name is read in v: $name, $name.field, ${name…}.
func countRefs(v any, refs map[string]int) {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			countRefs(e, refs)
		}
	case map[string]any:
		for k, e := range x {
			if k != "as" {
				countRefs(e, refs)
			}
		}
	case string:
		for i := 0; i < len(x); i++ {
			if x[i] != '$' {
				continue
			}
			j := i + 1
			if j < len(x) && x[j] == '{' {
				j++
			}
			k := j
			for k < len(x) && (x[k] == '_' || x[k] == '-' || x[k] >= 'a' && x[k] <= 'z' || x[k] >= 'A' && x[k] <= 'Z' || x[k] >= '0' && x[k] <= '9') {
				k++
			}
			if k > j {
				refs[strings.TrimRight(x[j:k], "-")]++
			}
			i = k - 1
		}
	}
}

// Next is the path of the step after path in its list: "1.do.0" → "1.do.1".
func Next(path string) string {
	i := strings.LastIndex(path, ".")
	n, _ := strconv.Atoi(path[i+1:])
	return path[:i+1] + strconv.Itoa(n+1)
}
