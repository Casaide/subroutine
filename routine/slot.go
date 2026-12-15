package routine

import (
	"fmt"
	"slices"

	"cuelang.org/go/cue"
)

// Slot is what the phone needs to offer a picker for one param instead of a keyboard:
// a list of choices, a range, a default. It is read straight from the CUE constraint.
type Slot struct {
	Kind     string   // "string", "int", "number", "bool", "list" or "struct"
	Choices  []any    // the allowed values, when the constraint lists them
	Min, Max *float64 // inclusive bounds, when the constraint has them
	Default  any      // the default, if any
	Optional bool     // whether the param may be left out
	// From is set for a picked param: the verb its choices come from, and every entry
	// Helm last read from it, live or not, so the phone can show offline ones dimmed.
	From    string
	Options []Choice
}

// Slot describes a verb's param.
func (c *Catalog) Slot(verb, param string) (Slot, error) {
	v, ok := c.verbs[verb]
	if !ok {
		return Slot{}, fmt.Errorf("no adapter offers %s", verb)
	}
	p := v.LookupPath(cue.MakePath(cue.Str("params"), cue.Str(param)))
	optional := false
	if !p.Exists() {
		p = v.LookupPath(cue.MakePath(cue.Str("params"), cue.Str(param).Optional()))
		optional = true
	}
	if !p.Exists() {
		return Slot{}, fmt.Errorf("%s has no param %s", verb, param)
	}
	s := slot(p)
	s.Optional = optional
	if pk, ok := picks(v)[param]; ok {
		s.From, s.Options, s.Choices = pk.From, c.facts.Lists[pk.From], nil
		for _, o := range s.Options {
			if o.Live {
				s.Choices = append(s.Choices, normalize(o.Value))
			}
		}
	}
	return s, nil
}

// Slot describes one of the routine's params.
func (r *Routine) Slot(param string) (Slot, error) {
	p := r.params.LookupPath(cue.MakePath(cue.Str(param)))
	if !p.Exists() {
		return Slot{}, fmt.Errorf("routine %s has no param %s", r.Name, param)
	}
	return slot(p), nil
}

func slot(v cue.Value) Slot {
	var s Slot
	switch k := v.IncompleteKind(); {
	case k == cue.IntKind:
		s.Kind = "int"
	case k&cue.NumberKind != 0 && k&^cue.NumberKind == 0:
		s.Kind = "number"
	case k == cue.StringKind:
		s.Kind = "string"
	case k == cue.BoolKind:
		s.Kind = "bool"
	case k == cue.ListKind:
		s.Kind = "list"
	case k == cue.StructKind:
		s.Kind = "struct"
	}
	if d, ok := v.Default(); ok && d.IsConcrete() {
		var x any
		if d.Decode(&x) == nil {
			s.Default = normalize(x)
		}
	}
	bounds(v, &s)
	return s
}

// bounds walks the constraint's expression for choices and bounds.
func bounds(v cue.Value, s *Slot) {
	op, args := v.Expr()
	switch op {
	case cue.SelectorOp:
		// A reference such as #Device: read what it stands for now.
		e := v.Eval()
		if o, _ := e.Expr(); o != cue.SelectorOp {
			bounds(e, s)
		}
	case cue.AndOp:
		for _, a := range args {
			bounds(a, s)
		}
	case cue.OrOp:
		concrete := true
		for _, a := range args {
			concrete = concrete && a.IsConcrete()
		}
		if concrete {
			for _, a := range args {
				var x any
				if a.Decode(&x) == nil {
					s.Choices = append(s.Choices, normalize(x))
				}
			}
			return
		}
		for _, a := range args {
			if !a.IsConcrete() {
				bounds(a, s)
			}
		}
	case cue.GreaterThanEqualOp, cue.GreaterThanOp, cue.LessThanEqualOp, cue.LessThanOp:
		n, err := args[0].Float64()
		if err != nil {
			return
		}
		step := 0.0
		if s.Kind == "int" {
			step = 1 // >0 on an int is >=1
		}
		switch op {
		case cue.GreaterThanEqualOp:
			s.Min = &n
		case cue.GreaterThanOp:
			n += step
			s.Min = &n
		case cue.LessThanEqualOp:
			s.Max = &n
		case cue.LessThanOp:
			n -= step
			s.Max = &n
		}
	}
}

// Fits reports whether v suits a verb's param on its own, whatever the other params hold.
func (c *Catalog) Fits(verb, param string, v any) bool {
	vb, ok := c.verbs[verb]
	if !ok || !slices.ContainsFunc(c.Params(verb), func(p Param) bool { return p.Name == param }) {
		return false
	}
	p := vb.LookupPath(cue.MakePath(cue.Str("params"), cue.Str(param)))
	if !p.Exists() {
		p = vb.LookupPath(cue.MakePath(cue.Str("params"), cue.Str(param).Optional()))
	}
	return p.Exists() && p.Unify(c.ctx.Encode(normalize(v))).Validate(cue.Concrete(true)) == nil
}
