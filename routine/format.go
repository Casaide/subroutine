package routine

import (
	"slices"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/parser"
)

// topOrder and stepOrder are the order Format puts fields in: what a routine is first,
// then how it starts and what it takes, then its steps; a step's kind first, then what it
// reads, then what it names, then its inner steps.
var (
	topOrder  = []string{"name", "title", "place", "order", "role", "on", "item", "until", "ids", "start", "params", "add", "remove", "steps"}
	stepOrder = []string{"title", "call", "run", "set", "to", "each", "if", "once", "with", "ask", "as", "max", "then", "else", "do", "repeat", "until", "try", "catch", "stop", "give", "empty"}
	inner     = map[string]bool{"steps": true, "add": true, "remove": true, "then": true, "else": true, "do": true, "repeat": true, "try": true, "catch": true}
)

// Format writes a routine (or a manifest) one way: its fields and each step's in a set
// order, laid out as cue fmt does. Comments move with their fields.
func Format(src []byte) ([]byte, error) {
	f, err := parser.ParseFile("routine.cue", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	if isRoutine(f.Decls) {
		f.Decls = order(f.Decls, topOrder)
	}
	ast.Walk(f, func(n ast.Node) bool {
		fd, ok := n.(*ast.Field)
		if !ok || !inner[label(fd)] {
			return true
		}
		if l, ok := fd.Value.(*ast.ListLit); ok {
			for _, e := range l.Elts {
				if s, ok := e.(*ast.StructLit); ok {
					s.Elts = order(s.Elts, stepOrder)
				}
			}
		}
		return true
	}, nil)
	return format.Node(f, format.Simplify())
}

// isRoutine reports whether a file's fields are a routine's: it has steps.
func isRoutine(decls []ast.Decl) bool {
	return slices.ContainsFunc(decls, func(d ast.Decl) bool {
		fd, ok := d.(*ast.Field)
		return ok && label(fd) == "steps"
	})
}

// order sorts fields by where their label stands in want; others keep their place after.
func order(decls []ast.Decl, want []string) []ast.Decl {
	rank := func(d ast.Decl) int {
		if fd, ok := d.(*ast.Field); ok {
			if i := slices.Index(want, label(fd)); i >= 0 {
				return i
			}
		}
		return len(want)
	}
	out := slices.Clone(decls)
	slices.SortStableFunc(out, func(a, b ast.Decl) int { return rank(a) - rank(b) })
	return out
}

func label(fd *ast.Field) string {
	name, _, _ := ast.LabelName(fd.Label)
	return name
}
