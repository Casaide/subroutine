package compose

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/casaide/subroutine/routine"
)

// Picture is what a step gives, as the viewscreen draws it: picked from what it is, never
// written by the adapter. A list whose items have a signal is a plot, a percent meters, a
// state a board; a series is a trace, a number a readout, one thing its fields; anything else
// a tree (raw).
type Picture struct {
	Kind   string      `json:"kind,omitempty"`  // plot, bars, meters, board, table, trace, readout, fields, raw; "" for nothing
	Views  []string    `json:"views,omitempty"` // the kinds that fit it, the one picked first
	Field  string      `json:"field,omitempty"` // the field drawn: rssi, percent, status
	Unit   string      `json:"unit,omitempty"`  // its unit: dBm, %
	Good   string      `json:"good,omitempty"`  // a state's value that means all is well
	Marks  []Mark      `json:"marks,omitempty"` // a list's items
	Series []float64   `json:"series,omitempty"`
	Number *float64    `json:"number,omitempty"`
	Fields [][2]string `json:"fields,omitempty"` // one thing's fields, in order
	Raw    string      `json:"raw,omitempty"`    // it all, as indented JSON
	whole  any
}

// Mark is one item of a list as the picture draws it.
type Mark struct {
	Label string         `json:"label"`
	Value float64        `json:"value,omitempty"` // the drawn field, when it is a number
	State string         `json:"state,omitempty"` // the drawn field, when it is a state
	Item  map[string]any `json:"item,omitempty"`
}

// PictureOf draws v: items names the field holding a list (a call's result), ent what the
// items are.
func PictureOf(v any, items string, ent routine.Entity) Picture {
	p := Picture{whole: v}
	if v == nil {
		return p
	}
	if m, ok := v.(map[string]any); ok {
		if l, ok := m[cmpOr(items, "items")].([]any); ok {
			v = l
		} else if len(m) == 1 {
			for k, x := range m {
				if n, ok := x.(float64); ok {
					v = n
					if k != "value" {
						p.Field = k
					}
				}
			}
		}
	}
	switch x := v.(type) {
	case float64:
		p.Kind, p.Number = "readout", &x
	case []any:
		if nums, ok := numbers(x); ok {
			p.Kind, p.Series = "trace", nums
			break
		}
		p.list(x, ent)
	case map[string]any:
		p.Kind = "fields"
		keys := keysOf(x)
		for _, k := range keys {
			p.Fields = append(p.Fields, [2]string{k, Say(x[k])})
		}
	default:
		p.Kind = "raw"
	}
	if p.Kind != "" && !slices.Contains(p.Views, p.Kind) {
		p.Views = append([]string{p.Kind}, p.Views...)
	}
	if p.Kind != "raw" {
		p.Views = append(p.Views, "raw")
	}
	p.Raw = raw(p.whole)
	return p
}

// As is the picture drawn another way, one of its Views.
func (p Picture) As(kind string) Picture {
	if !slices.Contains(p.Views, kind) {
		return p
	}
	p.Kind = kind
	return p
}

// list picks a list's picture from its items' typed fields: signal, then percent, then state.
func (p *Picture) list(items []any, ent routine.Entity) {
	pick := func(kind string) (string, routine.Field) {
		names := mapKeys(ent.Fields)
		slices.Sort(names)
		for _, name := range names {
			if f := ent.Fields[name]; f.Kind == kind {
				return name, f
			}
		}
		return "", routine.Field{}
	}
	for _, m := range items {
		o, _ := m.(map[string]any)
		p.Marks = append(p.Marks, Mark{Label: labelOf(o, ent), Item: o})
	}
	for _, c := range []struct{ field, kind string }{{"signal", "plot"}, {"percent", "meters"}, {"state", "board"}} {
		name, f := pick(c.field)
		if name == "" {
			continue
		}
		p.Kind, p.Field, p.Unit, p.Good = c.kind, name, f.Unit, f.Good
		if c.field == "percent" && p.Unit == "" {
			p.Unit = "%"
		}
		for i := range p.Marks {
			switch x := p.Marks[i].Item[name].(type) {
			case float64:
				p.Marks[i].Value = x
			case string:
				p.Marks[i].State = x
			}
		}
		switch c.kind {
		case "plot":
			p.Views = []string{"plot", "bars", "table"}
		case "meters":
			p.Views = []string{"meters", "table"}
		case "board":
			p.Views = []string{"board", "table"}
		}
		return
	}
	p.Kind, p.Views = "table", []string{"table"}
}

var refRE = regexp.MustCompile(`\$\{([a-zA-Z0-9_]+)`)

// labelOf is an item's name: the entity's label field, or the first field its label
// template reads that the item has, or a name-like field.
func labelOf(o map[string]any, ent routine.Entity) string {
	var try []string
	if ent.Label != "" && !strings.Contains(ent.Label, "${") {
		try = append(try, ent.Label)
	}
	for _, m := range refRE.FindAllStringSubmatch(ent.Label, -1) {
		try = append(try, m[1])
	}
	if or := regexp.MustCompile(`\|or:([a-zA-Z0-9_]+)`).FindAllStringSubmatch(ent.Label, -1); or != nil {
		for _, m := range or {
			try = append(try, m[1])
		}
	}
	try = append(try, "name", "title", "label", "id")
	for _, f := range try {
		if s, ok := o[f].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func numbers(l []any) ([]float64, bool) {
	if len(l) == 0 {
		return nil, false
	}
	out := make([]float64, len(l))
	for i, x := range l {
		n, ok := x.(float64)
		if !ok {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}

func keysOf(m map[string]any) []string {
	keys := mapKeys(m)
	slices.SortFunc(keys, func(a, b string) int {
		// what names it first, then the rest by name
		ra, rb := rankKey(a), rankKey(b)
		if ra != rb {
			return ra - rb
		}
		return strings.Compare(a, b)
	})
	return keys
}

func rankKey(k string) int {
	switch k {
	case "name", "title", "label":
		return 0
	case "id":
		return 2
	}
	return 1
}

func mapKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func raw(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}
