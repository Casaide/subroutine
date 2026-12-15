package routine

import (
	"context"
	"fmt"

	"cuelang.org/go/cue"
)

// Outcome is what one top-level step of a routine did on the bench.
type Outcome struct {
	Verb   string
	With   map[string]any // its params once refs are read; nil when they couldn't be
	Result any
	Err    error
	Ran    bool // false: an act not asked for, or a step waiting on one
}

// Bench runs a routine's top-level calls the way a person tries one out: every read that
// can run does, so its values can be seen; an act runs only when it is step act (0-based),
// and a step that reads the result of one that didn't run says so and waits. Nothing is
// kept between calls.
func (r *Routine) Bench(ctx context.Context, args map[string]any, caller Caller, act int) []Outcome {
	out := make([]Outcome, len(r.steps))
	env, err := r.bind(args)
	if err != nil {
		for i, s := range r.steps {
			out[i] = Outcome{Verb: s.call, Err: err}
		}
		return out
	}
	waiting := map[string]int{} // a step's name -> its number, when it didn't run
	for i, s := range r.steps {
		o := Outcome{Verb: s.call}
		if s.call == "" {
			o.Err = fmt.Errorf("only calls can be tried on the bench")
			out[i] = o
			continue
		}
		for _, n := range refs(s.with) {
			if at, ok := waiting[n]; ok && o.Err == nil {
				o.Err = fmt.Errorf("it needs the result of step %d: run that first", at+1)
			}
		}
		if o.Err == nil {
			params, err := resolve(s.with, env)
			p, _ := params.(map[string]any)
			if p == nil {
				p = map[string]any{}
			}
			o.With, o.Err = p, err
			if err == nil {
				o.Err = r.checkCall(s.call, p)
			}
		}
		vb := r.cat.verbs[s.call]
		tier, _ := vb.LookupPath(pathOf("tier")).String()
		if o.Err == nil && (tier != "act" || i == act) {
			o.Result, o.Err = caller.Call(ctx, s.call, o.With)
			o.Ran = o.Err == nil
		}
		if o.Ran && s.as != "" {
			env[s.as] = normalize(o.Result)
		} else if s.as != "" {
			waiting[s.as] = i
		}
		out[i] = o
	}
	return out
}

func pathOf(p string) cue.Path { return cue.ParsePath(p) }
