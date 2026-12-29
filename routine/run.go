package routine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"cuelang.org/go/cue"

	"github.com/casaide/subroutine/sim"
	"github.com/casaide/subroutine/sim/trace"
)

type depthKey struct{}

// maxDepth bounds routines running routines, so a loop of them stops.
const maxDepth = 64

// DefaultBudget is how many steps one run may take, subroutines and loops included.
const DefaultBudget = 10000

// ErrBudget is a run that used all its steps: most likely a repeat that never ends.
var ErrBudget = errors.New("used all its steps; a repeat may never end")

var errStop = errors.New("stopped")

type budgetKey struct{}

type budget struct{ left atomic.Int64 }

// WithBudget gives runs under ctx n steps between them.
func WithBudget(ctx context.Context, n int) context.Context {
	b := &budget{}
	b.left.Store(int64(n))
	return context.WithValue(ctx, budgetKey{}, b)
}

func spend(ctx context.Context) error {
	if b, ok := ctx.Value(budgetKey{}).(*budget); ok && b.left.Add(-1) < 0 {
		return ErrBudget
	}
	return nil
}

// Caller runs one verb. Helm's provider registry and plugin runner both fit behind it.
type Caller interface {
	Call(ctx context.Context, verb string, params map[string]any) (any, error)
}

// Actor is the actor a routine's events are recorded as.
const Actor = "routine"

// Run runs the routine with args for its params; a param left out takes its default.
// Args outside a param's constraint are refused before anything runs, and each call's
// params are checked against its verb again once refs are read, so a value that only
// turns up at run time (a device that went away) is refused before the call is made.
//
// When ctx carries a recorder (trace.WithRecorder), Run records what it does, so rules
// can judge it: routine.started, then per step step.called and step.returned or
// step.failed (step.refused when its params break the verb's constraints),
// branch.taken for an if, each.item per item, and routine.finished or
// routine.stopped with the reason. Every event names the routine and the step's
// path; step.called carries the params it was called with and the items of every
// each it is inside, and passes itself to the caller as the cause of the call.
func (r *Routine) Run(ctx context.Context, args map[string]any, caller Caller) error {
	_, err := r.run(ctx, args, caller)
	return err
}

// Give runs the routine and gives its result: what its give step gave, or nil.
func (r *Routine) Give(ctx context.Context, args map[string]any, caller Caller) (any, error) {
	env, err := r.run(ctx, args, caller)
	if err != nil {
		return nil, err
	}
	return env[gaveKey], nil
}

// gave ends a run with a result, through the steps above it.
type gave struct{ value any }

func (g *gave) Error() string { return "gave a result" }

// gaveKey keeps the result among the names a run leaves; no step can name it.
const gaveKey = "\x00gave"

// Ids runs a filter and gives the ids it keeps, as text.
func (r *Routine) Ids(ctx context.Context, args map[string]any, caller Caller) ([]string, error) {
	if r.Place != "filter" && r.Place != "collection" {
		return nil, fmt.Errorf("routine %s is not a filter", r.Name)
	}
	env, err := r.run(ctx, args, caller)
	if err != nil {
		return nil, err
	}
	v, err := resolve(r.ids, env)
	if err != nil {
		return nil, fmt.Errorf("routine %s ids: %w", r.Name, err)
	}
	xs, ok := v.([]any)
	if !ok {
		xs = []any{v}
	}
	ids := []string{}
	for _, x := range xs {
		if x != nil && x != "" {
			ids = append(ids, fmt.Sprint(x))
		}
	}
	return ids, nil
}

// run runs the steps and gives what they left named.
func (r *Routine) run(ctx context.Context, args map[string]any, caller Caller) (map[string]any, error) {
	rec := &recording{rec: trace.RecorderFrom(ctx), routine: r.Name, items: map[string]any{}, seen: map[string]bool{}, streaks: map[string]int{}, since: map[string]time.Time{}}
	rec.emit("routine.started", map[string]any{"args": args})
	if ctx.Value(budgetKey{}) == nil {
		ctx = WithBudget(ctx, DefaultBudget)
	}
	env, err := r.bind(args)
	if err == nil {
		err = r.exec(ctx, r.steps, env, caller, rec)
		var g *gave
		switch {
		case errors.Is(err, errStop):
			err = nil
		case errors.As(err, &g):
			env[gaveKey], err = g.value, nil
		}
	}
	if err != nil {
		rec.emit("routine.stopped", map[string]any{"reason": err.Error()})
		return nil, err
	}
	if mem := memoryOf(ctx); mem != nil {
		mem.settle(r.Name, rec.seen, rec.streaks, rec.since, rec.due)
	}
	rec.emit("routine.finished", nil)
	return env, nil
}

// Program is the routine with args, as something sim.Rehearse can run.
func (r *Routine) Program(args map[string]any) sim.Program {
	return sim.ProgramFunc(func(ctx context.Context, c sim.Caller) error {
		return r.Run(ctx, args, c)
	})
}

// recording records a run's events; with no recorder it records nothing.
type recording struct {
	rec     *trace.Recorder
	routine string
	items   map[string]any       // each item names in scope -> the current item
	seen    map[string]bool      // once keys found holding on this run
	streaks map[string]int       // for: how many runs in a row each if has held, this one included
	since   map[string]time.Time // for a time: when each if that holds began to
	due     time.Time            // the soonest a waiting for has held long enough, or zero
}

func (c *recording) emit(typ string, data map[string]any, cause ...trace.Ref) trace.Ref {
	if c.rec == nil {
		return trace.Ref{}
	}
	if data == nil {
		data = map[string]any{}
	}
	data["routine"] = c.routine
	return c.rec.Emit(Actor, typ, data, cause...)
}

func (c *recording) on() bool { return c.rec != nil }

// bind checks args against the params and fills in defaults.
func (r *Routine) bind(args map[string]any) (map[string]any, error) {
	names := r.ParamNames()
	for k := range args {
		if !slices.Contains(names, k) && k != r.Item && (r.When == "" || k != r.WhenAs) {
			return nil, fmt.Errorf("routine %s has no param %s", r.Name, k)
		}
	}
	env := map[string]any{}
	if r.When != "" {
		ev, ok := args[r.WhenAs]
		if !ok {
			return nil, fmt.Errorf("routine %s runs when %s: give it the %s, the event's reading", r.Name, r.When, r.WhenAs)
		}
		env[r.WhenAs] = normalize(ev)
	}
	if r.Item != "" && r.Place != "collection" {
		it, ok := args[r.Item].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("routine %s runs on an item: give it the %s it is pressed on", r.Name, r.Item)
		}
		env[r.Item] = normalize(it)
	}
	for _, name := range names {
		p := r.params.LookupPath(cue.MakePath(cue.Str(name)))
		if a, ok := args[name]; ok {
			p = p.Unify(r.cat.ctx.Encode(normalize(a)))
		} else if d, ok := p.Default(); ok {
			p = d
		}
		if err := p.Validate(cue.Concrete(true)); err != nil {
			return nil, fmt.Errorf("routine %s param %s: %s", r.Name, name, details(err))
		}
		var v any
		if err := p.Decode(&v); err != nil {
			return nil, fmt.Errorf("routine %s param %s: %w", r.Name, name, err)
		}
		env[name] = normalize(v)
	}
	return env, nil
}

func (r *Routine) exec(ctx context.Context, steps []step, env map[string]any, caller Caller, rec *recording) error {
	for _, s := range steps {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := spend(ctx); err != nil {
			return fmt.Errorf("%s: %w", s.path, err)
		}
		switch {
		case s.stop:
			rec.emit("routine.stop", map[string]any{"path": s.path})
			return errStop
		case s.isGive:
			v, err := resolve(s.give, env)
			if err != nil {
				return fmt.Errorf("%s: %w", s.path, err)
			}
			return &gave{v}
		case s.isRep:
			for {
				if err := r.exec(ctx, s.repeat, env, caller, rec); err != nil {
					return err
				}
				ok, err := s.until.holds(env)
				if err != nil {
					return fmt.Errorf("%s: until: %w", s.path, err)
				}
				if ok {
					break
				}
				if err := spend(ctx); err != nil {
					return fmt.Errorf("%s: %w", s.path, err)
				}
			}
		case s.isTry:
			err := r.exec(ctx, s.try, env, caller, rec)
			if err == nil || errors.Is(err, errStop) || errors.Is(err, ErrBudget) || ctx.Err() != nil {
				if err != nil {
					return err
				}
				continue
			}
			rec.emit("try.caught", map[string]any{"path": s.path, "error": err.Error()})
			env["error"] = err.Error()
			err = r.exec(ctx, s.catch, env, caller, rec)
			delete(env, "error")
			if err != nil {
				return err
			}
		case s.call != "":
			params, err := resolve(s.with, env)
			if err != nil {
				return fmt.Errorf("%s: %w", s.path, err)
			}
			p, _ := params.(map[string]any)
			if p == nil {
				p = map[string]any{}
			}
			for _, a := range s.ask {
				if _, ok := p[a]; !ok {
					return fmt.Errorf("%s: %s needs %s from a person; run it from its button", s.path, s.call, a)
				}
			}
			if err := r.checkCall(s.call, p); err != nil {
				rec.emit("step.refused", map[string]any{"path": s.path, "verb": s.call, "with": p, "error": err.Error()})
				return fmt.Errorf("%s: %w", s.path, err)
			}
			callCtx := ctx
			var called trace.Ref
			if rec.on() {
				data := map[string]any{"path": s.path, "verb": s.call, "with": p}
				if len(rec.items) > 0 {
					data["items"] = maps.Clone(rec.items)
				}
				called = rec.emit("step.called", data)
				callCtx = trace.WithCause(ctx, called)
			}
			out, err := caller.Call(callCtx, s.call, p)
			watch(ctx, Seen{Path: s.path, Verb: s.call, With: p, Value: out, Err: err})
			if err != nil {
				rec.emit("step.failed", map[string]any{"path": s.path, "verb": s.call, "error": err.Error()}, called)
				return fmt.Errorf("%s: %s: %w", s.path, s.call, err)
			}
			rec.emit("step.returned", map[string]any{"path": s.path, "verb": s.call}, called)
			if s.as != "" {
				env[s.as] = normalize(out)
			}
		case s.run != "":
			args, err := resolve(s.with, env)
			if err != nil {
				return fmt.Errorf("%s: %w", s.path, err)
			}
			a, _ := args.(map[string]any)
			depth, _ := ctx.Value(depthKey{}).(int)
			if depth >= maxDepth {
				return fmt.Errorf("%s: run %s: routines call each other more than %d deep", s.path, s.run, maxDepth)
			}
			v, err := r.lib.Get(s.run).Give(context.WithValue(withoutWatch(ctx), depthKey{}, depth+1), a, caller)
			watch(ctx, Seen{Path: s.path, Verb: s.run, With: a, Value: v, Err: err})
			if err != nil {
				return fmt.Errorf("%s: run %s: %w", s.path, s.run, err)
			}
			if s.as != "" {
				env[s.as] = v
			}
		case s.set != "":
			v, err := resolve(s.to, env)
			if err != nil {
				return fmt.Errorf("%s: %w", s.path, err)
			}
			env[s.set] = v
			watch(ctx, Seen{Path: s.path, Value: v})
		case s.cond != nil:
			ok, err := s.cond.holds(env)
			if err != nil {
				return fmt.Errorf("%s: %w", s.path, err)
			}
			if mem := memoryOf(ctx); ok && s.runs > 0 && mem != nil {
				key := fmt.Sprintf("%s/%s", r.Name, s.path)
				if s.once != "" {
					if key, err = r.onceKey(s, env); err != nil {
						return fmt.Errorf("%s: for: %w", s.path, err)
					}
				}
				n := mem.streak(key) + 1
				rec.streaks[key] = n
				if n < s.runs {
					ok = false // not yet held long enough
				}
			}
			if mem := memoryOf(ctx); ok && s.held > 0 && mem != nil {
				key := fmt.Sprintf("%s/%s", r.Name, s.path)
				if s.once != "" {
					if key, err = r.onceKey(s, env); err != nil {
						return fmt.Errorf("%s: for: %w", s.path, err)
					}
				}
				now := clockOf(ctx)
				began, was := mem.began(key)
				if !was {
					began = now
				}
				rec.since[key] = began
				if ready := began.Add(s.held); now.Before(ready) {
					ok = false // holding, not yet for long enough: run again by then
					if rec.due.IsZero() || ready.Before(rec.due) {
						rec.due = ready
					}
					rec.emit("branch.waiting", map[string]any{"path": s.path, "until": ready.Format(time.RFC3339Nano)})
				}
			}
			if mem := memoryOf(ctx); s.once != "" && mem != nil {
				key, err := r.onceKey(s, env)
				if err != nil {
					return fmt.Errorf("%s: once: %w", s.path, err)
				}
				if ok && !mem.turned(key, rec.seen) {
					rec.emit("branch.taken", map[string]any{"path": s.path, "branch": "none", "once": key})
					continue // still true since it was told: neither branch
				}
			}
			branch, taken := s.els, "else"
			if ok {
				branch, taken = s.then, "then"
			}
			rec.emit("branch.taken", map[string]any{"path": s.path, "branch": taken})
			watch(ctx, Seen{Path: s.path, Branch: taken})
			if err := r.exec(ctx, branch, env, caller, rec); err != nil {
				return err
			}
		case s.each != "":
			v, err := resolve(s.each, env)
			if err != nil {
				return fmt.Errorf("%s: %w", s.path, err)
			}
			items, ok := v.([]any)
			if !ok {
				return fmt.Errorf("%s: %s is not a list", s.path, s.each)
			}
			first := map[string]any{}
			if len(items) > 0 {
				first["item"] = items[0]
			}
			watch(ctx, Seen{Path: s.path, Value: len(items), With: first})
			if len(items) > s.max {
				return fmt.Errorf("%s: %s has %d items, more than max %d", s.path, s.each, len(items), s.max)
			}
			for i, item := range items {
				env[s.as] = item
				rec.items[s.as] = item
				rec.emit("each.item", map[string]any{"path": s.path, "as": s.as, "index": i})
				if err := r.exec(ctx, s.do, env, caller, rec); err != nil {
					return err
				}
			}
			delete(env, s.as)
			delete(rec.items, s.as)
		}
	}
	return nil
}

// checkCall checks concrete params against the verb's constraints.
func (r *Routine) checkCall(verb string, params map[string]any) error {
	return r.cat.Check(verb, params)
}

func (c *cond) holds(env map[string]any) (bool, error) {
	v, err := resolve(c.value, env)
	if err != nil {
		return false, err
	}
	switch c.op {
	case "empty", "notEmpty":
		empty := v == nil || v == "" || reflect.ValueOf(v).Kind() == reflect.Slice && reflect.ValueOf(v).Len() == 0 ||
			reflect.ValueOf(v).Kind() == reflect.Map && reflect.ValueOf(v).Len() == 0
		return empty == (c.op == "empty"), nil
	}
	than, err := resolve(c.than, env)
	if err != nil {
		return false, err
	}
	switch c.op {
	case "==":
		return reflect.DeepEqual(v, than), nil
	case "!=":
		return !reflect.DeepEqual(v, than), nil
	}
	a, aok := number(v)
	b, bok := number(than)
	if !aok || !bok {
		return false, fmt.Errorf("%v %s %v: both sides must be numbers", v, c.op, than)
	}
	switch c.op {
	case ">":
		return a > b, nil
	case ">=":
		return a >= b, nil
	case "<":
		return a < b, nil
	default:
		return a <= b, nil
	}
}

func number(v any) (float64, bool) {
	switch v := v.(type) {
	case int64:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}

// resolve reads refs in v: "$a.b" becomes the value, "x ${a.b}" becomes text.
func resolve(v any, env map[string]any) (any, error) {
	switch v := v.(type) {
	case string:
		if m := refRE.FindStringSubmatch(v); m != nil {
			return lookup(env, m[1], m[2])
		}
		var err error
		out := interpRE.ReplaceAllStringFunc(v, func(s string) string {
			m := interpRE.FindStringSubmatch(s)
			x, e := lookup(env, m[1], m[2])
			if e != nil {
				err = e
			}
			return fmt.Sprint(x)
		})
		return out, err
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			var err error
			if out[i], err = resolve(x, env); err != nil {
				return nil, err
			}
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			var err error
			if out[k], err = resolve(x, env); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return normalize(v), nil
}

// lookup reads name then each ".part" of path: a field of a struct or an index of a list.
func lookup(env map[string]any, name, path string) (any, error) {
	v, ok := env[name]
	if !ok {
		return nil, fmt.Errorf("$%s is not set", name)
	}
	parts := strings.Split(strings.TrimPrefix(path, "."), ".")
	for i, part := range parts {
		if part == "" {
			continue
		}
		if part == "*" {
			xs, ok := v.([]any)
			if !ok {
				return nil, fmt.Errorf("$%s%s: * reads a list, not %v", name, path, v)
			}
			rest := "." + strings.Join(parts[i+1:], ".")
			out := []any{}
			for _, x := range xs {
				if y, err := lookup(map[string]any{"_": x}, "_", rest); err == nil {
					out = append(out, y) // an item without the field is left out
				}
			}
			return out, nil
		}
		switch x := v.(type) {
		case map[string]any:
			if v, ok = x[part]; !ok {
				return nil, fmt.Errorf("$%s%s: no %s", name, path, part)
			}
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(x) {
				return nil, fmt.Errorf("$%s%s: no item %s", name, path, part)
			}
			v = x[i]
		default:
			return nil, fmt.Errorf("$%s%s: cannot read %s of %v", name, path, part, v)
		}
	}
	return v, nil
}

// normalize turns any Go value into JSON's shapes, keeping whole numbers as int64 so an
// int constraint still accepts them.
func normalize(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return v
	}
	return numbers(out)
}

func numbers(v any) any {
	switch v := v.(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i
		}
		f, _ := v.Float64()
		return f
	case []any:
		for i, x := range v {
			v[i] = numbers(x)
		}
	case map[string]any:
		for k, x := range v {
			v[k] = numbers(x)
		}
	}
	return v
}

// Seen is one thing a run did, told to a watcher as it happens: a call's or a run's answer
// (or error), a value set, an if's branch, how many items an each has (With["item"] is
// its first). Path is the step's.
type Seen struct {
	Path   string
	Verb   string
	With   map[string]any
	Value  any
	Err    error
	Branch string // "then" or "else"
}

type watchKey struct{}

// WithWatch has runs under ctx tell f what each step did, so a composer can show the live
// value of every part. A routine it runs is not watched: its steps aren't this one's.
func WithWatch(ctx context.Context, f func(Seen)) context.Context {
	return context.WithValue(ctx, watchKey{}, f)
}

func watch(ctx context.Context, s Seen) {
	if f, ok := ctx.Value(watchKey{}).(func(Seen)); ok && f != nil {
		f(s)
	}
}

func withoutWatch(ctx context.Context) context.Context {
	if ctx.Value(watchKey{}) == nil {
		return ctx
	}
	return context.WithValue(ctx, watchKey{}, (func(Seen))(nil))
}
