package routine

import (
	"fmt"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/token"
)

// Made is a routine built on the phone, one choice at a time: its title, the entity it is
// on, its steps, and for a filter the ids it keeps.
type Made struct {
	Title string
	On    string
	Steps []Press
	IDs   string
	Until string // a press: the filter whose items it is done for
}

// MakePress writes a press on every item of an entity: the item is named after the entity
// in its steps ("$media.title"). The routine is checked like any other before it is given back.
func (c *Catalog) MakePress(m Made) (*Routine, error) {
	return c.make(m, "press")
}

// MakeRoutine writes a routine reached from Routines: its steps, and no item.
func (c *Catalog) MakeRoutine(m Made) (*Routine, error) {
	m.On = ""
	return c.make(m, "")
}

// MakeFilter writes a filter on an entity: its steps read, and ids says which ids it keeps.
func (c *Catalog) MakeFilter(m Made) (*Routine, error) {
	return c.make(m, "filter")
}

func (c *Catalog) make(m Made, kind string) (*Routine, error) {
	filter := kind == "filter"
	name := Slug(m.Title)
	switch {
	case strings.TrimSpace(m.Title) == "":
		return nil, fmt.Errorf("it needs a name")
	case name == "" || len(name) > 32:
		return nil, fmt.Errorf("%q can't be a name: use letters or digits, at most 32", m.Title)
	case Reserved(name):
		return nil, fmt.Errorf("%q is one of Helm's own pages; call it something else", m.Title)
	case len(m.Steps) == 0:
		return nil, fmt.Errorf("it needs a step")
	}
	steps := &ast.ListLit{}
	for _, p := range m.Steps {
		s := &ast.StructLit{Elts: []ast.Decl{&ast.Field{Label: ast.NewIdent("call"), Value: ast.NewString(p.Verb)}}}
		if len(p.With) > 0 {
			s.Elts = append(s.Elts, &ast.Field{Label: ast.NewIdent("with"), Value: c.encode(p.With)})
		}
		if p.As != "" {
			s.Elts = append(s.Elts, &ast.Field{Label: ast.NewIdent("as"), Value: ast.NewString(p.As)})
		}
		oneLine(s)
		ast.SetRelPos(s, token.Newline)
		steps.Elts = append(steps.Elts, s)
	}
	steps.Rbrack = token.Newline.Pos()
	what := "a press on every " + m.On
	switch kind {
	case "filter":
		what = "a filter on lists of " + m.On
	case "":
		what = "a routine"
	}
	nameField := &ast.Field{Label: ast.NewIdent("name"), Value: ast.NewString(name)}
	ast.AddComment(nameField, &ast.CommentGroup{Doc: true, List: []*ast.Comment{{Text: fmt.Sprintf("// %s: %s, made in Helm.", strings.TrimSpace(m.Title), what)}}})
	decls := []ast.Decl{
		nameField,
		&ast.Field{Label: ast.NewIdent("title"), Value: ast.NewString(strings.TrimSpace(m.Title))},
	}
	switch kind {
	case "filter":
		decls = append(decls, &ast.Field{Label: ast.NewIdent("place"), Value: ast.NewString("filter")},
			&ast.Field{Label: ast.NewIdent("on"), Value: ast.NewString(m.On)})
	case "press":
		decls = append(decls, &ast.Field{Label: ast.NewIdent("on"), Value: ast.NewString(m.On)},
			&ast.Field{Label: ast.NewIdent("item"), Value: ast.NewString(m.On)})
		if m.Until != "" {
			decls = append(decls, &ast.Field{Label: ast.NewIdent("until"), Value: ast.NewString(m.Until)})
		}
	}
	decls = append(decls, &ast.Field{Label: ast.NewIdent("steps"), Value: steps})
	if filter {
		decls = append(decls, &ast.Field{Label: ast.NewIdent("ids"), Value: ast.NewString(m.IDs)})
	}
	b, err := format.Node(&ast.File{Decls: decls})
	if err != nil {
		return nil, err
	}
	return c.Load(b)
}

// Slug is a title as a routine's name: "Add to watch list" is add-to-watch-list.
func Slug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		default:
			dash = true
		}
	}
	s := b.String()
	if s != "" && (s[0] < 'a' || s[0] > 'z') {
		s = "r-" + s
	}
	return s
}
