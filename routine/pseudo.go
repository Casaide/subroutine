package routine

import (
	"fmt"
	"slices"
	"strings"
)

// Pseudo is the routine as one line of pseudo-code, the way the composer shows it: each
// step a part, category.name and its values, joined by ›; blocks in braces. It is a view of
// the stored form, one part per step, so nothing in it is lost or added.
func (r *Routine) Pseudo() string {
	var parts []string
	if r.When != "" {
		w := "when " + r.When
		if r.WhenAs != "event" {
			w += " as " + r.WhenAs
		}
		parts = append(parts, w)
	}
	if r.every != "" {
		parts = append(parts, "time.every "+r.every)
	}
	if r.At != "" {
		parts = append(parts, strings.TrimSpace("time.at "+r.At+" "+strings.ReplaceAll(r.Days, ",", " ")))
	}
	parts = append(parts, r.pseudo(r.steps))
	return strings.Join(parts, " › ")
}

func (r *Routine) pseudo(steps []step) string {
	out := make([]string, 0, len(steps))
	for _, s := range steps {
		out = append(out, r.part(s))
	}
	return strings.Join(out, " › ")
}

func (r *Routine) block(steps []step) string { return "{ " + r.pseudo(steps) + " }" }

func (r *Routine) part(s step) string {
	switch {
	case s.call != "":
		return strings.TrimSpace(s.call + " " + r.args(s.call, s.with))
	case s.run != "":
		return strings.TrimSpace("my." + s.run + " " + r.args("", s.with))
	case s.set != "":
		return "var.set " + s.set + " " + say(s.to)
	case s.stop:
		return "flow.stop"
	case s.isGive:
		return "flow.give " + say(s.give)
	case s.cond != nil:
		p := "flow.if " + sayCond(s.cond)
		if s.onceIf {
			p += " once"
		} else if s.once != "" {
			p += " once " + s.once
		}
		p += " " + r.block(s.then)
		if len(s.els) > 0 {
			p += " else " + r.block(s.els)
		}
		return p
	case s.isRep:
		return "flow.repeat " + r.block(s.repeat) + " until " + sayCond(s.until)
	case s.isTry:
		return "flow.try " + r.block(s.try) + " catch " + r.block(s.catch)
	case s.each != "":
		return fmt.Sprintf("flow.each %s as %s %s", s.each, s.as, r.block(s.do))
	}
	return "?"
}

// args are a step's values: those its verb declares, in that order, then any other by name.
func (r *Routine) args(verb string, with map[string]any) string {
	var names []string
	if verb != "" {
		for _, p := range r.cat.Params(verb) {
			if _, ok := with[p.Name]; ok {
				names = append(names, p.Name)
			}
		}
	}
	var extra []string
	for k := range with {
		if !slices.Contains(names, k) {
			extra = append(extra, k)
		}
	}
	slices.Sort(extra)
	out := []string{}
	for _, n := range append(names, extra...) {
		out = append(out, say(with[n]))
	}
	return strings.Join(out, " ")
}

func sayCond(c *cond) string {
	if c.op == "empty" || c.op == "notEmpty" {
		return say(c.value) + " " + c.op
	}
	return say(c.value) + " " + c.op + " " + say(c.than)
}

// say is one value: a word or ref as it is, text with spaces in quotes, a list in [ ].
func say(v any) string {
	switch v := v.(type) {
	case string:
		if v == "" || strings.ContainsAny(v, " \t\"") {
			return fmt.Sprintf("%q", v)
		}
		return v
	case []any:
		out := make([]string, len(v))
		for i, x := range v {
			out[i] = say(x)
		}
		return "[" + strings.Join(out, " ") + "]"
	case map[string]any:
		keys := slices.Sorted(func(yield func(string) bool) {
			for k := range v {
				if !yield(k) {
					return
				}
			}
		})
		out := make([]string, len(keys))
		for i, k := range keys {
			out[i] = k + ": " + say(v[k])
		}
		return "{" + strings.Join(out, ", ") + "}"
	case nil:
		return "nothing"
	}
	return fmt.Sprint(v)
}
