package check

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/casaide/subroutine/sim/trace"
)

// Results of one check on one trace.
const (
	Pass     = "pass"
	Fail     = "fail"
	Unproven = "unproven" // causal order only: the order that decides it isn't known
)

// Ordering modes.
const (
	Strict = "strict" // seq is the true order, as in a simulated run
	Causal = "causal" // only happens-before counts, as in a real run
)

const maxFailures = 5

// EventRef is how a result names an event.
type EventRef struct {
	Seq   int    `json:"seq"`
	Actor string `json:"actor"`
	Lseq  int    `json:"lseq"`
	Type  string `json:"type"`
	Data  any    `json:"data"`
}

func refOf(e *trace.Event) EventRef {
	return EventRef{Seq: e.Seq, Actor: e.Actor, Lseq: e.Lseq, Type: e.Type, Data: e.Data}
}

// Failure is a clause that didn't hold: which line, why, the event that broke it
// (nil for a missing event), the forall anchors it was under and its bindings.
type Failure struct {
	Line     int            `json:"line"`
	Clause   string         `json:"clause"`
	Reason   string         `json:"reason"`
	Event    *EventRef      `json:"event"`
	Anchors  []EventRef     `json:"anchors"`
	Bindings map[string]any `json:"bindings"`
}

// Doubt is a clause whose result depends on an order the trace can't establish.
type Doubt struct {
	Line    int        `json:"line"`
	Clause  string     `json:"clause"`
	Reason  string     `json:"reason"`
	Anchors []EventRef `json:"anchors"`
}

// AnchorCount says how many events a top-level forall matched.
type AnchorCount struct {
	Line   int    `json:"line"`
	Clause string `json:"clause"`
	Count  int    `json:"count"`
}

// Result is a check's result on one trace.
type Result struct {
	Result   string        `json:"result"`
	Failures []Failure     `json:"failures"`
	Unproven []Doubt       `json:"unproven"`
	Anchors  []AnchorCount `json:"anchors"`
}

// Evaluate runs a check against one trace's events, in Strict or Causal order.
// It errors only on a check that can't be judged at all: a negated variable used
// before it is bound, or cause links that form a cycle.
func Evaluate(c *Check, events []trace.Event, mode string) (res Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(evalError)
			if !ok {
				panic(r)
			}
			err = e
		}
	}()
	ev := &evaluator{events: events, counts: map[*Node]int{}}
	switch mode {
	case Strict, "":
		ev.rel = strictRel
	case Causal:
		ev.rel = causalRel(events)
	default:
		return Result{}, fmt.Errorf("unknown order mode: %s", mode)
	}
	scope := make([]scoped, len(events))
	for i := range events {
		scope[i] = scoped{&events[i], true}
	}
	out := ev.block(c.Body, scope, ctx{bindings: map[string]any{}})
	res = Result{Result: out.result, Failures: out.failures, Unproven: out.unproven, Anchors: []AnchorCount{}}
	for _, n := range c.Body {
		if n.Kind == Forall {
			res.Anchors = append(res.Anchors, AnchorCount{n.Line, n.Text, ev.counts[n]})
		}
	}
	return res, nil
}

type evalError struct{ msg string }

func (e evalError) Error() string { return e.msg }

type rel int

const (
	relSame rel = iota
	relBefore
	relAfter
	relConcurrent
)

type scoped struct {
	e    *trace.Event
	sure bool
}

type ctx struct {
	bindings map[string]any
	anchors  []*trace.Event
}

type outcome struct {
	result   string
	failures []Failure
	unproven []Doubt
}

type evaluator struct {
	events []trace.Event
	rel    func(a, b *trace.Event) rel
	counts map[*Node]int
}

func strictRel(a, b *trace.Event) rel {
	switch {
	case a == b:
		return relSame
	case a.Seq < b.Seq:
		return relBefore
	}
	return relAfter
}

// causalRel orders by happens-before: the same actor and a lower lseq, or
// reachable through cause links. Unrelated events are concurrent.
func causalRel(events []trace.Event) func(a, b *trace.Event) rel {
	byRef := map[trace.Ref]*trace.Event{}
	byActor := map[string][]*trace.Event{}
	for i := range events {
		e := &events[i]
		byRef[e.Ref()] = e
		byActor[e.Actor] = append(byActor[e.Actor], e)
	}
	prev := map[*trace.Event]*trace.Event{}
	for _, list := range byActor {
		slices.SortStableFunc(list, func(a, b *trace.Event) int { return a.Lseq - b.Lseq })
		for i := 1; i < len(list); i++ {
			prev[list[i]] = list[i-1]
		}
	}
	clocks := map[*trace.Event]map[string]int{}
	visiting := map[*trace.Event]bool{}
	// Iterative, so a long chain of events can't overflow the stack
	clock := func(start *trace.Event) map[string]int {
		todo := []*trace.Event{start}
		for len(todo) > 0 {
			e := todo[len(todo)-1]
			if _, ok := clocks[e]; ok {
				todo = todo[:len(todo)-1]
				continue
			}
			var deps []*trace.Event
			if p, ok := prev[e]; ok {
				deps = append(deps, p)
			}
			for _, c := range e.Cause {
				if d, ok := byRef[c]; ok {
					deps = append(deps, d)
				}
			}
			var pending []*trace.Event
			for _, d := range deps {
				if _, ok := clocks[d]; !ok {
					pending = append(pending, d)
				}
			}
			if len(pending) > 0 {
				if visiting[e] {
					panic(evalError{fmt.Sprintf("cause links form a cycle at %s#%d", e.Actor, e.Lseq)})
				}
				visiting[e] = true
				todo = append(todo, pending...)
				continue
			}
			delete(visiting, e)
			vc := map[string]int{}
			for _, d := range deps {
				for actor, n := range clocks[d] {
					if old, ok := vc[actor]; !ok || old < n {
						vc[actor] = n
					}
				}
			}
			vc[e.Actor] = e.Lseq
			clocks[e] = vc
			todo = todo[:len(todo)-1]
		}
		return clocks[start]
	}
	hb := func(a, b *trace.Event) bool {
		n, ok := clock(b)[a.Actor]
		return ok && n >= a.Lseq
	}
	return func(a, b *trace.Event) rel {
		switch {
		case a == b:
			return relSame
		case hb(a, b):
			return relBefore
		case hb(b, a):
			return relAfter
		}
		return relConcurrent
	}
}

func pass() outcome { return outcome{result: Pass} }

func refs(evs []*trace.Event) []EventRef {
	out := make([]EventRef, len(evs))
	for i, e := range evs {
		out[i] = refOf(e)
	}
	return out
}

func failed(n *Node, c ctx, e *trace.Event, reason string) outcome {
	f := Failure{Line: n.Line, Clause: n.Text, Reason: reason, Anchors: refs(c.anchors), Bindings: c.bindings}
	if e != nil {
		r := refOf(e)
		f.Event = &r
	}
	return outcome{result: Fail, failures: []Failure{f}}
}

func doubt(n *Node, c ctx, reason string) outcome {
	return outcome{result: Unproven, unproven: []Doubt{{n.Line, n.Text, reason, refs(c.anchors)}}}
}

func combine(results []outcome) outcome {
	out := outcome{result: Pass}
	for _, r := range results {
		switch r.result {
		case Fail:
			out.result = Fail
			for _, f := range r.failures {
				if len(out.failures) < maxFailures {
					out.failures = append(out.failures, f)
				}
			}
		case Unproven:
			if out.result == Pass {
				out.result = Unproven
			}
			for _, u := range r.unproven {
				if len(out.unproven) < maxFailures {
					out.unproven = append(out.unproven, u)
				}
			}
		}
	}
	if out.result != Fail {
		out.failures = nil
	}
	return out
}

type hit struct {
	e    *trace.Event
	sure bool
	b    map[string]any
}

func (ev *evaluator) matches(p *Pattern, scope []scoped, bindings map[string]any) []hit {
	var out []hit
	for _, s := range scope {
		if b := match(p, s.e, bindings); b != nil {
			out = append(out, hit{s.e, s.sure, b})
		}
	}
	return out
}

func (ev *evaluator) all() []scoped {
	out := make([]scoped, len(ev.events))
	for i := range ev.events {
		out[i] = scoped{&ev.events[i], true}
	}
	return out
}

func (ev *evaluator) block(nodes []*Node, scope []scoped, c ctx) outcome {
	results := make([]outcome, len(nodes))
	for i, n := range nodes {
		results[i] = ev.clause(n, scope, c)
	}
	return combine(results)
}

func (ev *evaluator) clause(n *Node, scope []scoped, c ctx) outcome {
	switch n.Kind {
	case Forall:
		return ev.forall(n, scope, c)
	case Expect:
		m := ev.matches(n.Pattern, scope, c.bindings)
		for _, x := range m {
			if x.sure {
				return pass()
			}
		}
		if len(m) > 0 {
			return doubt(n, c, "only matches are concurrent with the scope")
		}
		return failed(n, c, nil, "no matching event")
	case Once, Count:
		m := ev.matches(n.Pattern, scope, c.bindings)
		var sureHits []hit
		for _, x := range m {
			if x.sure {
				sureHits = append(sureHits, x)
			}
		}
		sure, maybe := len(sureHits), len(m)-len(sureHits)
		op, want := n.Op, n.N
		if n.Kind == Once {
			op, want = "==", 1
		}
		ok := func(k int) bool {
			switch op {
			case "==":
				return k == want
			case "<=":
				return k <= want
			case ">=":
				return k >= want
			case "<":
				return k < want
			}
			return k > want
		}
		anyOK, allOK := false, true
		for k := sure; k <= sure+maybe; k++ {
			if ok(k) {
				anyOK = true
			} else {
				allOK = false
			}
		}
		if allOK {
			return pass()
		}
		if anyOK {
			return doubt(n, c, fmt.Sprintf("%d matching, %d more concurrent with the scope", sure, maybe))
		}
		var extra *trace.Event
		if want < len(sureHits) {
			extra = sureHits[want].e
		} else if len(m) > 0 {
			extra = m[0].e
		}
		if op != "==" && op != "<=" && op != "<" {
			extra = nil
		}
		return failed(n, c, extra, fmt.Sprintf("%d matching, expected %s %d", sure+maybe, op, want))
	case Never:
		if n.Until != nil {
			return ev.neverUntil(n, scope, c)
		}
		m := ev.matches(n.Pattern, scope, c.bindings)
		for _, x := range m {
			if x.sure {
				return failed(n, c, x.e, "matching event")
			}
		}
		if len(m) > 0 {
			return doubt(n, c, "a matching event is concurrent with the scope")
		}
		return pass()
	case Before:
		return ev.before(n, scope, c)
	}
	panic(evalError{"unknown clause: " + n.Kind})
}

func (ev *evaluator) neverUntil(n *Node, scope []scoped, c ctx) outcome {
	var results []outcome
	for _, p := range ev.matches(n.Pattern, scope, c.bindings) {
		qs := ev.matches(n.Until, scope, p.b)
		rels := make([]rel, len(qs))
		cleared, open := false, false
		for i, q := range qs {
			rels[i] = ev.rel(q.e, p.e)
			if q.sure && rels[i] == relBefore {
				cleared = true
			}
			if rels[i] == relBefore || rels[i] == relConcurrent {
				open = true
			}
		}
		if cleared {
			continue
		}
		if p.sure && !open {
			results = append(results, failed(n, c, p.e, `happened before any matching "until" event`))
		} else {
			results = append(results, doubt(n, c, `order against the "until" event is unknown`))
		}
	}
	return combine(results)
}

func (ev *evaluator) before(n *Node, scope []scoped, c ctx) outcome {
	all := ev.all()
	var results []outcome
	for _, q := range ev.matches(n.Then, scope, c.bindings) {
		found, concurrent := false, false
		for _, p := range ev.matches(n.First, all, q.b) {
			switch ev.rel(p.e, q.e) {
			case relBefore:
				found = true
			case relConcurrent:
				concurrent = true
			}
		}
		if found {
			continue
		}
		if q.sure && !concurrent {
			results = append(results, failed(n, c, q.e, "no matching earlier event"))
		} else {
			results = append(results, doubt(n, c, "order against the earlier event is unknown"))
		}
	}
	return combine(results)
}

func (ev *evaluator) forall(n *Node, scope []scoped, c ctx) outcome {
	var results []outcome
	anchors := 0
	for _, a := range ev.matches(n.Anchor, scope, c.bindings) {
		sure, b := a.sure, a.b
		if n.Where != nil {
			var before, concurrent *hit
			for _, w := range ev.matches(n.Where, ev.all(), b) {
				w := w
				switch ev.rel(w.e, a.e) {
				case relBefore:
					if before == nil {
						before = &w
					}
				case relConcurrent:
					if concurrent == nil {
						concurrent = &w
					}
				}
			}
			switch {
			case before != nil:
				b = before.b
			case concurrent != nil:
				b = concurrent.b
				sure = false
			default:
				continue
			}
		}
		anchors++
		var inner []scoped
		for _, s := range scope {
			switch ev.rel(a.e, s.e) {
			case relBefore:
				inner = append(inner, scoped{s.e, s.sure && sure})
			case relConcurrent:
				inner = append(inner, scoped{s.e, false})
			}
		}
		res := ev.block(n.Body, inner, ctx{bindings: b, anchors: append(slices.Clone(c.anchors), a.e)})
		if !sure && res.result == Fail {
			results = append(results, doubt(n, c, "the anchor itself is only possibly in scope"))
		} else {
			results = append(results, res)
		}
	}
	ev.counts[n] += anchors
	return combine(results)
}

// missing stands for JavaScript's undefined: a field the event doesn't have.
type missing struct{}

// get reads a dot path from data as proof does: each part must be an own
// property of an object, or an index (or length) of an array.
func get(data any, key string) any {
	v := data
	for _, part := range splitDots(key) {
		switch x := v.(type) {
		case map[string]any:
			next, ok := x[part]
			if !ok {
				return missing{}
			}
			v = next
		case []any:
			if part == "length" {
				v = float64(len(x))
				continue
			}
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(x) || strconv.Itoa(i) != part {
				return missing{}
			}
			v = x[i]
		default:
			return missing{}
		}
	}
	return v
}

func splitDots(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// same compares as proof does: primitives by their string form, so 1 matches
// "1", and objects by their canonical JSON.
func same(a, b any) bool {
	_, am := a.(missing)
	_, bm := b.(missing)
	if am || bm {
		return false
	}
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	ap, aok := primitive(a)
	bp, bok := primitive(b)
	if aok && bok {
		return ap == bp
	}
	return trace.Canonical(a) == trace.Canonical(b)
}

func primitive(v any) (string, bool) {
	switch v := v.(type) {
	case string:
		return v, true
	case bool:
		return strconv.FormatBool(v), true
	case float64:
		return trace.JSNumber(v), true
	case int:
		return trace.JSNumber(float64(v)), true
	}
	return "", false
}

type deferredCheck struct {
	spec   Value
	actual any
}

func matchValue(spec Value, actual any, b map[string]any, deferred *[]deferredCheck) bool {
	_, isMissing := actual.(missing)
	switch {
	case spec.Kind == Any:
		return !isMissing
	case spec.Negate:
		*deferred = append(*deferred, deferredCheck{spec, actual})
		return true
	case spec.Kind == Lit:
		return same(actual, spec.Lit)
	case isMissing:
		return false
	}
	if bound, ok := b[spec.Name]; ok {
		return same(actual, bound)
	}
	b[spec.Name] = actual
	return true
}

// match returns the bindings extended by this match, or nil. Positive values are
// checked first, so a negated variable can use one bound in the same pattern.
func match(p *Pattern, e *trace.Event, bindings map[string]any) map[string]any {
	if p.Type != "*" && p.Type != e.Type {
		return nil
	}
	b := make(map[string]any, len(bindings)+len(p.Fields))
	for k, v := range bindings {
		b[k] = v
	}
	var deferred []deferredCheck
	for _, f := range p.Fields {
		if !matchValue(f.Value, get(e.Data, f.Key), b, &deferred) {
			return nil
		}
	}
	if p.Actor != nil && !matchValue(*p.Actor, e.Actor, b, &deferred) {
		return nil
	}
	for _, d := range deferred {
		var target any
		if d.spec.Kind == Lit {
			target = d.spec.Lit
		} else if bound, ok := b[d.spec.Name]; ok {
			target = bound
		} else {
			panic(evalError{fmt.Sprintf("$%s is negated before it is bound", d.spec.Name)})
		}
		if _, isMissing := d.actual.(missing); !isMissing && same(d.actual, target) {
			return nil
		}
	}
	return b
}
