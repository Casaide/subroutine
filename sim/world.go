// Package sim is a world to rehearse programs in: twins standing in for real
// systems, one seeded random source, a virtual clock, faults from one vocabulary
// that fits any domain, and a trace of everything that happened, in proof's trace
// v1 format. A program reaches the world only through Call, the same shape as the
// caller it uses in real life, so it can't tell a rehearsal from the real thing.
//
// The world records its own truth on the "sim" actor (faults starting and
// clearing, calls nobody answers) and each twin's on that twin's actor (every
// call it received, answered or refused), so rules can judge a program against
// what really happened rather than what it believed.
package sim

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/casaide/subroutine/sim/trace"
)

// Fault kinds: one vocabulary for every domain.
const (
	Offline   = "offline"   // unreachable until cleared
	Slow      = "slow"      // answers late: Data["ms"] per call
	Error     = "error"     // calls fail
	Restart   = "restart"   // a moment: loses what it didn't persist
	Drift     = "drift"     // a value moves over time (the twin decides which)
	Corrupt   = "corrupt"   // answers in the wrong shape
	Exhausted = "exhausted" // a limit is hit: disk full, rate limited, quota
	Clock     = "clock"     // time jumps by Data["ms"]
)

// Kinds lists every fault kind.
var Kinds = []string{Offline, Slow, Error, Restart, Drift, Corrupt, Exhausted, Clock}

// moments are faults that happen once rather than holding until cleared.
var moments = map[string]bool{Restart: true, Clock: true}

// SimActor is the actor the world records its own truth as.
const SimActor = "sim"

// Fault is one thing going wrong. Twin names the twin it happens to (none for
// Clock). Data narrows or sizes it: "verb" limits Slow, Error, Corrupt and
// Exhausted to one verb, "ms" sizes Slow and Clock, "message" words an Error.
type Fault struct {
	Kind string
	Twin string
	Data map[string]any
}

func (f Fault) verb() string {
	v, _ := f.Data["verb"].(string)
	return v
}

func (f Fault) ms() int64 {
	switch v := f.Data["ms"].(type) {
	case int:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	}
	return 0
}

// Errors a call can come back with.
var (
	ErrUnrouted = errors.New("no twin answers this verb")
	ErrOffline  = errors.New("offline")
)

// FaultError is a call refused because of a fault.
type FaultError struct {
	Twin, Verb, Kind, Message string
}

func (e *FaultError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("%s: %s: %s", e.Twin, e.Verb, e.Message)
	}
	return fmt.Sprintf("%s: %s: %s", e.Twin, e.Verb, e.Kind)
}

// Is makes errors.Is(err, ErrOffline) true for an offline refusal.
func (e *FaultError) Is(target error) bool {
	return target == ErrOffline && e.Kind == Offline
}

// Twin is a simulated system: it answers verbs as the real adapter would, keeps
// its own state, and records what it does through the world.
type Twin interface {
	// Name is the twin's actor name in traces: "tv", "phone", "notes-service".
	Name() string
	// Verbs lists the verbs it answers.
	Verbs() []string
	// Call answers one verb. The world has already applied any fault that
	// refuses or delays it.
	Call(w *World, verb string, params map[string]any) (any, error)
}

// Faulter is a twin that reacts to its faults: a restart that loses state, a
// drift that moves a value, a corrupt answer of its own design. on is false
// when a fault clears.
type Faulter interface {
	Fault(w *World, f Fault, on bool)
}

// World is one rehearsal: twins, a seeded source, a virtual clock and a trace.
// It is not safe for concurrent calls; a rehearsal is one ordered run.
type World struct {
	Seed int
	Rand *Rand

	now    int64
	rec    *trace.Recorder
	twins  map[string]Twin
	routes map[string]string // verb -> twin
	active map[string][]Fault
	calls  int
	queued []scheduled
}

type scheduled struct {
	afterCalls int
	fault      Fault
}

// NewWorld returns an empty world for seed, at virtual time 0.
func NewWorld(seed int) *World {
	w := &World{Seed: seed, Rand: NewRand(seed), twins: map[string]Twin{}, routes: map[string]string{}, active: map[string][]Fault{}}
	w.rec = trace.NewRecorder(func() int64 { return w.now })
	return w
}

// Recorder is the world's trace. Programs record their own events to it.
func (w *World) Recorder() *trace.Recorder { return w.rec }

// Now is the virtual time in milliseconds.
func (w *World) Now() int64 { return w.now }

// Advance moves the virtual clock on.
func (w *World) Advance(ms int64) {
	if ms > 0 {
		w.now += ms
	}
}

// Record records an event on actor: a twin's truth, or the world's.
func (w *World) Record(actor, typ string, data any, cause ...trace.Ref) trace.Ref {
	return w.rec.Emit(actor, typ, data, cause...)
}

// Add puts a twin in the world. A twin's name and each verb it answers must be
// new: one verb, one twin, so every call has exactly one answer.
func (w *World) Add(t Twin) error {
	name := t.Name()
	if name == "" || name == SimActor {
		return fmt.Errorf("a twin needs a name other than %q", SimActor)
	}
	if _, ok := w.twins[name]; ok {
		return fmt.Errorf("there is already a twin named %s", name)
	}
	for _, v := range t.Verbs() {
		if other, ok := w.routes[v]; ok {
			return fmt.Errorf("%s and %s both answer %s", other, name, v)
		}
	}
	w.twins[name] = t
	for _, v := range t.Verbs() {
		w.routes[v] = name
	}
	return nil
}

// Twins lists the twins' names, sorted.
func (w *World) Twins() []string {
	out := make([]string, 0, len(w.twins))
	for n := range w.twins {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Start starts a fault now, recording fault.<kind> on the sim actor. A Restart
// or Clock fault happens once; any other holds until Clear.
func (w *World) Start(f Fault) error {
	if !slices.Contains(Kinds, f.Kind) {
		return fmt.Errorf("unknown fault kind %q (one of %v)", f.Kind, Kinds)
	}
	var tw Twin
	if f.Kind != Clock {
		var ok bool
		if tw, ok = w.twins[f.Twin]; !ok {
			return fmt.Errorf("fault %s: no twin named %q", f.Kind, f.Twin)
		}
	}
	fl, reacts := tw.(Faulter)
	if f.Kind == Drift && !reacts {
		return fmt.Errorf("twin %s has nothing that drifts", f.Twin)
	}
	data := map[string]any{}
	for k, v := range f.Data {
		data[k] = v
	}
	if f.Twin != "" {
		data["twin"] = f.Twin
	}
	w.Record(SimActor, "fault."+f.Kind, data)
	if f.Kind == Clock {
		w.Advance(f.ms())
	}
	if reacts {
		fl.Fault(w, f, true)
	}
	if !moments[f.Kind] {
		w.active[f.Twin] = append(w.active[f.Twin], f)
	}
	return nil
}

// Clear ends every fault of kind on twin, recording fault.cleared.
func (w *World) Clear(twin, kind string) {
	list := w.active[twin]
	keep := list[:0]
	var cleared []Fault
	for _, f := range list {
		if f.Kind == kind {
			cleared = append(cleared, f)
		} else {
			keep = append(keep, f)
		}
	}
	w.active[twin] = keep
	if len(cleared) == 0 {
		return
	}
	w.Record(SimActor, "fault.cleared", map[string]any{"twin": twin, "kind": kind})
	if fl, ok := w.twins[twin].(Faulter); ok {
		for _, f := range cleared {
			fl.Fault(w, f, false)
		}
	}
}

// After starts a fault once n calls have been answered or refused: "mid-way"
// in terms any program has.
func (w *World) After(n int, f Fault) {
	w.queued = append(w.queued, scheduled{afterCalls: n, fault: f})
}

// Calls is how many calls the world has taken.
func (w *World) Calls() int { return w.calls }

func (w *World) startDue() error {
	var later []scheduled
	for _, s := range w.queued {
		if w.calls >= s.afterCalls {
			if err := w.Start(s.fault); err != nil {
				return err
			}
		} else {
			later = append(later, s)
		}
	}
	w.queued = later
	return nil
}

func (w *World) faulted(twin, verb string, kinds ...string) *Fault {
	for i := range w.active[twin] {
		f := &w.active[twin][i]
		if slices.Contains(kinds, f.Kind) && (f.verb() == "" || f.verb() == verb) {
			return f
		}
	}
	return nil
}

// Call answers one verb with the twin that offers it, applying its faults. The
// call is recorded on the twin as twin.called, caused by the context's cause,
// then twin.answered or twin.refused. A world is a routine's Caller.
func (w *World) Call(ctx context.Context, verb string, params map[string]any) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := w.startDue(); err != nil {
		return nil, err
	}
	w.calls++
	var cause []trace.Ref
	if c, ok := trace.CauseFrom(ctx); ok {
		cause = []trace.Ref{c}
	}
	name, ok := w.routes[verb]
	if !ok {
		w.Record(SimActor, "call.unrouted", map[string]any{"verb": verb}, cause...)
		return nil, fmt.Errorf("%s: %w", verb, ErrUnrouted)
	}
	if params == nil {
		params = map[string]any{}
	}
	called := w.Record(name, "twin.called", map[string]any{"twin": name, "verb": verb, "params": params}, cause...)

	refuse := func(f *Fault) (any, error) {
		msg, _ := f.Data["message"].(string)
		w.Record(name, "twin.refused", map[string]any{"twin": name, "verb": verb, "fault": f.Kind}, called)
		return nil, &FaultError{Twin: name, Verb: verb, Kind: f.Kind, Message: msg}
	}
	if f := w.faulted(name, verb, Offline, Error, Exhausted); f != nil {
		return refuse(f)
	}
	if f := w.faulted(name, verb, Slow); f != nil {
		w.Advance(f.ms())
	}
	out, err := w.twins[name].Call(w, verb, params)
	if err != nil {
		w.Record(name, "twin.failed", map[string]any{"twin": name, "verb": verb, "error": err.Error()}, called)
		return nil, err
	}
	if f := w.faulted(name, verb, Corrupt); f != nil {
		if _, own := w.twins[name].(Faulter); !own {
			out = garble(out)
		}
		w.Record(name, "twin.answered", map[string]any{"twin": name, "verb": verb, "corrupt": true}, called)
		return out, nil
	}
	w.Record(name, "twin.answered", map[string]any{"twin": name, "verb": verb}, called)
	return out, nil
}

// garble is the default wrong shape: every field renamed, so a program that reads
// one finds nothing there.
func garble(v any) any {
	switch v := trace.Normalize(v).(type) {
	case map[string]any:
		out := map[string]any{}
		for k, x := range v {
			out["~"+k] = x
		}
		return out
	case []any:
		return map[string]any{"items": v}
	default:
		return []any{v}
	}
}

// Handler answers one verb for a FuncTwin.
type Handler func(w *World, params map[string]any) (any, error)

// FuncTwin is a twin written as a handler per verb, with its state in the
// handlers' closures. Most hand-written twins are one of these.
type FuncTwin struct {
	ID       string
	Handlers map[string]Handler
}

// Name is the twin's actor name.
func (t *FuncTwin) Name() string { return t.ID }

// Verbs lists the verbs it has handlers for, sorted.
func (t *FuncTwin) Verbs() []string {
	out := make([]string, 0, len(t.Handlers))
	for v := range t.Handlers {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// Call runs the verb's handler.
func (t *FuncTwin) Call(w *World, verb string, params map[string]any) (any, error) {
	h, ok := t.Handlers[verb]
	if !ok {
		return nil, fmt.Errorf("%s does not answer %s", t.ID, verb)
	}
	return h(w, params)
}
