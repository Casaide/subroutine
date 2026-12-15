package routine

import (
	"fmt"
	"strconv"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"
)

// Press is one press of a chain on the phone: a verb with the values chosen for its
// params, literals or refs to earlier results ("$new.media.0.id"), and the name its
// result goes by.
type Press struct {
	Verb string
	With map[string]any
	As   string
}

// SaveChain turns a press chain into a routine. promote lifts a pressed value into a
// routine param: "1.device": "device" makes press 1's device the param device, with the
// verb's constraint and the pressed value as its default. The routine is checked like
// any other, so a chain that names an unknown device or a value out of range is refused.
func (c *Catalog) SaveChain(name, title string, presses []Press, promote map[string]string) (*Routine, error) {
	for at := range promote {
		idx, _, _ := strings.Cut(at, ".")
		if i, err := strconv.Atoi(idx); err != nil || i < 0 || i >= len(presses) {
			return nil, fmt.Errorf("no press %s to make a param from", idx)
		}
	}
	params := &ast.StructLit{}
	steps := &ast.ListLit{}
	for i, p := range presses {
		with := map[string]any{}
		for k, v := range p.With {
			with[k] = v
		}
		for at, param := range promote {
			idx, field, ok := strings.Cut(at, ".")
			if n, err := strconv.Atoi(idx); !ok || err != nil || n != i {
				continue
			}
			v, ok := with[field]
			if !ok {
				return nil, fmt.Errorf("press %d has no %s to make a param", i, field)
			}
			constraint, err := c.constraint(p.Verb, field)
			if err != nil {
				return nil, err
			}
			params.Elts = append(params.Elts, &ast.Field{
				Label: ast.NewIdent(param),
				Value: &ast.BinaryExpr{X: constraint, Op: token.OR, Y: &ast.UnaryExpr{Op: token.MUL, X: c.encode(v)}},
			})
			with[field] = "$" + param
		}
		s := &ast.StructLit{Elts: []ast.Decl{&ast.Field{Label: ast.NewIdent("call"), Value: ast.NewString(p.Verb)}}}
		if len(with) > 0 {
			s.Elts = append(s.Elts, &ast.Field{Label: ast.NewIdent("with"), Value: c.encode(with)})
		}
		if p.As != "" {
			s.Elts = append(s.Elts, &ast.Field{Label: ast.NewIdent("as"), Value: ast.NewString(p.As)})
		}
		oneLine(s)
		ast.SetRelPos(s, token.Newline)
		steps.Elts = append(steps.Elts, s)
	}
	nameField := &ast.Field{Label: ast.NewIdent("name"), Value: ast.NewString(name)}
	ast.AddComment(nameField, &ast.CommentGroup{Doc: true, List: []*ast.Comment{
		{Text: fmt.Sprintf("// %s: saved from a chain of %d presses.", title, len(presses))},
	}})
	f := &ast.File{Decls: []ast.Decl{
		nameField,
		&ast.Field{Label: ast.NewIdent("title"), Value: ast.NewString(title)},
		&ast.Field{Label: ast.NewIdent("params"), Value: params},
		&ast.Field{Label: ast.NewIdent("steps"), Value: steps},
	}}
	b, err := format.Node(f)
	if err != nil {
		return nil, err
	}
	return c.Load(b)
}

// constraint is a verb param's constraint as it is written in the verb's manifest, so a
// param that takes #Device stays #Device rather than today's list of devices.
func (c *Catalog) constraint(verb, param string) (ast.Expr, error) {
	v, ok := c.declared[verb]
	if !ok {
		return nil, fmt.Errorf("no adapter offers %s", verb)
	}
	p := v.LookupPath(cue.MakePath(cue.Str("params"), cue.Str(param)))
	if !p.Exists() {
		p = v.LookupPath(cue.MakePath(cue.Str("params"), cue.Str(param).Optional()))
	}
	if !p.Exists() {
		return nil, fmt.Errorf("%s has no param %s", verb, param)
	}
	var n ast.Node = p.Source()
	if fd, ok := n.(*ast.Field); ok {
		n = fd.Value
	}
	// A picked param written plainly ("who: string") lifts as its pick source, so the
	// saved routine still only takes what that list offers.
	if pk, ok := picks(v)[param]; ok {
		if pk.Name != "" {
			return ast.NewIdent("#" + pk.Name), nil
		}
		return parser.ParseExpr("constraint", fmt.Sprintf("#Picks[%q]", pk.From))
	}
	if n == nil {
		n = p.Syntax()
	}
	b, err := format.Node(n)
	if err != nil {
		return nil, err
	}
	return parser.ParseExpr("constraint", b)
}

// oneLine lays a step out on one line, as a person would write it.
func oneLine(n ast.Node) {
	ast.Walk(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.StructLit:
			n.Lbrace = token.NoSpace.Pos()
			n.Rbrace = token.NoSpace.Pos()
			for _, e := range n.Elts {
				ast.SetRelPos(e, token.Blank)
			}
		}
		return true
	}, nil)
}

func (c *Catalog) encode(v any) ast.Expr {
	e, _ := c.ctx.Encode(normalize(v)).Syntax().(ast.Expr)
	return e
}
