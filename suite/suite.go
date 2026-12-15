// Package suite rehearses a routine from a test file: twins written in the language stand
// in for its adapters, situations set them up with faults, and rules in proof's check
// language judge every seeded run.
package suite

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/format"

	"github.com/casaide/subroutine/host"
	"github.com/casaide/subroutine/std"
	"github.com/casaide/subroutine/routine"
	"github.com/casaide/subroutine/sim"
	"github.com/casaide/subroutine/sim/check"
)

//go:embed schema.cue
var schema string

//go:embed twin.cue
var twinManifest []byte

// Suite is one test file.
type Suite struct {
	Routine string
	Args    map[string]any
	Seeds   int // how many seeds each situation runs with: 20 unless the file says

	twins      []twin
	situations []situation
	rules      []check.Rule
}

type twin struct {
	Name     string           `json:"-"`
	Manifest []byte           `json:"-"`
	State    map[string]any   `json:"state"`
	Verbs    map[string][]any `json:"verbs"`
}

type situation struct {
	Name   string                    `json:"-"`
	Title  string                    `json:"title"`
	State  map[string]map[string]any `json:"state"`
	Faults []fault                   `json:"faults"`
}

type fault struct {
	Kind    string `json:"kind"`
	Twin    string `json:"twin"`
	After   any    `json:"after"`
	Verb    string `json:"verb"`
	MS      int    `json:"ms"`
	Message string `json:"message"`
}

type file struct {
	Test       string               `json:"test"`
	Args       map[string]any       `json:"args"`
	Seeds      int                  `json:"seeds"`
	Twins      map[string]twin      `json:"twins"`
	Situations map[string]situation `json:"situations"`
	Rules      map[string]struct {
		Title      string   `json:"title"`
		Check      string   `json:"check"`
		Situations []string `json:"situations"`
	} `json:"rules"`
}

// Parse reads a test file, refusing one that breaks the schema or has a check that
// doesn't parse.
func Parse(src []byte) (*Suite, error) {
	ctx := cuecontext.New()
	v := ctx.CompileString(schema).LookupPath(cue.ParsePath("#Test")).Unify(ctx.CompileBytes(src, cue.Filename("test.cue")))
	if err := v.Validate(); err != nil {
		return nil, fmt.Errorf("test: %w", err)
	}
	// a manifest holds types (params: id: string), so it is kept as CUE; the rest is data
	f := file{Twins: map[string]twin{}}
	twins := v.LookupPath(cue.ParsePath("twins"))
	if it, err := twins.Fields(); err == nil {
		for it.Next() {
			var t twin
			if m := it.Value().LookupPath(cue.ParsePath("manifest")); m.Exists() {
				b, err := format.Node(m.Syntax(cue.Raw(), cue.Optional(true), cue.Definitions(true), cue.Docs(true)))
				if err != nil {
					return nil, fmt.Errorf("test: twin %s manifest: %w", it.Selector(), err)
				}
				t.Manifest = b
			}
			for _, part := range []struct {
				path string
				into any
			}{{"state", &t.State}, {"verbs", &t.Verbs}} {
				if pv := it.Value().LookupPath(cue.ParsePath(part.path)); pv.Exists() {
					if err := pv.Decode(part.into); err != nil {
						return nil, fmt.Errorf("test: twin %s: %w", it.Selector(), err)
					}
				}
			}
			f.Twins[it.Selector().Unquoted()] = t
		}
	}
	for _, part := range []struct {
		path string
		into any
	}{{"test", &f.Test}, {"args", &f.Args}, {"seeds", &f.Seeds}, {"situations", &f.Situations}, {"rules", &f.Rules}} {
		if pv := v.LookupPath(cue.ParsePath(part.path)); pv.Exists() {
			if err := pv.Validate(cue.Concrete(true)); err != nil {
				return nil, fmt.Errorf("test: %w", err)
			}
			if err := pv.Decode(part.into); err != nil {
				return nil, fmt.Errorf("test: %s: %w", part.path, err)
			}
		}
	}
	if f.Test == "" {
		return nil, fmt.Errorf("test: no test: name the routine it rehearses")
	}
	s := &Suite{Routine: f.Test, Args: f.Args, Seeds: cmp(f.Seeds, 20)}
	for _, name := range slices.Sorted(maps.Keys(f.Twins)) {
		t := f.Twins[name]
		t.Name = name
		s.twins = append(s.twins, t)
	}
	for _, name := range slices.Sorted(maps.Keys(f.Situations)) {
		st := f.Situations[name]
		st.Name = name
		for _, ft := range st.Faults {
			if ft.Kind != sim.Clock && ft.Twin == "" {
				return nil, fmt.Errorf("test: situation %s: a %s fault needs its twin", name, ft.Kind)
			}
		}
		s.situations = append(s.situations, st)
	}
	if len(s.situations) == 0 {
		s.situations = []situation{{Name: "calm", Title: "As the twins start"}}
	}
	for _, id := range slices.Sorted(maps.Keys(f.Rules)) {
		r := f.Rules[id]
		c, err := check.Parse(r.Check, 1)
		if err != nil {
			return nil, fmt.Errorf("test: rule %s: %w", id, err)
		}
		s.rules = append(s.rules, check.Rule{ID: id, Title: r.Title, Check: c, Scenarios: r.Situations})
	}
	return s, nil
}

func cmp(n, or int) int {
	if n == 0 {
		return or
	}
	return n
}

// Manifests are the adapters the file's twins bring, for the catalog the routine is
// checked against.
func (s *Suite) Manifests() [][]byte {
	var out [][]byte
	for _, t := range s.twins {
		if t.Manifest != nil {
			out = append(out, t.Manifest)
		}
	}
	return out
}

// Run rehearses the file's routine from set, checked against cat, in every situation
// with every seed, and judges the rules.
func (s *Suite) Run(ctx context.Context, cat *routine.Catalog, set *routine.Set) (sim.Report, error) {
	r := set.Get(s.Routine)
	if r == nil {
		return sim.Report{}, fmt.Errorf("test: no routine %s is loaded", s.Routine)
	}
	inner, err := host.NewIn(ctx, "", std.Real(), twinManifest)
	if err != nil {
		return sim.Report{}, err
	}
	verbs := map[string]*routine.Routine{} // twin verb -> its steps as a routine
	for _, t := range s.twins {
		for _, verb := range slices.Sorted(maps.Keys(t.Verbs)) {
			if _, ok := cat.Verb(verb); !ok {
				return sim.Report{}, fmt.Errorf("test: twin %s answers %s, which no adapter offers", t.Name, verb)
			}
			src, err := verbRoutine(t.Name, verb, cat.Params(verb), t.Verbs[verb])
			if err != nil {
				return sim.Report{}, err
			}
			vr, err := inner.Load(src)
			if err != nil {
				return sim.Report{}, fmt.Errorf("test: twin %s verb %s: %w", t.Name, verb, err)
			}
			verbs[verb] = vr
		}
	}
	situations := make([]sim.Situation, len(s.situations))
	for i, st := range s.situations {
		situations[i] = sim.Situation{Name: st.Name, Title: st.Title, Setup: s.setup(ctx, st, inner, verbs)}
	}
	return sim.Rehearse(ctx, r.Program(s.Args), situations, s.rules, sim.Options{Seeds: sim.Seeds(s.Seeds)})
}

// verbRoutine writes a twin's verb as a routine: the verb's params (null when an optional
// one isn't given) and $state are its params, its steps are the twin's.
func verbRoutine(twinName, verb string, params []routine.Param, steps []any) ([]byte, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "name: %q\ntitle: %q\nparams: {state: _", "twin-"+strings.NewReplacer(".", "-", "_", "-").Replace(twinName+"-"+verb), twinName+" "+verb)
	for _, p := range params {
		if p.Optional {
			fmt.Fprintf(&b, ", %q: *null | _", p.Name) // not given: null
		} else {
			fmt.Fprintf(&b, ", %q: _", p.Name)
		}
	}
	js, err := json.Marshal(steps)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(&b, "}\nsteps: %s\n", js)
	return []byte(b.String()), nil
}

// setup puts the twins in a fresh world with this situation's state and faults, and the
// language's own parts, time and chance beside them.
func (s *Suite) setup(ctx context.Context, st situation, inner *host.Host, verbs map[string]*routine.Routine) func(w *sim.World) error {
	return func(w *sim.World) error {
		for _, t := range s.twins {
			state := clone(t.State)
			maps.Copy(state, clone(st.State[t.Name]))
			own := map[string]*routine.Routine{} // only this twin's verbs: two twins never both answer one
			for verb := range t.Verbs {
				own[verb] = verbs[verb]
			}
			if err := w.Add(&cueTwin{name: t.Name, state: state, inner: inner, verbs: own, ctx: ctx}); err != nil {
				return err
			}
		}
		for _, tw := range std.Twins() {
			if err := w.Add(tw); err != nil {
				return err
			}
		}
		if err := w.Add(pureTwin(inner)); err != nil {
			return err
		}
		for _, f := range st.Faults {
			sf := sim.Fault{Kind: f.Kind, Twin: f.Twin, Data: map[string]any{}}
			if f.Verb != "" {
				sf.Data["verb"] = f.Verb
			}
			if f.MS > 0 {
				sf.Data["ms"] = f.MS
			}
			if f.Message != "" {
				sf.Data["message"] = f.Message
			}
			switch a := f.After.(type) {
			case nil:
				if err := w.Start(sf); err != nil {
					return err
				}
			case []any:
				lo, _ := a[0].(int64)
				hi, _ := a[1].(int64)
				w.After(w.Rand.Int(int(min(lo, hi)), int(max(lo, hi))), sf)
			case int64:
				w.After(int(a), sf)
			default:
				return fmt.Errorf("fault after %v: want a count or [from, to]", a)
			}
		}
		return nil
	}
}

func clone(m map[string]any) map[string]any {
	out := map[string]any{}
	if m == nil {
		return out
	}
	b, _ := json.Marshal(m)
	json.Unmarshal(b, &out)
	return out
}

// cueTwin answers its verbs by running their steps, with its state.
type cueTwin struct {
	name  string
	state map[string]any
	inner *host.Host
	verbs map[string]*routine.Routine
	ctx   context.Context
	owned []string
}

func (t *cueTwin) Name() string { return t.name }

func (t *cueTwin) Verbs() []string {
	if t.owned == nil {
		for verb := range t.verbs {
			t.owned = append(t.owned, verb)
		}
		slices.Sort(t.owned)
	}
	return t.owned
}

func (t *cueTwin) Call(w *sim.World, verb string, params map[string]any) (any, error) {
	r := t.verbs[verb]
	args := maps.Clone(params)
	args["state"] = clone(t.state)
	own := map[string]std.Func{"twin": func(_ context.Context, stdin []byte, _ ...string) ([]byte, error) {
		var job struct {
			Verb   string
			Params struct {
				Key  string
				To   any
				Type string
				Data map[string]any
			}
		}
		if err := json.Unmarshal(stdin, &job); err != nil {
			return nil, err
		}
		switch job.Verb {
		case "twin.put":
			t.state[job.Params.Key] = job.Params.To
		case "twin.record":
			w.Record(t.name, job.Params.Type, job.Params.Data)
		}
		return []byte("{}"), nil
	}}
	maps.Copy(own, std.Effects(std.In(w)))
	v, err := r.Give(context.WithoutCancel(t.ctx), args, t.inner.With(own))
	if err != nil {
		return nil, err
	}
	if v == nil {
		return map[string]any{}, nil
	}
	return v, nil
}

// pureTwin answers the language's own value and list parts, so a rehearsed routine's
// every call goes through the world.
func pureTwin(inner *host.Host) sim.Twin {
	t := &sim.FuncTwin{ID: "parts", Handlers: map[string]sim.Handler{}}
	for _, a := range inner.Cat.Adapters() {
		if _, ok := std.Plugins()[a.Name]; !ok {
			continue
		}
		for _, verb := range a.Verbs {
			t.Handlers[verb] = func(_ *sim.World, params map[string]any) (any, error) {
				return inner.Call(context.Background(), verb, params)
			}
		}
	}
	return t
}
