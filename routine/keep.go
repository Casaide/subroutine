package routine

import (
	"fmt"
	"regexp"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/token"
)

// Keep is a place an adapter can keep a collection in (see #Keep in schema.cue).
type Keep struct {
	ID      string    `json:"-"`
	Adapter string    `json:"-"`
	Title   string    `json:"title"`
	Where   string    `json:"where"`
	Read    KeepStep  `json:"read"`
	IDs     string    `json:"ids"`
	Add     KeepStep  `json:"add"`
	Remove  *KeepStep `json:"remove,omitempty"`
}

// KeepStep is one verb a place runs, its params as templates.
type KeepStep struct {
	Call string         `json:"call"`
	With map[string]any `json:"with,omitempty"`
}

// Keeps lists every place a collection can be kept, in manifest order.
func (c *Catalog) Keeps() []Keep { return c.keeps }

// Keep finds a place by its id.
func (c *Catalog) Keep(id string) (Keep, bool) {
	for _, k := range c.keeps {
		if k.ID == id {
			return k, true
		}
	}
	return Keep{}, false
}

// MakeCollection writes a collection of m.On items, kept in the place keep, for person: its
// steps read the set, add puts an item on and remove takes it off. Cards of m.On then offer
// it as a toggle and lists of them narrow to it. Checked like any routine before it is given.
func (c *Catalog) MakeCollection(m Made, keep, person string) (*Routine, error) {
	title := strings.TrimSpace(m.Title)
	name := Slug(title)
	k, ok := c.Keep(keep)
	switch {
	case title == "":
		return nil, fmt.Errorf("it needs a name")
	case name == "" || len(name) > 32:
		return nil, fmt.Errorf("%q can't be a name: use letters or digits, at most 32", m.Title)
	case Reserved(name):
		return nil, fmt.Errorf("%q is one of Helm's own pages; call it something else", m.Title)
	case m.On == "" || !validName(m.On):
		return nil, fmt.Errorf("say what it holds")
	case !ok:
		return nil, fmt.Errorf("choose where it is kept")
	case strings.TrimSpace(person) == "":
		return nil, fmt.Errorf("a collection is someone's: Helm doesn't know who is asking")
	}
	label := "${" + m.On + ".id}"
	if e, ok := c.Entity(m.On); ok && validName(e.Label) {
		label = "${" + m.On + "." + e.Label + "}"
	}
	where := strings.NewReplacer("${person}", strings.TrimSpace(person), "${title}", title).Replace(k.Where)
	fill := strings.NewReplacer("${where}", where, "${on}", m.On, "${item.label}", label, "$item", "$"+m.On)
	step := func(s KeepStep, as string) ast.Expr {
		st := &ast.StructLit{Elts: []ast.Decl{&ast.Field{Label: ast.NewIdent("call"), Value: ast.NewString(s.Call)}}}
		if len(s.With) > 0 {
			st.Elts = append(st.Elts, &ast.Field{Label: ast.NewIdent("with"), Value: c.encode(filled(s.With, fill))})
		}
		if as != "" {
			st.Elts = append(st.Elts, &ast.Field{Label: ast.NewIdent("as"), Value: ast.NewString(as)})
		}
		oneLine(st)
		ast.SetRelPos(st, token.Newline)
		return &ast.ListLit{Elts: []ast.Expr{st}, Rbrack: token.Newline.Pos()}
	}
	nameField := &ast.Field{Label: ast.NewIdent("name"), Value: ast.NewString(name)}
	ast.AddComment(nameField, &ast.CommentGroup{Doc: true, List: []*ast.Comment{{Text: fmt.Sprintf("// %s: a collection of %s, kept in %s, made in Helm.", title, m.On, strings.ToLower(k.Title[:1])+k.Title[1:])}}})
	decls := []ast.Decl{
		nameField,
		&ast.Field{Label: ast.NewIdent("title"), Value: ast.NewString(title)},
		&ast.Field{Label: ast.NewIdent("place"), Value: ast.NewString("collection")},
		&ast.Field{Label: ast.NewIdent("on"), Value: ast.NewString(m.On)},
		&ast.Field{Label: ast.NewIdent("item"), Value: ast.NewString(m.On)},
		&ast.Field{Label: ast.NewIdent("steps"), Value: step(k.Read, "kept")},
		&ast.Field{Label: ast.NewIdent("ids"), Value: ast.NewString("$kept." + fill.Replace(k.IDs))},
		&ast.Field{Label: ast.NewIdent("add"), Value: step(k.Add, "")},
	}
	if k.Remove != nil {
		decls = append(decls, &ast.Field{Label: ast.NewIdent("remove"), Value: step(*k.Remove, "")})
	}
	b, err := format.Node(&ast.File{Decls: decls})
	if err != nil {
		return nil, err
	}
	return c.Load(b)
}

// filled is v with every string in it, keys too, put through r.
func filled(v any, r *strings.Replacer) any {
	switch x := v.(type) {
	case string:
		return r.Replace(x)
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, y := range x {
			out[r.Replace(k)] = filled(y, r)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, y := range x {
			out[i] = filled(y, r)
		}
		return out
	}
	return v
}

var nameRE = regexp.MustCompile(`^[a-z][a-zA-Z0-9]{0,31}$`)

// validName is a #Name: an entity, a param or a field.
func validName(s string) bool { return nameRE.MatchString(s) }
