package routine

import (
	"fmt"
)

// Warning is something that loads and runs but is likely a mistake, said on its step.
type Warning struct {
	Path string // the step, e.g. "steps.1.then.0"
	Say  string
}

func (w Warning) String() string { return w.Path + ": " + w.Say }

// Lint looks for what Load lets through but a person likely didn't mean: steps that can
// never run, results never read, repeats that only the budget ends, self-starting
// routines that act again on every start, and routines that always run themselves.
func (r *Routine) Lint() []Warning {
	l := &linter{r: r, reads: map[string]bool{}}
	l.collect(r.steps)
	l.walk(r.steps, true, false)
	return l.out
}

type linter struct {
	r     *Routine
	reads map[string]bool // every name read anywhere
	out   []Warning
}

func (l *linter) say(path, f string, a ...any) {
	l.out = append(l.out, Warning{path, fmt.Sprintf(f, a...)})
}

// collect notes every name read, so an unread result can be told apart.
func (l *linter) collect(steps []step) {
	for _, s := range steps {
		vals := []any{s.with, s.to, s.each, s.once, s.give}
		if s.cond != nil {
			vals = append(vals, s.cond.value, s.cond.than)
		}
		if s.until != nil {
			vals = append(vals, s.until.value, s.until.than)
		}
		for _, v := range vals {
			for _, n := range refs(v) {
				l.reads[n] = true
			}
		}
		for _, inner := range [][]step{s.then, s.els, s.do, s.repeat, s.try, s.catch} {
			l.collect(inner)
		}
	}
}

// walk lints a list of steps. top is the routine's own list (its last result is its
// answer); guarded is whether an if, each or try stands around these steps.
func (l *linter) walk(steps []step, top, guarded bool) {
	for i, s := range steps {
		if i > 0 && ends(steps[i-1]) {
			l.say(s.path, "never runs: the step before it ends the routine")
			break
		}
		last := top && i == len(steps)-1
		if s.as != "" && s.each == "" && !last && s.title == "" && !l.reads[s.as] {
			l.say(s.path, "$%s is never read", s.as)
		}
		if s.set != "" && !l.reads[s.set] {
			l.say(s.path, "$%s is never read", s.set)
		}
		if s.run != "" && s.run == l.r.Name && !guarded && !endsBefore(steps[:i]) {
			l.say(s.path, "runs itself every time, so it never ends: put it under an if")
		}
		if s.isRep && !l.world(s.repeat) {
			l.say(s.path, "the repeat reads nothing from the world, so its until never changes: only the step budget ends it")
		}
		if s.cond != nil && s.once == "" && l.r.When != "" && (l.acts(s.then) || l.acts(s.els)) {
			l.say(s.path, "acts on every %s while this holds: add once to act when it turns true", l.r.When)
		}
		if s.cond != nil && s.once == "" && l.r.Every > 0 && (l.acts(s.then) || l.acts(s.els)) {
			l.say(s.path, "acts every %s while this holds: add once to act when it turns true", l.r.every)
		}
		l.walk(s.then, false, true)
		l.walk(s.els, false, true)
		l.walk(s.do, false, true)
		l.walk(s.repeat, false, guarded)
		l.walk(s.try, false, true)
		l.walk(s.catch, false, true)
	}
}

func ends(s step) bool { return s.stop || s.isGive }

// endsBefore reports whether any of steps, or a step inside them, can end the routine.
func endsBefore(steps []step) bool {
	for _, s := range steps {
		if ends(s) || endsBefore(s.then) || endsBefore(s.els) || endsBefore(s.do) || endsBefore(s.try) || endsBefore(s.catch) {
			return true
		}
	}
	return false
}

// world reports whether steps call out to an adapter or another routine, the only ways a
// value can change between rounds of a repeat.
func (l *linter) world(steps []step) bool {
	for _, s := range steps {
		if s.call != "" || s.run != "" {
			return true
		}
		for _, inner := range [][]step{s.then, s.els, s.do, s.repeat, s.try, s.catch} {
			if l.world(inner) {
				return true
			}
		}
	}
	return false
}

// acts reports whether steps call an act-tier verb or run another routine directly.
func (l *linter) acts(steps []step) bool {
	for _, s := range steps {
		if s.call != "" {
			if v, ok := l.r.cat.Verb(s.call); ok && v.Tier == "act" {
				return true
			}
		}
		for _, inner := range [][]step{s.do, s.try, s.catch} {
			if l.acts(inner) {
				return true
			}
		}
	}
	return false
}
