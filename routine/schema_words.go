package routine

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	cueerrors "cuelang.org/go/cue/errors"
)

// schemaError is why a routine breaks the schema, in words: where in its own file, what is
// wrong and how to write it instead. One line per problem.
type schemaError struct{ lines []string }

func (e *schemaError) Error() string { return strings.Join(e.lines, "\n") }

var outOfBoundRE = regexp.MustCompile(`invalid value "((?:[^"\\]|\\.)*)" \(out of bound =~"([^"]*)"\)`)

// sayingSchema turns the schema's complaints about f (as v) into a schemaError.
func sayingSchema(err error, f *ast.File, v cue.Value) error {
	var lines []string
	seen := map[string]bool{}
	for _, e := range cueerrors.Errors(err) {
		l := sayOne(e, f, v)
		if !seen[l] {
			seen[l] = true
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return fmt.Errorf("routine: %s", details(err))
	}
	return &schemaError{lines}
}

func sayOne(e cueerrors.Error, f *ast.File, v cue.Value) string {
	path := e.Path()
	if len(path) > 0 && strings.HasPrefix(path[0], "#") {
		path = path[1:]
	}
	where := "line ?"
	for _, p := range cueerrors.Positions(e) {
		if p.Filename() == f.Filename {
			where = "line " + strconv.Itoa(p.Line())
			break
		}
	}
	what := whereIn(path, v)
	field := ""
	if len(path) > 0 {
		field = path[len(path)-1]
	}
	if m := outOfBoundRE.FindStringSubmatch(e.Error()); m != nil {
		given, _ := strconv.Unquote(`"` + m[1] + `"`)
		switch m[2] {
		case `^[a-z][a-zA-Z0-9]{0,31}$`:
			return fmt.Sprintf("%s: %s is named %q, but a step's name starts with a small letter and has only letters and digits: write %s: %q", where, what, given, field, camel(given))
		case `^[a-z][a-z0-9-]{0,31}$`:
			return fmt.Sprintf("%s: %s is named %q, but a routine's name has only small letters, digits and dashes: write %s: %q", where, what, given, field, kebab(given))
		}
	}
	msg := plainCUE(e.Error())
	if field != "" {
		msg = field + ": " + msg
	}
	return fmt.Sprintf("%s: %s: %s", where, what, msg)
}

// whereIn names the part of the routine at path: "the routine", "step 2 (Today)".
func whereIn(path []string, v cue.Value) string {
	if len(path) >= 2 && path[0] == "steps" {
		if n, err := strconv.Atoi(path[1]); err == nil {
			s := fmt.Sprintf("step %d", n+1)
			if t, err := v.LookupPath(cue.MakePath(cue.Str("steps"), cue.Index(n), cue.Str("title"))).String(); err == nil && t != "" {
				s += " (" + t + ")"
			}
			return s
		}
	}
	if len(path) >= 2 {
		return strings.Join(path[:len(path)-1], ".")
	}
	return "the routine"
}

// camel is s as a step's name: "watch-list" -> "watchList".
func camel(s string) string {
	words := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var b strings.Builder
	for i, w := range words {
		w = strings.ToLower(w)
		if i > 0 {
			w = strings.ToUpper(w[:1]) + w[1:]
		}
		b.WriteString(w)
	}
	out := strings.TrimLeftFunc(b.String(), unicode.IsDigit)
	if out == "" {
		return "step"
	}
	return out
}

// kebab is s as a routine's name: "My Cal" -> "my-cal".
func kebab(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !(r >= 'a' && r <= 'z') && !unicode.IsDigit(r) })
	out := strings.TrimLeftFunc(strings.Join(words, "-"), unicode.IsDigit)
	if out == "" {
		return "routine"
	}
	return out
}
