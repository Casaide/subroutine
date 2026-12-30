// Package routine loads, checks, runs and writes routines: press chains saved as small
// CUE programs. The schema (schema.cue) gives a routine its shape; the verbs adapters
// declare in their manifests give each call's params their constraints;
// live facts such as the devices Helm knows narrow those constraints further. A routine
// that breaks any of them cannot be loaded, so it cannot be saved.
package routine

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/cuecontext"
	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"

	"github.com/casaide/subroutine/diag"
)

//go:embed schema.cue
var schemaCUE string

// Facts are what Helm knows right now that routines may name.
type Facts struct {
	// Lists holds the entries Helm last read from each pick source, e.g. "device.list".
	// A source that is missing (or nil) hasn't been read: any non-empty value is allowed.
	Lists map[string][]Choice
}

// Choice is one entry of a pick source: the value a routine stores, what a person sees,
// and whether it can be chosen now (an offline TV can't).
type Choice struct {
	Value any
	Label string
	Live  bool
	// Why says why one that isn't live can't be picked: its live field's word ("busy"),
	// or "offline" when the field is a yes/no.
	Why string
}

// Catalog holds the schema, every verb adapters declare and the facts that narrow them.
type Catalog struct {
	ctx      *cue.Context
	root     cue.Value
	facts    Facts
	verbs    map[string]cue.Value // verb id -> its #Verb value, picks applied
	declared map[string]cue.Value // verb id -> its #Verb value as written, for lifting constraints
	owners   map[string]Owner     // verb id -> the adapter that offers it
	adapters []Adapter
	entities map[string]cue.Value // entity name -> its #Entity value
	keeps    []Keep
	brought  map[string][]byte // "<adapter>/<name>.cue" -> the routine's source
	events   map[string]Event  // event id -> what it is
}

// Event is something an adapter can say has happened, which starts routines with when.
type Event struct {
	ID      string `json:"-"`
	Adapter string `json:"-"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	Read    string `json:"read,omitempty"` // the verb that gives its reading now, for a try
}

// Event is the event of that id.
func (c *Catalog) Event(id string) (Event, bool) {
	e, ok := c.events[id]
	return e, ok
}

// Events are every event the catalog knows, by id.
func (c *Catalog) Events() []Event {
	out := make([]Event, 0, len(c.events))
	for _, e := range c.events {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b Event) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// NewCatalog builds a catalog from adapter manifests, each CUE (or JSON, which is CUE)
// declaring a #Manifest. A bare verb "space" of adapter "nas" becomes "nas.space". Params with a pick are narrowed to the source's live entries.
func NewCatalog(facts Facts, manifests ...[]byte) (*Catalog, error) {
	// First pass: find every pick source, so #Picks can name each one.
	first, err := compile(facts, nil, manifests)
	if err != nil {
		return nil, err
	}
	sources := map[string]string{} // pick source -> its name, if any
	for _, v := range first.verbs {
		for _, pk := range picks(v) {
			if sources[pk.From] == "" {
				sources[pk.From] = pk.Name
			}
		}
	}
	c, err := compile(facts, sources, manifests)
	if err != nil {
		return nil, err
	}
	for id, v := range c.verbs {
		for param, pk := range picks(v) {
			if _, ok := c.verbs[pk.From]; !ok {
				return nil, fmt.Errorf("verb %s param %s picks from %s, which no adapter offers", id, param, pk.From)
			}
			if !hasParam(v, param) {
				return nil, fmt.Errorf("verb %s picks param %s, which it doesn't have", id, param)
			}
		}
	}
	return c, nil
}

func compile(facts Facts, sources map[string]string, manifests [][]byte) (*Catalog, error) {
	src := "package helm\n" + body(schemaCUE)
	for _, from := range slices.Sorted(maps.Keys(sources)) {
		src += fmt.Sprintf("#Picks: %q: %s\n", from, pickConstraint(facts.Lists[from], facts.Lists[from] != nil))
		if name := sources[from]; name != "" {
			src += fmt.Sprintf("#%s: #Picks[%q]\n", name, from)
		}
	}
	ctx := cuecontext.New()
	root := ctx.CompileString(src, cue.Filename("helm.cue"))
	if err := root.Validate(); err != nil {
		return nil, fmt.Errorf("schema: %s", details(err))
	}
	c := &Catalog{ctx: ctx, root: root, facts: facts, verbs: map[string]cue.Value{}, declared: map[string]cue.Value{}, owners: map[string]Owner{}, entities: map[string]cue.Value{}}
	for i, m := range manifests {
		v := ctx.CompileBytes(m, cue.Filename(fmt.Sprintf("manifest-%d.cue", i)), cue.Scope(root))
		if err := c.addManifest(v, sources != nil); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// pickConstraint is the CUE a pick source allows: its live values once read, else any.
func pickConstraint(list []Choice, read bool) string {
	if !read {
		return `string & !=""`
	}
	var live []string
	for _, ch := range list {
		if ch.Live {
			b, _ := json.Marshal(ch.Value)
			live = append(live, string(b))
		}
	}
	if len(live) == 0 {
		return `string & !="" & =~"^$"` // read, and nothing can be chosen now
	}
	return strings.Join(live, " | ")
}

func (c *Catalog) addManifest(v cue.Value, applyPicks bool) error {
	v = c.def("#Manifest").Unify(v)
	if err := v.Validate(cue.Concrete(false)); err != nil {
		return fmt.Errorf("manifest: %s", details(err))
	}
	name, _ := v.LookupPath(cue.ParsePath("name")).String()
	ad := Adapter{Name: name}
	ad.Version, _ = v.LookupPath(cue.ParsePath("version")).String()
	ad.Summary, _ = v.LookupPath(cue.ParsePath("summary")).String()
	ad.Own, _ = v.LookupPath(cue.ParsePath("own")).Bool()
	ad.Group, _ = v.LookupPath(cue.ParsePath("group")).String()
	if gs, err := v.LookupPath(cue.ParsePath("groups")).Fields(); err == nil {
		ad.Groups = map[string]string{}
		for gs.Next() {
			var kinds []string
			gs.Value().Decode(&kinds)
			for _, k := range kinds {
				ad.Groups[k] = gs.Selector().Unquoted()
			}
		}
	}
	defer func() { c.adapters = append(c.adapters, ad) }()
	if accs, err := v.LookupPath(cue.ParsePath("accounts")).Fields(); err == nil {
		for accs.Next() {
			a := Account{Source: accs.Selector().Unquoted(), Adapter: name}
			a.Kind, _ = accs.Value().LookupPath(cue.ParsePath("kind")).String()
			a.Title, _ = accs.Value().LookupPath(cue.ParsePath("title")).String()
			ad.Accounts = append(ad.Accounts, a)
		}
	}
	if rs, err := v.LookupPath(cue.ParsePath("routines")).Fields(); err == nil {
		for rs.Next() {
			node := rs.Value().Syntax(cue.Final(), cue.Optional(true), cue.Docs(true))
			if lit, ok := node.(*ast.StructLit); ok {
				node = &ast.File{Decls: lit.Elts}
			}
			src, err := format.Node(node)
			if err != nil {
				return fmt.Errorf("manifest %s routine %s: %w", name, rs.Selector().Unquoted(), err)
			}
			if c.brought == nil {
				c.brought = map[string][]byte{}
			}
			c.brought[name+"/"+rs.Selector().Unquoted()+".cue"] = src
		}
	}
	if ks, err := v.LookupPath(cue.ParsePath("keeps")).Fields(); err == nil {
		for ks.Next() {
			k := Keep{ID: ks.Selector().Unquoted(), Adapter: name}
			if err := ks.Value().Decode(&k); err != nil {
				return fmt.Errorf("manifest %s keeps %s: %s", name, k.ID, details(err))
			}
			c.keeps = append(c.keeps, k)
		}
	}
	if ents, err := v.LookupPath(cue.ParsePath("entities")).Fields(); err == nil {
		for ents.Next() {
			e := ents.Selector().Unquoted()
			if old, dup := c.entities[e]; dup {
				// shared by several plugins is fine, as long as they all mean the same thing
				if old.Subsume(ents.Value()) != nil || ents.Value().Subsume(old) != nil {
					return fmt.Errorf("manifest %s: entity %s is declared twice, differently", name, e)
				}
				continue
			}
			c.entities[e] = ents.Value()
		}
	}
	if evs, err := v.LookupPath(cue.ParsePath("events")).Fields(); err == nil {
		for evs.Next() {
			id := evs.Selector().Unquoted()
			if !strings.Contains(id, ".") {
				id = name + "." + id
			}
			if _, dup := c.events[id]; dup {
				return fmt.Errorf("manifest %s: event %s is declared twice", name, id)
			}
			e := Event{ID: id, Adapter: name}
			if err := evs.Value().Decode(&e); err != nil {
				return fmt.Errorf("manifest %s event %s: %s", name, id, details(err))
			}
			e.ID, e.Adapter = id, name
			if c.events == nil {
				c.events = map[string]Event{}
			}
			c.events[id] = e
		}
	}
	it, err := v.LookupPath(cue.ParsePath("verbs")).Fields()
	if err != nil {
		return err
	}
	for it.Next() {
		id := it.Selector().Unquoted()
		if !strings.Contains(id, ".") {
			id = name + "." + id
		}
		if _, dup := c.verbs[id]; dup {
			return fmt.Errorf("manifest %s: verb %s is declared twice", name, id)
		}
		vb := it.Value()
		c.declared[id] = vb
		c.owners[id] = Owner{Adapter: name, Verb: it.Selector().Unquoted()}
		ad.Verbs = append(ad.Verbs, id)
		if applyPicks {
			for param, pk := range picks(vb) {
				sel := cue.Str(param)
				if !vb.LookupPath(cue.MakePath(cue.Str("params"), sel)).Exists() {
					sel = sel.Optional()
				}
				narrow := c.ctx.CompileString(fmt.Sprintf("#Picks[%q]", pk.From), cue.Scope(c.root))
				vb = vb.FillPath(cue.MakePath(cue.Str("params"), sel), narrow)
				if err := vb.Validate(cue.Concrete(false)); err != nil {
					return fmt.Errorf("manifest %s verb %s pick %s: %s", name, id, param, details(err))
				}
			}
		}
		c.verbs[id] = vb
	}
	return nil
}

// Verbs lists the verb ids the catalog knows, sorted.
func (c *Catalog) Verbs() []string {
	ids := make([]string, 0, len(c.verbs))
	for id := range c.verbs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (c *Catalog) def(name string) cue.Value { return c.root.LookupPath(cue.ParsePath(name)) }

// body drops a file's package clause so files can share one compile.
func body(src string) string {
	var out []string
	for _, l := range strings.Split(src, "\n") {
		if !strings.HasPrefix(l, "package ") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n") + "\n"
}

// details is every error in err with its path, one per line.
func details(err error) string {
	return strings.TrimSpace(cueerrors.Details(err, nil))
}

// Routine is a loaded, checked routine. It keeps its syntax tree, so writing it back
// keeps its comments and layout.
type Routine struct {
	Name   string
	Title  string
	Place  string // "filter", "collection", a host's own word, or ""
	Order  int
	Role   string        // the least role that sees it, or "" for everyone
	On     string        // the entity it is offered on, or a filter narrows
	Item   string        // what the item it is pressed on is called in its steps
	Until  string        // a press: the filter whose items it is done for
	add    []step        // a collection: puts the item on
	remove []step        // a collection: takes it off, with $entry
	ids    string        // a filter's ref to the ids it keeps
	Every  time.Duration // start: how often it runs by itself, or 0
	every  string        // as written: "15m"
	At     string        // start: the time of day it runs by itself ("7:30"), or ""
	Days   string        // with At: "weekdays", "weekends", "mon,wed"; "" is every day
	When   string        // start: the event it runs on each time it fires, or ""
	WhenAs string        // what the event's reading is called in its steps: "event" by default

	cat    *Catalog
	file   *ast.File
	value  cue.Value // unified with #Routine
	params cue.Value
	steps  []step
	lib    *Set // the routines loaded with this one, for run
}

// Load parses and checks a routine. A routine that breaks the schema, calls a verb the
// catalog doesn't know, gives a param a value its verb refuses or reads a name that
// isn't in scope is refused.
func (c *Catalog) Load(src []byte) (*Routine, error) {
	f, err := parser.ParseFile("routine.cue", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("routine: %s", details(err))
	}
	return c.build(f, nil)
}

func (c *Catalog) build(f *ast.File, lib *Set) (*Routine, error) {
	v := c.ctx.BuildFile(f, cue.Scope(c.root))
	v = c.def("#Routine").Unify(v)
	if err := v.Validate(cue.Concrete(false)); err != nil {
		return nil, sayingSchema(err, f, v)
	}
	r := &Routine{cat: c, file: f, value: v, params: v.LookupPath(cue.ParsePath("params")), lib: lib}
	r.Name, _ = v.LookupPath(cue.ParsePath("name")).String()
	r.Title, _ = v.LookupPath(cue.ParsePath("title")).String()
	r.Place, _ = v.LookupPath(cue.ParsePath("place")).String()
	if o, err := v.LookupPath(cue.ParsePath("order")).Int64(); err == nil {
		r.Order = int(o)
	}
	r.Role, _ = v.LookupPath(cue.ParsePath("role")).String()
	r.On, _ = v.LookupPath(cue.ParsePath("on")).String()
	r.Item, _ = v.LookupPath(cue.ParsePath("item")).String()
	r.Until, _ = v.LookupPath(cue.ParsePath("until")).String()
	r.ids, _ = v.LookupPath(cue.ParsePath("ids")).String()
	if e, err := v.LookupPath(cue.ParsePath("start.every")).String(); err == nil {
		r.Every, r.every = every(e), e
	}
	if err := oneStart(r.Name, v); err != nil {
		return nil, err
	}
	r.At, _ = v.LookupPath(cue.ParsePath("start.at")).String()
	r.Days, _ = v.LookupPath(cue.ParsePath("start.days")).String()
	if e, err := v.LookupPath(cue.ParsePath("start.when.event")).String(); err == nil {
		r.When, r.WhenAs = e, "event"
		if a, err := v.LookupPath(cue.ParsePath("start.when.as")).String(); err == nil {
			r.WhenAs = a
		}
	}
	if err := r.checkParams(); err != nil {
		return nil, err
	}
	for _, part := range []struct {
		name string
		to   *[]step
	}{{"add", &r.add}, {"remove", &r.remove}} {
		var raw []map[string]any
		if p := v.LookupPath(cue.ParsePath(part.name)); p.Exists() {
			if err := p.Decode(&raw); err != nil {
				return nil, fmt.Errorf("routine %s %s: %s", r.Name, part.name, details(err))
			}
			s, err := parseSteps(raw, part.name)
			if err != nil {
				return nil, fmt.Errorf("routine %s: %w", r.Name, err)
			}
			*part.to = s
		}
	}
	if err := r.checkOn(); err != nil {
		return nil, fmt.Errorf("routine %s: %w", r.Name, err)
	}
	if err := r.checkWhen(); err != nil {
		return nil, fmt.Errorf("routine %s: %w", r.Name, err)
	}
	var raw []map[string]any
	if err := v.LookupPath(cue.ParsePath("steps")).Decode(&raw); err != nil {
		return nil, fmt.Errorf("routine %s steps: %s", r.Name, details(err))
	}
	var err error
	if r.steps, err = parseSteps(raw, "steps"); err != nil {
		return nil, fmt.Errorf("routine %s: %w", r.Name, err)
	}
	if r.Placed() {
		// A placed routine's step over a verb no adapter here offers is left off, and so is
		// one that runs a routine this caller doesn't have (or that is left out); the
		// routine stays, unless that leaves it with nothing.
		var kept []step
		var gone []string
		for _, st := range r.steps {
			if _, ok := c.verbs[st.call]; st.call != "" && !ok {
				gone = append(gone, st.call)
				continue
			}
			if st.run != "" && lib != nil && (!lib.names[st.run] || lib.leftOut(st.run) != nil) {
				lib.missing = append(lib.missing, fmt.Errorf("routine %s: %s: run %s: no routine of that name is loaded with this one", r.Name, st.path, st.run))
				gone = append(gone, st.run)
				continue
			}
			kept = append(kept, st)
		}
		if len(kept) == 0 && len(gone) > 0 {
			return nil, fmt.Errorf("routine %s: %w %s", r.Name, ErrNoAdapter, strings.Join(gone, ", "))
		}
		r.steps = kept
	}
	scope := map[string]bool{}
	for _, p := range r.ParamNames() {
		scope[p] = true
	}
	if r.Item != "" && r.Place != "collection" { // a collection reads itself without an item
		scope[r.Item] = true
	}
	if r.When != "" {
		scope[r.WhenAs] = true
	}
	if err := r.check(r.steps, scope); err != nil {
		return nil, fmt.Errorf("routine %s: %w", r.Name, err)
	}
	if r.Place == "collection" {
		if err := r.check(r.add, map[string]bool{r.Item: true}); err != nil {
			return nil, fmt.Errorf("routine %s add: %w", r.Name, err)
		}
		if err := r.check(r.remove, map[string]bool{r.Item: true, "entry": true}); err != nil {
			return nil, fmt.Errorf("routine %s remove: %w", r.Name, err)
		}
	}
	for _, n := range refs(r.ids) {
		if !scope[n] {
			return nil, fmt.Errorf("routine %s: ids reads $%s, which is not a param or a result of its steps", r.Name, n)
		}
	}
	ids := map[string]bool{}
	for _, b := range r.Buttons() {
		ids[b.ID] = true
	}
	for _, b := range r.Buttons() {
		if b.EmptyGo != "" && (!ids[b.EmptyGo] || b.EmptyGo == b.ID) {
			return nil, fmt.Errorf("routine %s: %s: empty.go %q is not another button here", r.Name, b.Title, b.EmptyGo)
		}
	}
	return r, nil
}

// checkWhen refuses an event no adapter here says, and a name for its reading that a
// param or the item already has.
func (r *Routine) checkWhen() error {
	if r.When == "" {
		return nil
	}
	if _, ok := r.cat.events[r.When]; !ok {
		ids := make([]string, 0, len(r.cat.events))
		for id := range r.cat.events {
			ids = append(ids, id)
		}
		msg := fmt.Sprintf("%s isn't an event", r.When)
		if near := diag.Near(r.When, ids); len(near) > 0 {
			msg += ": help: " + near[0]
		}
		return errors.New(msg)
	}
	if r.WhenAs == r.Item || slices.Contains(r.ParamNames(), r.WhenAs) {
		return fmt.Errorf("when %s as %s: %s is already a param or the item; name the reading something else", r.When, r.WhenAs, r.WhenAs)
	}
	return nil
}

// WhenRead is the verb that gives the reading of the event the routine starts on, for
// trying it without the event; "" if it has none.
func (r *Routine) WhenRead() string { return r.cat.events[r.When].Read }

// checkOn refuses an item routine without both on and item, a filter without on and ids,
// and an entity no adapter returns.
func (r *Routine) checkOn() error {
	filter := r.Place == "filter" || r.Place == "collection"
	coll := r.Place == "collection"
	switch {
	case coll && (r.Item == "" || len(r.add) == 0):
		return fmt.Errorf("a collection needs item, what an item is called in add and remove, and add, the steps that put it on")
	case coll && !strings.Contains(r.ids, ".*."):
		return fmt.Errorf("a collection's ids read every entry of a list: $<name>.<list>.*.<field>")
	case !coll && (len(r.add) > 0 || len(r.remove) > 0):
		return fmt.Errorf("only a collection has add and remove")
	case filter && (r.On == "" || r.ids == ""):
		return fmt.Errorf("a filter needs on, the entity it narrows, and ids, the ids it keeps")
	case filter && !coll && r.Item != "":
		return fmt.Errorf("a filter narrows a list; it isn't pressed on an item, so it has no item")
	case r.Until != "" && r.Item == "":
		return fmt.Errorf("until is for a press on an item: the filter whose items it is done for")
	case !filter && r.ids != "":
		return fmt.Errorf("only a filter has ids")
	case !filter && (r.On == "") != (r.Item == ""):
		return fmt.Errorf("a routine on an item needs both on, the entity, and item, what the item is called")
	case r.Item != "" && r.params.LookupPath(cue.MakePath(cue.Str(r.Item))).Exists():
		return fmt.Errorf("item %s is also a param", r.Item)
	case r.On != "" && !r.cat.Returns(r.On):
		return fmt.Errorf("on %s: no adapter returns %s", r.On, r.On)
	}
	return nil
}

// checkParams refuses a param whose own default breaks its constraint.
func (r *Routine) checkParams() error {
	it, err := r.params.Fields()
	if err != nil {
		return err
	}
	for it.Next() {
		if err := it.Value().Err(); err != nil {
			return fmt.Errorf("routine %s param %s: %s", r.Name, it.Selector(), details(err))
		}
		if err := defaultFits(it.Value()); err != nil {
			return fmt.Errorf("routine %s param %s: %w", r.Name, it.Selector(), err)
		}
	}
	return nil
}

// defaultFits refuses a default outside its param's constraint. In CUE the default of
// `int & >=50 & <=99 | *120` is a disjunct of its own, so 120 would be allowed; a param
// means "this constraint, starting at this value", so the default must meet the rest.
func defaultFits(v cue.Value) error {
	d, ok := v.Default()
	if !ok {
		return nil
	}
	op, args := v.Expr()
	if op != cue.OrOp {
		return nil
	}
	var constraints []cue.Value
	for _, a := range args {
		if !a.IsConcrete() {
			constraints = append(constraints, a)
		}
	}
	if len(constraints) == 0 {
		return nil // a list of choices: the default is one of them
	}
	for _, c := range constraints {
		if c.Unify(d).Validate(cue.Concrete(true)) == nil {
			return nil
		}
	}
	return fmt.Errorf("default %v is outside %v", d, constraints[0])
}

// ParamNames lists the routine's params in source order.
func (r *Routine) ParamNames() []string {
	var names []string
	it, _ := r.params.Fields()
	for it.Next() {
		names = append(names, it.Selector().Unquoted())
	}
	return names
}

// Bytes is the routine as formatted CUE.
func (r *Routine) Bytes() ([]byte, error) {
	return format.Node(r.file)
}

var (
	refRE    = regexp.MustCompile(`^\$([a-z][a-zA-Z0-9]*)((?:\.(?:[a-zA-Z0-9]+|\*))*)$`)
	interpRE = regexp.MustCompile(`\$\{([a-z][a-zA-Z0-9]*)((?:\.[a-zA-Z0-9]+)*)\}`)
)

// refs returns the root names a value reads: "$vol.label" reads vol, as does
// "Free ${vol.label}". Lists and structs are searched too.
func refs(v any) []string {
	switch v := v.(type) {
	case string:
		if m := refRE.FindStringSubmatch(v); m != nil {
			return []string{m[1]}
		}
		var out []string
		for _, m := range interpRE.FindAllStringSubmatch(v, -1) {
			out = append(out, m[1])
		}
		return out
	case []any:
		var out []string
		for _, x := range v {
			out = append(out, refs(x)...)
		}
		return out
	case map[string]any:
		var out []string
		for _, x := range v {
			out = append(out, refs(x)...)
		}
		return out
	}
	return nil
}

// literal reports whether v holds no refs at all, so it can be checked now.
func literal(v any) bool { return len(refs(v)) == 0 }

// Add puts the item on a collection.
func (r *Routine) Add(ctx context.Context, item map[string]any, caller Caller) error {
	if r.Place != "collection" {
		return fmt.Errorf("routine %s is not a collection", r.Name)
	}
	return r.exec(ctx, r.add, map[string]any{r.Item: normalize(item)}, caller, &recording{routine: r.Name, items: map[string]any{}})
}

// Remove takes the item off a collection: its entry is found in what the collection reads,
// by the field its ids come from.
func (r *Routine) Remove(ctx context.Context, item map[string]any, caller Caller) error {
	if r.Place != "collection" || len(r.remove) == 0 {
		return fmt.Errorf("routine %s can't take an item off", r.Name)
	}
	env, err := r.run(ctx, nil, caller)
	if err != nil {
		return err
	}
	list, key, _ := strings.Cut(strings.TrimPrefix(r.ids, "$"), ".*.")
	entries, err := resolve("$"+list, env)
	if err != nil {
		return fmt.Errorf("routine %s: %w", r.Name, err)
	}
	id := fmt.Sprint(item["id"])
	xs, _ := entries.([]any)
	for _, x := range xs {
		e, ok := x.(map[string]any)
		if !ok {
			continue
		}
		if v, err := resolve("$e."+key, map[string]any{"e": e}); err == nil && fmt.Sprint(v) == id {
			return r.exec(ctx, r.remove, map[string]any{r.Item: normalize(item), "entry": e}, caller, &recording{routine: r.Name, items: map[string]any{}})
		}
	}
	return fmt.Errorf("%s is not on %s", id, r.Title)
}

// Placed reports whether the routine has a host's place: not a filter or a collection,
// whose places mean something to the language.
func (r *Routine) Placed() bool {
	return r.Place != "" && r.Place != "filter" && r.Place != "collection"
}

// CanRemove reports whether a collection can take an item off.
func (r *Routine) CanRemove() bool { return r.Place == "collection" && len(r.remove) > 0 }

// Brought are the routines the adapters bring, by "<adapter>/<name>.cue": each loads, like
// any routine, while the adapters it calls are here.
func (c *Catalog) Brought() map[string][]byte { return c.brought }

// oneStart refuses a routine that more than one start would run (when, time.every,
// time.at), and days without a time to run at.
func oneStart(name string, v cue.Value) error {
	words := map[string]string{"when": "when", "every": "time.every", "at": "time.at"}
	var on []string
	for _, k := range []string{"when", "every", "at"} {
		if v.LookupPath(cue.ParsePath("start." + k)).Exists() {
			on = append(on, words[k])
		}
	}
	if len(on) > 1 {
		return fmt.Errorf("routine %s: %s can't both start it", name, strings.Join(on, " and "))
	}
	if v.LookupPath(cue.ParsePath("start.days")).Exists() && !v.LookupPath(cue.ParsePath("start.at")).Exists() {
		return fmt.Errorf("routine %s: days go with a time: time.at 7:30 weekdays", name)
	}
	return nil
}

// every reads a start's "15m", "2h" or "1d"; the schema has checked its form.
func every(s string) time.Duration {
	n, _ := strconv.Atoi(s[:len(s)-1])
	unit := map[byte]time.Duration{'m': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour}[s[len(s)-1]]
	return time.Duration(n) * unit
}

// Steps are the routine's steps in their stored form ({call, with, as}, {if, then, else}…),
// as a reader or the composer shows them; nil if they can't be read.
func (r *Routine) Steps() []any {
	var raw []any
	if r.value.LookupPath(cue.ParsePath("steps")).Decode(&raw) != nil {
		return nil
	}
	return raw
}

// EveryText is how often it starts by itself, as written ("15m"), or "".
func (r *Routine) EveryText() string { return r.every }
