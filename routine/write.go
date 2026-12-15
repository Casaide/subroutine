package routine

import (
	"fmt"
	"strconv"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"
)

// The phone edits a routine by choosing, and each choice becomes one edit of its syntax
// tree: comments and layout everywhere else stay as they were. An edit that would make
// the routine invalid is refused and changes nothing.

// Set sets the value at path, e.g. "steps.1.do.0.then.0.with.list". A missing last field
// of a struct is added.
func (r *Routine) Set(path string, value any) error {
	return r.edit(func(f *ast.File) error {
		parts := strings.Split(path, ".")
		parent, err := walk(f, parts[:len(parts)-1])
		if err != nil {
			return err
		}
		expr, err := r.syntax(value)
		if err != nil {
			return err
		}
		return setField(parent, parts[len(parts)-1], expr)
	})
}

// SetDefault makes value the default of a routine param, keeping its constraint.
func (r *Routine) SetDefault(param string, value any) error {
	return r.edit(func(f *ast.File) error {
		field, err := walk(f, []string{"params", param})
		if err != nil {
			return err
		}
		fd, ok := field.(*ast.Field)
		if !ok {
			return fmt.Errorf("params.%s is not a field", param)
		}
		lit, err := r.syntax(value)
		if err != nil {
			return err
		}
		if !replaceDefault(fd.Value, lit) {
			fd.Value = &ast.BinaryExpr{X: fd.Value, Op: token.OR, Y: &ast.UnaryExpr{Op: token.MUL, X: lit}}
		}
		return nil
	})
}

// edit applies change to a copy of the syntax tree and keeps the result only if the
// routine it makes loads.
func (r *Routine) edit(change func(*ast.File) error) error {
	b, err := r.Bytes()
	if err != nil {
		return err
	}
	f, err := parser.ParseFile("routine.cue", b, parser.ParseComments)
	if err != nil {
		return err
	}
	if err := change(f); err != nil {
		return err
	}
	if b, err = format.Node(f); err != nil {
		return err
	}
	next, err := r.cat.Load(b)
	if err != nil {
		return err
	}
	*r = *next
	return nil
}

func (r *Routine) syntax(v any) (ast.Expr, error) {
	n := r.cat.ctx.Encode(normalize(v)).Syntax()
	e, ok := n.(ast.Expr)
	if !ok {
		return nil, fmt.Errorf("cannot write %v", v)
	}
	return e, nil
}

// walk follows path from the file: a name picks a struct field, a number a list item.
// It returns the *ast.Field for a name and the item's expression for a number, or the
// file for an empty path.
func walk(f *ast.File, path []string) (ast.Node, error) {
	var at ast.Node = f
	for i, part := range path {
		switch n := value(at).(type) {
		case *ast.ListLit:
			k, err := strconv.Atoi(part)
			if err != nil || k < 0 || k >= len(n.Elts) {
				return nil, fmt.Errorf("%s: no item %s", strings.Join(path[:i+1], "."), part)
			}
			at = n.Elts[k]
		default:
			fd := field(decls(at), part)
			if fd == nil {
				return nil, fmt.Errorf("%s: no field %s", strings.Join(path[:i+1], "."), part)
			}
			at = fd
		}
	}
	return at, nil
}

// value is what a node holds: a field's value, or the node itself.
func value(n ast.Node) ast.Node {
	if fd, ok := n.(*ast.Field); ok {
		return fd.Value
	}
	return n
}

func decls(n ast.Node) []ast.Decl {
	switch n := value(n).(type) {
	case *ast.File:
		return n.Decls
	case *ast.StructLit:
		return n.Elts
	}
	return nil
}

func field(ds []ast.Decl, name string) *ast.Field {
	for _, d := range ds {
		if fd, ok := d.(*ast.Field); ok {
			if l, _, err := ast.LabelName(fd.Label); err == nil && l == name {
				return fd
			}
		}
	}
	return nil
}

// setField sets name in the struct parent holds, adding the field if it is missing.
func setField(parent ast.Node, name string, expr ast.Expr) error {
	if fd := field(decls(parent), name); fd != nil {
		fd.Value = expr
		return nil
	}
	var label ast.Label = ast.NewIdent(name)
	if !ast.IsValidIdent(name) {
		label = ast.NewString(name)
	}
	nf := &ast.Field{Label: label, Value: expr}
	switch n := value(parent).(type) {
	case *ast.File:
		n.Decls = append(n.Decls, nf)
	case *ast.StructLit:
		n.Elts = append(n.Elts, nf)
	default:
		return fmt.Errorf("cannot add %s here", name)
	}
	return nil
}

// replaceDefault swaps the value of the *default in a disjunction.
func replaceDefault(e ast.Expr, lit ast.Expr) bool {
	switch x := e.(type) {
	case *ast.BinaryExpr:
		if x.Op != token.OR {
			return false
		}
		return replaceDefault(x.X, lit) || replaceDefault(x.Y, lit)
	case *ast.UnaryExpr:
		if x.Op == token.MUL {
			x.X = lit
			return true
		}
	case *ast.ParenExpr:
		return replaceDefault(x.X, lit)
	}
	return false
}
