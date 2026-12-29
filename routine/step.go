package routine

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"cuelang.org/go/cue"
)

// step is one node of a routine, decoded after the schema has accepted it.
type step struct {
	path string // where it is, e.g. "steps.1.do.0", for errors

	call, run string         // a #Call or a #Run
	with      map[string]any // their params
	as        string         // name for the result, or the each item
	title     string         // the button, for a top-level step
	empty     string         // what an empty result says
	emptyGo   string         // the button offered next when it is empty
	ask       []string       // params a person fills in

	set string // a #Set
	to  any

	cond      *cond         // an #If
	once      string        // its key: then only when it turns true for this key
	onceIf    bool          // once: true, once for this if whatever it tests
	runs      int           // for: then only once it has held this many runs in a row; 0 for any
	held      time.Duration // for: then only once it has held this long, on every run since; 0 for any
	hasFor    bool
	then, els []step

	each string // an #Each: the list ref
	max  int
	do   []step

	repeat []step // a #Repeat, until its condition holds
	until  *cond
	stop   bool
	give   any // a #Give: the routine's result
	isGive bool
	try    []step // a #Try; catch runs with $error when it fails
	catch  []step
	isRep  bool
	isTry  bool
	hasCat bool
}

type cond struct {
	value, than any
	op          string
}

func parseSteps(raw []map[string]any, path string) ([]step, error) {
	for i, m := range raw {
		raw[i], _ = normalize(m).(map[string]any)
	}
	out := make([]step, len(raw))
	for i, m := range raw {
		s := step{path: fmt.Sprintf("%s.%d", path, i)}
		s.call, _ = m["call"].(string)
		s.run, _ = m["run"].(string)
		s.with, _ = m["with"].(map[string]any)
		s.as, _ = m["as"].(string)
		s.title, _ = m["title"].(string)
		if e, ok := m["empty"].(map[string]any); ok {
			s.empty, _ = e["say"].(string)
			s.emptyGo, _ = e["go"].(string)
		}
		for _, a := range list2(m["ask"]) {
			if n, ok := a.(string); ok {
				s.ask = append(s.ask, n)
			}
		}
		s.set, _ = m["set"].(string)
		s.to = m["to"]
		s.each, _ = m["each"].(string)
		s.once, _ = m["once"].(string)
		s.onceIf = m["once"] == true
		if n, ok := number(m["for"]); ok {
			s.runs = int(n)
		} else if t, ok := m["for"].(string); ok {
			s.held = forTime(t)
		}
		_, s.hasFor = m["for"]
		s.max = 100
		if n, ok := number(m["max"]); ok {
			s.max = int(n)
		}
		if c, ok := m["if"].(map[string]any); ok {
			s.cond = &cond{value: c["value"], than: c["than"]}
			s.cond.op, _ = c["op"].(string)
			var err error
			if s.then, err = parseSteps(list(m["then"]), s.path+".then"); err != nil {
				return nil, err
			}
			if s.els, err = parseSteps(list(m["else"]), s.path+".else"); err != nil {
				return nil, err
			}
		}
		parseCond := func(v any) *cond {
			c, ok := v.(map[string]any)
			if !ok {
				return nil
			}
			out := &cond{value: c["value"], than: c["than"]}
			out.op, _ = c["op"].(string)
			return out
		}
		s.until = parseCond(m["until"])
		s.stop, _ = m["stop"].(bool)
		s.give, s.isGive = m["give"]
		_, s.isRep = m["repeat"]
		_, s.isTry = m["try"]
		_, s.hasCat = m["catch"]
		for _, part := range []struct {
			key string
			to  *[]step
		}{{"repeat", &s.repeat}, {"try", &s.try}, {"catch", &s.catch}} {
			var err error
			if *part.to, err = parseSteps(list(m[part.key]), s.path+"."+part.key); err != nil {
				return nil, err
			}
		}
		if s.each != "" {
			var err error
			if s.do, err = parseSteps(list(m["do"]), s.path+".do"); err != nil {
				return nil, err
			}
		}
		out[i] = s
	}
	return out, nil
}

func list2(v any) []any { xs, _ := v.([]any); return xs }

func list(v any) []map[string]any {
	xs, _ := v.([]any)
	out := make([]map[string]any, 0, len(xs))
	for _, x := range xs {
		m, _ := x.(map[string]any)
		out = append(out, m)
	}
	return out
}

// check walks the steps with the names in scope, refusing unknown verbs, unknown or
// missing params, literals a verb refuses and reads of names not in scope.
func (r *Routine) check(steps []step, scope map[string]bool) error {
	for _, s := range steps {
		inScope := func(v any) error {
			for _, n := range refs(v) {
				if !scope[n] {
					return fmt.Errorf("%s: $%s is not a param or an earlier result here", s.path, n)
				}
			}
			return nil
		}
		switch {
		case s.onced() && s.cond == nil:
			return fmt.Errorf("%s: once is only for an if", s.path)
		case s.hasFor && s.cond == nil:
			return fmt.Errorf("%s: for is only for an if", s.path)
		case s.hasFor && s.held == 0 && (s.runs < 2 || s.runs > 100):
			return fmt.Errorf("%s: for takes runs or a time: for 3, for 2s", s.path)
		case s.until != nil && !s.isRep:
			return fmt.Errorf("%s: until is only for a repeat", s.path)
		case s.isRep && s.until == nil:
			return fmt.Errorf("%s: a repeat needs until: when to stop", s.path)
		case s.hasCat && !s.isTry:
			return fmt.Errorf("%s: catch is only for a try", s.path)
		}
		switch {
		case s.call != "":
			verb, ok := r.cat.verbs[s.call]
			if !ok {
				return fmt.Errorf("%s: %w %s", s.path, ErrNoAdapter, s.call)
			}
			if err := r.checkArgs(s.path, s.call, verb.LookupPath(cue.ParsePath("params")), s.with, s.ask, scope); err != nil {
				return err
			}
			if s.as != "" {
				scope[s.as] = true
			}
		case s.run != "":
			if err := r.lib.leftOut(s.run); err != nil {
				return fmt.Errorf("%s: run %s, which is left out: %w", s.path, s.run, err)
			}
			if r.lib == nil || !r.lib.names[s.run] {
				return fmt.Errorf("%s: run %s: no routine of that name is loaded with this one", s.path, s.run)
			}
			if s.as != "" {
				scope[s.as] = true
			}
		case s.set != "":
			if err := inScope(s.to); err != nil {
				return err
			}
			scope[s.set] = true
		case s.cond != nil:
			if err := inScope(s.once); err != nil {
				return err
			}
			if err := inScope(s.cond.value); err != nil {
				return err
			}
			if err := inScope(s.cond.than); err != nil {
				return err
			}
			if err := r.check(s.then, clone(scope)); err != nil {
				return err
			}
			if err := r.check(s.els, clone(scope)); err != nil {
				return err
			}
		case s.isGive:
			if err := inScope(s.give); err != nil {
				return err
			}
		case s.isRep:
			inner := clone(scope)
			if err := r.check(s.repeat, inner); err != nil {
				return err
			}
			for _, v := range []any{s.until.value, s.until.than} {
				for _, n := range refs(v) {
					if !inner[n] {
						return fmt.Errorf("%s: $%s is not a param or an earlier result here", s.path, n)
					}
				}
			}
			// the steps run at least once, so what they name is there after the repeat too
			for n := range inner {
				scope[n] = true
			}
		case s.isTry:
			if err := r.check(s.try, clone(scope)); err != nil {
				return err
			}
			inner := clone(scope)
			inner["error"] = true
			if err := r.check(s.catch, inner); err != nil {
				return err
			}
		case s.each != "":
			if err := inScope(s.each); err != nil {
				return err
			}
			inner := clone(scope)
			inner[s.as] = true
			if err := r.check(s.do, inner); err != nil {
				return err
			}
		}
	}
	return nil
}

func clone(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// checkArgs checks a call's params against its verb: every given param must exist, every
// required one must be given, literals must satisfy their constraint and refs must be in
// scope. A ref to a whole routine param must not contradict the verb's constraint.
func (r *Routine) checkArgs(path, verb string, params cue.Value, with map[string]any, ask []string, scope map[string]bool) error {
	fields := map[string]cue.Value{}
	required := map[string]bool{}
	it, err := params.Fields(cue.Optional(true))
	if err != nil {
		return fmt.Errorf("%s: %s params: %w", path, verb, err)
	}
	for it.Next() {
		name := it.Selector().Unquoted()
		fields[name] = it.Value()
		if !it.IsOptional() {
			required[name] = true
		}
	}
	for name, arg := range with {
		want, ok := fields[name]
		if !ok {
			return fmt.Errorf("%s: %s has no param %s", path, verb, name)
		}
		for _, n := range refs(arg) {
			if !scope[n] {
				return fmt.Errorf("%s: %s param %s reads $%s, which is not a param or an earlier result here", path, verb, name, n)
			}
		}
		if literal(arg) {
			if err := want.Unify(r.cat.ctx.Encode(arg)).Validate(cue.Concrete(true)); err != nil {
				if pe := r.cat.ExplainParam(verb, name, arg); pe != nil {
					return fmt.Errorf("%s: %w", path, pe)
				}
				return fmt.Errorf("%s: %s param %s: %s", path, verb, name, plainCUE(details(err)))
			}
			continue
		}
		if s, ok := arg.(string); ok {
			if m := refRE.FindStringSubmatch(s); m != nil && m[2] == "" {
				p := r.params.LookupPath(cue.MakePath(cue.Str(m[1])))
				if p.Exists() {
					if err := want.Unify(p).Validate(cue.Concrete(false)); err != nil {
						return fmt.Errorf("%s: %s param %s cannot take $%s: %s", path, verb, name, m[1], details(err))
					}
				}
			}
		}
	}
	for _, name := range ask {
		if _, ok := fields[name]; !ok {
			return fmt.Errorf("%s: asks for %s, which %s has no param for", path, name, verb)
		}
		if _, given := with[name]; given {
			return fmt.Errorf("%s: asks for %s and gives it too", path, name)
		}
	}
	for name := range required {
		if _, ok := with[name]; !ok && !slices.Contains(ask, name) {
			return fmt.Errorf("%s: %s needs param %s", path, verb, name)
		}
	}
	return nil
}

// forTime is how long "2s", "5m" or "1h" is; 0 if it isn't one.
func forTime(t string) time.Duration {
	if len(t) < 2 {
		return 0
	}
	n, err := strconv.Atoi(t[:len(t)-1])
	if err != nil || n < 1 {
		return 0
	}
	unit := map[byte]time.Duration{'s': time.Second, 'm': time.Minute, 'h': time.Hour}[t[len(t)-1]]
	return time.Duration(n) * unit
}

// onced is whether an if takes then only when it turns true.
func (s step) onced() bool { return s.once != "" || s.onceIf }
