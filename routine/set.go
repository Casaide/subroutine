package routine

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"
)

// Set is routines loaded together, so one can run another, and stations can be listed.
type Set struct {
	names    map[string]bool
	routines map[string]*Routine
	// absent: routines left out because a verb they need has no adapter here, and why.
	absent map[string]error
	// missing: station buttons left off because they run a routine not loaded here (a
	// person without it). LoadEach shows the station without them; LoadSet refuses.
	missing []error
}

// leftOut is why the routine name was left out for a missing adapter, or nil.
func (s *Set) leftOut(name string) error {
	if s == nil {
		return nil
	}
	return s.absent[name]
}

// LoadSet loads every routine source (file name -> CUE) against the catalog. Each may run
// any routine of the set. A name used twice, or any routine that fails its checks, fails the
// whole set, naming the file.
func (c *Catalog) LoadSet(srcs map[string][]byte) (*Set, error) {
	set, failed := c.LoadEach(srcs)
	if len(failed) > 0 {
		return nil, failed[0]
	}
	if len(set.missing) > 0 {
		return nil, set.missing[0]
	}
	return set, nil
}

// Failure is a routine file that couldn't be loaded, and why.
type Failure struct {
	File string
	Err  error
}

func (f Failure) Error() string {
	if msg := f.Err.Error(); strings.HasPrefix(msg, "line ") {
		return f.File + " " + strings.ReplaceAll(msg, "\nline ", "\n"+f.File+" line ")
	}
	return f.File + ": " + f.Err.Error()
}

func (f Failure) Unwrap() error { return f.Err }

// LoadEach is LoadSet that leaves out what fails instead of failing the set: a file that
// doesn't parse, a name already taken, a routine that fails its checks, and a routine that
// runs one left out. The failures come in file order, those that can't be read first.
func (c *Catalog) LoadEach(srcs map[string][]byte) (*Set, []Failure) {
	var failed []Failure
	files := map[string]*ast.File{}
	names := map[string]bool{}
	for _, file := range sortedKeys(srcs) {
		f, err := parser.ParseFile(file, srcs[file], parser.ParseComments)
		if err != nil {
			failed = append(failed, Failure{file, fmt.Errorf("%s", details(err))})
			continue
		}
		name, err := nameOf(f)
		switch {
		case err != nil:
		case names[name]:
			err = fmt.Errorf("routine %s is defined twice", name)
		case Reserved(name):
			err = fmt.Errorf("a routine can't be called %s: Helm's own pages use /%s", name, name)
		}
		if err != nil {
			failed = append(failed, Failure{file, err})
			continue
		}
		names[name] = true
		files[file] = f
	}
	// Build until nothing more fails: leaving one out can break a routine that runs it.
	absent := map[string]error{}
	for {
		set := &Set{names: maps.Clone(names), routines: map[string]*Routine{}, absent: absent}
		var more []Failure
		for _, file := range sortedKeys(files) {
			r, err := c.build(files[file], set)
			if err != nil {
				more = append(more, Failure{file, err})
				continue
			}
			set.routines[r.Name] = r
		}
		if len(more) == 0 {
			return set, failed
		}
		failed = append(failed, more...)
		for _, f := range more {
			name, _ := nameOf(files[f.File])
			if errors.Is(f.Err, ErrNoAdapter) {
				absent[name] = f.Err
			}
			delete(names, name)
			delete(files, f.File)
		}
	}
}

// Reserved says a name is one of Helm's own paths, so no routine may take it: each routine
// is a page at /{name}.
func Reserved(name string) bool {
	switch name {
	case "api", "stream", "debug", "static", "skin", "events", "act", "ui", "switch", "settings", "accounts", "routines", "reading", "run":
		return true
	}
	return false
}

func nameOf(f *ast.File) (string, error) {
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.Field); ok {
			if id, ok := fd.Label.(*ast.Ident); ok && id.Name == "name" {
				if lit, ok := fd.Value.(*ast.BasicLit); ok {
					return strings.Trim(lit.Value, `"`), nil
				}
			}
		}
	}
	return "", fmt.Errorf("routine has no name")
}

// Get is the routine of that name, or nil.
func (s *Set) Get(name string) *Routine { return s.routines[name] }

// All is every routine, by name.
func (s *Set) All() []*Routine {
	out := make([]*Routine, 0, len(s.routines))
	for _, n := range sortedKeys(s.routines) {
		out = append(out, s.routines[n])
	}
	return out
}

// Stations is the routines placed as stations, in their order, then by name.
func (s *Set) Stations() []*Routine { return s.Placed("station") }

// Placed is the routines with that place, in their order, then by name.
func (s *Set) Placed(place string) []*Routine {
	var out []*Routine
	for _, r := range s.All() {
		if r.Place == place {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b *Routine) int { return a.Order - b.Order })
	return out
}

// Button is a top-level call or run of a routine: one press on the station's bank.
type Button struct {
	ID    string // the step's "as", else "step-N"
	Title string
	Call  string // the verb it calls, or
	Run   string // the routine it opens
	With  map[string]any
	Ask   []string

	Empty   string // what it shows when its result has nothing in it; "" for the plain words
	EmptyGo string // the button (its ID) offered next then
}

// Buttons is the routine's top-level calls and runs, in order.
func (r *Routine) Buttons() []Button {
	var out []Button
	for i, s := range r.steps {
		if s.call == "" && s.run == "" {
			continue
		}
		b := Button{ID: s.as, Title: s.title, Call: s.call, Run: s.run, With: s.with, Ask: s.ask, Empty: s.empty, EmptyGo: s.emptyGo}
		if b.ID == "" {
			b.ID = fmt.Sprintf("step-%d", i+1)
		}
		if b.Title == "" {
			if v, ok := r.cat.Verb(s.call); ok {
				b.Title = v.Title
			} else if sub := r.lib.Get(s.run); sub != nil {
				b.Title = sub.Title
			}
		}
		out = append(out, b)
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

// NameOf is the name a routine's source gives it, without checking the rest.
func NameOf(src []byte) (string, error) {
	f, err := parser.ParseFile("routine.cue", src, parser.ParseComments)
	if err != nil {
		return "", fmt.Errorf("%s", details(err))
	}
	return nameOf(f)
}

// NameIn is the name of the routine in src, read without loading it.
func NameIn(src []byte) (string, error) {
	f, err := parser.ParseFile("", src)
	if err != nil {
		return "", err
	}
	return nameOf(f)
}
