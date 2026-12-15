package routine

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"cuelang.org/go/cue"
)

// ErrNoAdapter is a verb no adapter here offers: misnamed, or its adapter isn't installed
// on this Helm.
var ErrNoAdapter = errors.New("no adapter offers")

// Verb is what the renderer needs to know about one verb.
type Verb struct {
	ID      string
	Title   string
	Tier    string // "read" or "act"
	Result  string // the entity it returns
	Shape   string // how the result is drawn; "" if not said
	Items   string // the result's field holding the list
	Item    string // the param taking an item's id, for verbs offered on items
	On      string // the entity whose items it is offered on; by default the verb's own
	Confirm bool
	Row     bool   // offered on each row of a list, not only on the item's card
	When    string // offered only on items where this template is set
	Role    string // the least role that may call it; "" for anyone
	Browse  bool   // takes from, before and search: a filter (and an old address's letter range)
	Pages   bool   // takes start and limit: a long list comes a page at a time
	Toggles []Toggle
	Choices map[string]string // param -> button label template, "{}" for the value
	Presets []Preset          // one button per preset value
	Fill    map[string]string // param -> template over the item's fields
	Edit    []string          // params a row asks for, filled in with the item's field of that name
	Undo    *Undo             // how to take a press back, from what it returned
	Danger  bool              // takes something away: shown last, apart from the rest
	Wait    bool              // an act that may be kept while its source is away, and sent later
	Words   []string          // what people call it, beyond its title
}

// Undo is the verb that takes a press back, its params filled from the press's result.
type Undo struct {
	Verb string            `json:"verb"`
	Fill map[string]string `json:"fill"`
}

// Preset is one button on an item that sends Param as Value, where When is set.
type Preset struct {
	Param string `json:"param"`
	Value any    `json:"value"`
	Label string `json:"label"`
	When  string `json:"when"`
}

// Toggle is an on/off button on an item: it sends Param as the opposite of the item's Field.
type Toggle struct {
	Param string `json:"param"`
	Field string `json:"field"`
	On    string `json:"on"`
	Off   string `json:"off"`
	When  string `json:"when"` // shown only on items where this template is set
}

// ItemVerb is a verb offered on every item of an entity, and the param the item's id fills.
type ItemVerb struct {
	ID    string
	Param string
}

// Entity says which of an entity's fields go where in a shape.
type Entity struct {
	ID, Label, Sub, Value, Image, State, Text, Group, Done, Dim, Pairs string
	Rows                                                               []Row
	Play                                                               *Play
	Children                                                           *Children
	More                                                               []Children // further lists about an item, folded away: a page's earlier versions
	Fixed                                                              bool       // rows don't open: there is nothing more to an item than its row
	Markdown                                                           bool       // the text is Markdown, shown formatted
	Picture                                                            string     // the item as a picture, large: a photo
	Parent                                                             *Parent
	Words                                                              []string         // what people call one of these
	Fields                                                             map[string]Field // fields typed for checks
}

// Field is one typed field of an entity: what it means, for checks in plain words.
type Field struct {
	Kind    string   `json:"kind"` // percent, number, bytes, bool, state, text or signal (dBm: nearer is stronger)
	Good    string   `json:"good"` // a state's value that means all is well
	Name    string   `json:"name"`
	Unit    string   `json:"unit"`
	Yes     string   `json:"yes"`
	No      string   `json:"no"`
	Words   []string `json:"words"`
	NoWords []string `json:"noWords"`
}

// Parent says where an item sits among its siblings, for previous and next: the field
// holding its parent's id, read by the entity's children verb, when the template is set.
type Parent struct {
	Field string `json:"field"`
	When  string `json:"when"`
}

// Play says where an item's stream and track lists are.
type Play struct {
	Src   string `json:"src"`
	Audio string `json:"audio"`
	Subs  string `json:"subs"`
	// Resume is the field saying how many seconds in the person left off; Length how many
	// minutes it runs.
	Resume string `json:"resume"`
	Length string `json:"length"`
}

// Children is a related list another verb reads with the item's id, shown when When fills.
type Children struct {
	Verb  string `json:"verb"`
	Param string `json:"param"`
	When  string `json:"when"`
	Title string `json:"title"`
}

// Row is a labelled field shown on an entity's card.
type Row struct {
	Label string `json:"label"`
	Field string `json:"field"`
	When  string `json:"when,omitempty"` // shown only when this template has a value
}

// Pick is where a param's choices come from.
type Pick struct {
	From, Name, Value, Label, Live string
	LiveIs                         any
}

// Verb describes the verb id.
func (c *Catalog) Verb(id string) (Verb, bool) {
	v, ok := c.verbs[id]
	if !ok {
		return Verb{}, false
	}
	str := func(f string) string { s, _ := v.LookupPath(cue.ParsePath(f)).String(); return s }
	confirm, _ := v.LookupPath(cue.ParsePath("confirm")).Bool()
	row, _ := v.LookupPath(cue.ParsePath("row")).Bool()
	danger, _ := v.LookupPath(cue.ParsePath("danger")).Bool()
	wait, _ := v.LookupPath(cue.ParsePath("wait")).Bool()
	vb := Verb{ID: id, Title: cmpOr(str("title"), id), Tier: str("tier"), Result: str("result"), Shape: str("shape"),
		Items: str("items"), Item: str("item"), Confirm: confirm, Row: row, When: str("when"), Role: str("role"), On: str("on"), Danger: danger, Wait: wait}
	vb.Browse = hasParam(v, "from") && hasParam(v, "before") && hasParam(v, "search")
	vb.Pages = hasParam(v, "start") && hasParam(v, "limit")
	v.LookupPath(cue.ParsePath("toggles")).Decode(&vb.Toggles)
	v.LookupPath(cue.ParsePath("choices")).Decode(&vb.Choices)
	v.LookupPath(cue.ParsePath("presets")).Decode(&vb.Presets)
	v.LookupPath(cue.ParsePath("fill")).Decode(&vb.Fill)
	v.LookupPath(cue.ParsePath("edit")).Decode(&vb.Edit)
	v.LookupPath(cue.ParsePath("words")).Decode(&vb.Words)
	if u := v.LookupPath(cue.ParsePath("undo")); u.Exists() {
		vb.Undo = &Undo{}
		u.Decode(vb.Undo)
	}
	return vb, true
}

// ItemVerbs lists the verbs offered on items of entity, by id.
func (c *Catalog) ItemVerbs(entity string) []ItemVerb {
	var out []ItemVerb
	for _, id := range c.Verbs() {
		vb, _ := c.Verb(id)
		if vb.On != entity && (vb.On != "" || !strings.HasPrefix(id, entity+".")) {
			continue
		}
		if vb.Item != "" {
			out = append(out, ItemVerb{id, vb.Item})
		}
	}
	return out
}

// Entity describes an entity's fields.
// Returns reports whether an entity is declared, or some verb returns it.
func (c *Catalog) Returns(entity string) bool {
	if _, ok := c.entities[entity]; ok {
		return true
	}
	for _, v := range c.verbs {
		if r, _ := v.LookupPath(cue.ParsePath("result")).String(); r == entity {
			return true
		}
	}
	return false
}

func (c *Catalog) Entity(name string) (Entity, bool) {
	v, ok := c.entities[name]
	if !ok {
		return Entity{}, false
	}
	str := func(f string) string { s, _ := v.LookupPath(cue.ParsePath(f)).String(); return s }
	e := Entity{ID: cmpOr(str("id"), "id"), Label: str("label"), Sub: str("sub"), Value: str("value"), Image: str("image"),
		State: str("state"), Text: str("text"), Group: str("group"), Done: str("done"), Dim: str("dim"), Pairs: str("pairs")}
	v.LookupPath(cue.ParsePath("rows")).Decode(&e.Rows)
	if p := v.LookupPath(cue.ParsePath("play")); p.Exists() {
		e.Play = &Play{}
		p.Decode(e.Play)
	}
	e.Fixed, _ = v.LookupPath(cue.ParsePath("fixed")).Bool()
	e.Markdown, _ = v.LookupPath(cue.ParsePath("markdown")).Bool()
	e.Picture = str("picture")
	if p := v.LookupPath(cue.ParsePath("parent")); p.Exists() {
		e.Parent = &Parent{}
		p.Decode(e.Parent)
	}
	if ch := v.LookupPath(cue.ParsePath("children")); ch.Exists() {
		e.Children = &Children{}
		ch.Decode(e.Children)
	}
	v.LookupPath(cue.ParsePath("more")).Decode(&e.More)
	v.LookupPath(cue.ParsePath("words")).Decode(&e.Words)
	v.LookupPath(cue.ParsePath("fields")).Decode(&e.Fields)
	return e, true
}

// Picks lists every pick source and the params filled from it, so Helm knows which lists
// to read for Facts.
func (c *Catalog) Picks() map[string]Pick {
	out := map[string]Pick{}
	for _, id := range c.Verbs() {
		for _, pk := range picks(c.verbs[id]) {
			out[pk.From] = pk
		}
	}
	return out
}

// Choices turns a source's entries (decoded JSON objects) into choices, by the pick's fields.
func (pk Pick) Choices(entries []map[string]any) []Choice {
	out := []Choice{}
	for _, e := range entries {
		ch := Choice{Value: e[pk.Value], Live: true}
		if l, ok := e[pk.Label].(string); ok {
			ch.Label = l
		}
		switch {
		case pk.Live != "" && pk.LiveIs == nil: // live: "online" means the field is true
			ch.Live = e[pk.Live] == true
		case pk.Live != "":
			ch.Live = normalize(e[pk.Live]) == normalize(pk.LiveIs)
		}
		if !ch.Live {
			ch.Why = "offline"
			if w, ok := e[pk.Live].(string); ok && w != "" {
				ch.Why = w
			}
		}
		out = append(out, ch)
	}
	return out
}

// picks reads a verb's pick declarations, by param.
func picks(v cue.Value) map[string]Pick {
	out := map[string]Pick{}
	it, err := v.LookupPath(cue.ParsePath("pick")).Fields()
	if err != nil {
		return out
	}
	for it.Next() {
		p := it.Value()
		str := func(f string) string { s, _ := p.LookupPath(cue.ParsePath(f)).String(); return s }
		pk := Pick{From: str("from"), Name: str("name"), Value: str("value"), Label: str("label"), Live: str("live")}
		if li := p.LookupPath(cue.ParsePath("liveIs")); li.Exists() {
			if d, ok := li.Default(); ok {
				li = d
			}
			li.Decode(&pk.LiveIs)
		}
		out[it.Selector().Unquoted()] = pk
	}
	return out
}

// hasParam reports whether the verb declares the param, required or optional.
func hasParam(v cue.Value, name string) bool {
	it, err := v.LookupPath(cue.ParsePath("params")).Fields(cue.Optional(true))
	if err != nil {
		return false
	}
	for it.Next() {
		if it.Selector().Unquoted() == name {
			return true
		}
	}
	return false
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Owner is the adapter that offers a verb, and the verb as its manifest names it ("space"
// for nas.space).
type Owner struct {
	Adapter string
	Verb    string
}

// Group is the family a verb is offered under in the composer: the group its adapter puts
// its category in, else its adapter's group, else its own category ("volume").
func (c *Catalog) Group(verb string) string {
	kind, _, _ := strings.Cut(verb, ".")
	if o, ok := c.owners[verb]; ok {
		for _, a := range c.adapters {
			if a.Name != o.Adapter {
				continue
			}
			if g := a.Groups[kind]; g != "" {
				return g
			}
			if a.Group != "" {
				return a.Group
			}
		}
	}
	return kind
}

// Owner says which adapter offers the verb.
func (c *Catalog) Owner(verb string) (Owner, bool) {
	o, ok := c.owners[verb]
	return o, ok
}

// Check checks concrete params against the verb's constraints, picks included.
func (c *Catalog) Check(verb string, params map[string]any) error {
	v, ok := c.verbs[verb]
	if !ok {
		return fmt.Errorf("%w %s", ErrNoAdapter, verb)
	}
	got := v.LookupPath(cue.ParsePath("params")).Unify(c.ctx.Encode(normalize(params)))
	if err := got.Validate(cue.Concrete(true)); err != nil {
		if pe := c.explain(verb, params); pe != nil {
			return pe
		}
		return fmt.Errorf("%s: %s", verb, plainCUE(details(err)))
	}
	return nil
}

// ParamError is a param a verb can't take, said plainly: which, and why.
type ParamError struct {
	Verb, Param string
	Says        string // "is an empty list, and rand.pick needs at least one item"
}

func (e *ParamError) Error() string { return fmt.Sprintf("%s: `%s` %s", e.Verb, e.Param, e.Says) }

// explain finds the first param that is wrong and says why in words: missing, the wrong
// kind, not one of its choices, out of its range, an empty list where one is needed.
func (c *Catalog) explain(verb string, params map[string]any) *ParamError {
	for _, p := range c.Params(verb) {
		given, ok := params[p.Name]
		if !ok {
			if !p.Optional && p.Default == nil {
				return &ParamError{verb, p.Name, fmt.Sprintf("is missing: it takes %s", p.Type)}
			}
			continue
		}
		if pe := c.explainParam(verb, p, given); pe != nil {
			return pe
		}
	}
	return nil
}

// explainParam says why given can't be param p of verb, or nil if it can.
func (c *Catalog) explainParam(verb string, p Param, given any) *ParamError {
	v := c.verbs[verb]
	{
		pv := v.LookupPath(cue.MakePath(cue.Str("params"), cue.Str(p.Name)))
		if !pv.Exists() {
			pv = v.LookupPath(cue.MakePath(cue.Str("params"), cue.Str(p.Name).Optional()))
		}
		err := pv.Unify(c.ctx.Encode(normalize(given))).Validate(cue.Concrete(true))
		if err == nil {
			return nil
		}
		msg := details(err)
		says := ""
		switch l, isList := given.([]any); {
		case isList && len(l) == 0 && strings.Contains(msg, "incompatible list lengths"):
			says = fmt.Sprintf("is an empty list, and %s needs at least one item", verb)
			if verb == "rand.pick" {
				says += ": there is nothing to pick from"
			}
		case len(p.Choices) > 0:
			says = fmt.Sprintf("takes one of %s, not %s", p.Type, sayGiven(given))
		case strings.Contains(msg, "mismatched types"):
			says = fmt.Sprintf("takes %s, not %s", p.Type, sayGiven(given))
		case strings.Contains(msg, "=~") || strings.Contains(msg, "does not match"):
			says = fmt.Sprintf("can't be %s: it takes a %s name (letters, digits and _)", sayGiven(given), p.Name)
		case strings.Contains(msg, "out of bound") && boundWords(msg) != "":
			says = fmt.Sprintf("is %s, out of its range (%s)", sayGiven(given), boundWords(msg))
		default:
			says = fmt.Sprintf("can't be %s: %s", sayGiven(given), plainCUE(msg))
		}
		return &ParamError{verb, p.Name, says}
	}
}

// ExplainParam is explainParam by the param's name.
func (c *Catalog) ExplainParam(verb, name string, given any) *ParamError {
	for _, p := range c.Params(verb) {
		if p.Name == name {
			return c.explainParam(verb, p, given)
		}
	}
	return nil
}

// sayGiven is a given value in a few characters, with what kind it is.
func sayGiven(v any) string {
	switch v := v.(type) {
	case string:
		return fmt.Sprintf("the text %q", v)
	case []any:
		return fmt.Sprintf("a list of %d", len(v))
	case map[string]any:
		return "a map"
	case nil:
		return "nothing"
	}
	return fmt.Sprint(v)
}

var boundRE = regexp.MustCompile(`out of bound ([<>]=?)\s*([-0-9.]+)`)

// boundWords are a range's limits in words: "at most 500", "at least 1".
func boundWords(msg string) string {
	var out []string
	for _, m := range boundRE.FindAllStringSubmatch(msg, -1) {
		switch m[1] {
		case "<=":
			out = append(out, "at most "+m[2])
		case "<":
			out = append(out, "under "+m[2])
		case ">=":
			out = append(out, "at least "+m[2])
		case ">":
			out = append(out, "over "+m[2])
		}
	}
	return strings.Join(out, ", ")
}

var cuePathRE = regexp.MustCompile(`#?[A-Za-z]+(\.("[^"]*"|[A-Za-z_][A-Za-z0-9_]*))+: `)
var cuePosRE = regexp.MustCompile(`\n\s+[^\n]*\.cue:\d+:\d+`)

// plainCUE is a CUE error without its paths and file positions: what is wrong, not where in
// a manifest.
func plainCUE(msg string) string {
	msg = cuePosRE.ReplaceAllString(msg, "")
	msg = cuePathRE.ReplaceAllString(msg, "")
	return strings.TrimSpace(strings.SplitN(msg, "\n", 2)[0])
}

// Adapter is one manifest the catalog was built from.
type Adapter struct {
	Name, Version, Summary string
	Own                    bool              // part of Helm itself, not a source
	Group                  string            // the family its verbs are offered under, or ""
	Groups                 map[string]string // the family by category, where it names one
	Verbs                  []string          // in manifest order
	Accounts               []Account
}

// Account is a source in which a person links their own account.
type Account struct {
	Source  string // the account's key: a provider or plugin name
	Adapter string // the adapter that declares it
	Kind    string // "password"
	Title   string
}

// Accounts are every source a person can link an account in, by source.
func (c *Catalog) Accounts() map[string]Account {
	out := map[string]Account{}
	for _, a := range c.adapters {
		for _, acc := range a.Accounts {
			out[acc.Source] = acc
		}
	}
	return out
}

// Adapters lists the adapters in the order their manifests were given.
func (c *Catalog) Adapters() []Adapter { return c.adapters }

// Param is one param of a verb.
type Param struct {
	Name     string
	Optional bool
	Number   bool   // it takes only numbers: a pad can type it
	Numeric  bool   // it takes numbers, perhaps among other things (a threshold): a pad can type one
	Type     string // what it takes, as CUE says it: string, [...], ">" | "<"
	Choices  []any  // the only values it takes, when they are a few literals
	Default  any    // the value it has when left out, if any
}

// Params lists a verb's params, in the order declared.
func (c *Catalog) Params(verb string) []Param {
	v, ok := c.verbs[verb]
	if !ok {
		return nil
	}
	it, err := v.LookupPath(cue.ParsePath("params")).Fields(cue.Optional(true))
	if err != nil {
		return nil
	}
	var out []Param
	for it.Next() {
		pv := it.Value()
		k := pv.IncompleteKind()
		p := Param{Name: it.Selector().Unquoted(), Optional: it.IsOptional(), Number: k != 0 && k&^cue.NumberKind == 0, Numeric: k&cue.NumberKind != 0}
		p.Type, p.Choices = typeOf(pv)
		if d, ok := pv.Default(); ok && d.IsConcrete() {
			d.Decode(&p.Default)
		}
		out = append(out, p)
	}
	return out
}

// typeOf says what a param takes in a few words, and its choices when it is one of a few
// literals.
func typeOf(v cue.Value) (string, []any) {
	if op, args := v.Expr(); op == cue.OrOp {
		var choices []any
		for _, a := range args {
			var x any
			if !a.IsConcrete() || a.Decode(&x) != nil {
				choices = nil
				break
			}
			choices = append(choices, x)
		}
		if len(choices) > 0 {
			var say []string
			for _, c := range choices {
				say = append(say, fmt.Sprintf("%q", fmt.Sprint(c)))
			}
			if _, isText := choices[0].(string); !isText {
				say = say[:0]
				for _, c := range choices {
					say = append(say, fmt.Sprint(c))
				}
			}
			return strings.Join(say, " | "), choices
		}
	}
	switch k := v.IncompleteKind(); {
	case k == cue.ListKind:
		return "a list", nil
	case k == cue.StringKind:
		return "text", nil
	case k == cue.BoolKind:
		return "true or false", nil
	case k&^cue.NumberKind == 0 && k != 0:
		if k == cue.IntKind {
			return "a whole number", nil
		}
		return "a number", nil
	case k == cue.StructKind:
		return "a map", nil
	}
	return "any value", nil
}

// Choices are the entries Helm last read from a pick source ("device.list"), nil before
// it has read one.
func (c *Catalog) Choices(source string) []Choice { return c.facts.Lists[source] }

// PickOf is where a verb's param takes its choices from, when it is picked.
func (c *Catalog) PickOf(verb, param string) (Pick, bool) {
	v, ok := c.verbs[verb]
	if !ok {
		return Pick{}, false
	}
	pk, ok := picks(v)[param]
	return pk, ok
}
