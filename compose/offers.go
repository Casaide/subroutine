package compose

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/casaide/subroutine/routine"
)

// Offer is a next step that exploring a picture suggests: pressed, it goes in after the step
// the picture is of.
type Offer struct {
	Label string // "Over 90%"
	Key   string // the routine it is: list.where
	Step  Step
}

// Offers are the steps that follow from what the step at path gives, drawn as p; picked is
// the index of an item picked in it, or -1.
func (d Draft) Offers(cat *routine.Catalog, path string, p Picture, picked int) []Offer {
	st := d.Step(path)
	name, _ := st["as"].(string)
	if name == "" || len(p.Marks) == 0 && p.Kind != "table" {
		return nil
	}
	id, _ := st["call"].(string)
	vb, _ := cat.Verb(id)
	in := "$" + name + "." + cmpOr(vb.Items, "items")
	taken := map[string]bool{}
	for _, n := range d.names() {
		taken[n] = true
	}
	fresh := func(base string) string {
		if !taken[base] {
			return base
		}
		for i := 2; ; i++ {
			if n := base + strconv.Itoa(i); !taken[n] {
				return n
			}
		}
	}
	where := func(label, as, field, op string, v any) Offer {
		return Offer{label, "list.where", Step{"call": "list.where", "as": fresh(as), "with": map[string]any{"in": in, "field": field, "op": op, "value": v}}}
	}
	var out []Offer
	if picked >= 0 && picked < len(p.Marks) {
		m := p.Marks[picked]
		if f := labelField(m.Item, m.Label); f != "" {
			out = append(out, where("Only "+m.Label, "only", f, "=", m.Label))
		}
		out = append(out, Offer{"Each of them", "flow.each", Step{"each": in, "as": fresh(singular(name)), "do": []any{}}})
		return out
	}
	switch p.Kind {
	case "plot", "bars":
		t := cut(p.Marks, 10)
		out = append(out, where(fmt.Sprintf("Stronger than %g %s", t, p.Unit), "strong", p.Field, ">", t),
			Offer{"Strongest first", "list.sort", Step{"call": "list.sort", "as": fresh("strongest"), "with": map[string]any{"in": in, "field": p.Field, "desc": true}}})
	case "meters":
		t := 80.0
		for _, m := range p.Marks {
			if m.Value >= 90 {
				t = 90
			}
		}
		out = append(out, where(fmt.Sprintf("Over %g%s", t, p.Unit), "over", p.Field, ">", t),
			Offer{"Highest first", "list.sort", Step{"call": "list.sort", "as": fresh("highest"), "with": map[string]any{"in": in, "field": p.Field, "desc": true}}})
	case "board":
		out = append(out, where("Not "+cmpOr(p.Good, "ok"), "trouble", p.Field, "!=", cmpOr(p.Good, "ok")))
	}
	out = append(out,
		Offer{"How many", "list.count", Step{"call": "list.count", "as": fresh("count"), "with": map[string]any{"in": in}}},
		Offer{"When one appears", "flow.if", Step{"if": map[string]any{"value": in, "op": "notEmpty"}, "once": in, "then": []any{}}},
		Offer{"When one stays 2 checks", "flow.if", Step{"if": map[string]any{"value": in, "op": "notEmpty"}, "for": 2, "once": in, "then": []any{}}})
	if _, ok := cat.Verb("rand.pick"); ok {
		out = append(out, Offer{"One at random", "rand.pick", Step{"call": "rand.pick", "as": fresh("one"), "with": map[string]any{"in": in}}})
	}
	return out
}

// cut is a round threshold among the marks' values: the middle one, down to a step.
func cut(marks []Mark, step float64) float64 {
	vs := make([]float64, len(marks))
	for i, m := range marks {
		vs[i] = m.Value
	}
	if len(vs) == 0 {
		return 0
	}
	slices.Sort(vs)
	return math.Floor(vs[len(vs)/2]/step) * step
}

// labelField is the field of item whose value is its label.
func labelField(item map[string]any, label string) string {
	for _, f := range []string{"name", "title", "label", "ssid", "address", "id"} {
		if s, ok := item[f].(string); ok && s == label {
			return f
		}
	}
	for f, v := range item {
		if s, ok := v.(string); ok && s == label {
			return f
		}
	}
	return ""
}

func singular(s string) string {
	if strings.HasSuffix(s, "s") && len(s) > 1 {
		return strings.TrimSuffix(s, "s")
	}
	return s + "1"
}
