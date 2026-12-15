package compose

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/casaide/subroutine/routine"
)

// Tok is one part of the draft as it reads: a step's category and name, a value, a word
// of flow, a brace, or a gap the cursor can be put in.
type Tok struct {
	Text  string
	Kind  string // "cat", "name", "label", "value", "hole", "word", "brace", "gap"
	Step  string // the step it is part of: a tap picks it
	Field string // for a value or hole: the field a tap opens ("with.id", "if.than")
	Gap   string // for a gap: the cursor it puts
	Here  bool   // the gap the cursor is in
	Hue   string // what it works on: a verb's category, "flow", "my"
}

// Tokens are the draft as one run of parts, the way it reads as pseudo-code, with a gap
// before, between and after the steps of every list, cursor being the one it is in.
func (d Draft) Tokens(cat *routine.Catalog, cursor string) []Tok {
	var out []Tok
	if d.Every != "" {
		out = append(out, Tok{Text: "time.", Kind: "cat", Step: "start", Hue: "time"}, Tok{Text: "every", Kind: "name", Step: "start", Hue: "time"},
			Tok{Text: d.Every, Kind: "value", Step: "start", Field: "every", Hue: "time"})
	}
	out = append(out, d.list(cat, d.Steps, "", cursor)...)
	return out
}

func (d Draft) list(cat *routine.Catalog, steps []any, base, cursor string) []Tok {
	gap := func(i int) Tok {
		g := join(base, strconv.Itoa(i))
		return Tok{Text: "›", Kind: "gap", Gap: g, Here: g == cursor}
	}
	var out []Tok
	for i, s := range steps {
		out = append(out, gap(i))
		m, _ := s.(map[string]any)
		out = append(out, d.step(cat, m, join(base, strconv.Itoa(i)), cursor)...)
	}
	return append(out, gap(len(steps)))
}

func (d Draft) step(cat *routine.Catalog, s Step, path, cursor string) []Tok {
	verb := func(id, hue string) []Tok {
		c, n, _ := strings.Cut(id, ".")
		return []Tok{{Text: c + ".", Kind: "cat", Step: path, Hue: hue}, {Text: n, Kind: "name", Step: path, Hue: hue}}
	}
	val := func(field string, v any) Tok {
		if v == nil {
			return Tok{Text: "‹" + field[strings.LastIndex(field, ".")+1:] + "›", Kind: "hole", Step: path, Field: field}
		}
		return Tok{Text: Say(v), Kind: "value", Step: path, Field: field}
	}
	word := func(w string) Tok { return Tok{Text: w, Kind: "word", Step: path, Hue: "flow"} }
	// arg is a call's argument: named ("list:") before its value, so a value says what it is;
	// a blank names itself (‹title›).
	arg := func(name string, v any) []Tok {
		if v == nil {
			return []Tok{val("with."+name, v)}
		}
		return []Tok{{Text: name + ":", Kind: "label", Step: path, Field: "with." + name}, val("with."+name, v)}
	}
	brace := func(b string) Tok { return Tok{Text: b, Kind: "brace", Step: path, Hue: "flow"} }
	block := func(name string) []Tok {
		inner, _ := s[name].([]any)
		return append(append([]Tok{brace("{")}, d.list(cat, inner, path+"."+name, cursor)...), brace("}"))
	}
	cond := func(field string) []Tok {
		c, _ := s[field].(map[string]any)
		op, _ := c["op"].(string)
		opTok := val(field+".op", c["op"])
		if op != "" {
			opTok.Text = op // an operator reads as itself
		}
		out := []Tok{val(field+".value", c["value"]), opTok}
		if op != "empty" && op != "notEmpty" {
			out = append(out, val(field+".than", c["than"]))
		}
		return out
	}
	named := func(out []Tok) []Tok { // name = …: what the step's answer is called
		as, _ := s["as"].(string)
		if as == "" {
			return out
		}
		return append([]Tok{{Text: as, Kind: "as", Step: path, Field: "as"}, word("=")}, out...)
	}
	switch {
	case s["call"] != nil:
		id, _ := s["call"].(string)
		c, _, _ := strings.Cut(id, ".")
		out := named(verb(id, c))
		with, _ := s["with"].(map[string]any)
		for _, p := range params(cat, id, with) {
			if v, ok := with[p.Name]; ok || !p.Optional {
				out = append(out, arg(p.Name, v)...)
			}
		}
		return out
	case s["run"] != nil:
		id, _ := s["run"].(string)
		out := named(verb("my."+id, "my"))
		with, _ := s["with"].(map[string]any)
		for _, k := range slices.Sorted(keys(with)) {
			out = append(out, arg(k, with[k])...)
		}
		return out
	case s["if"] != nil:
		out := append(verb("flow.if", "flow"), cond("if")...)
		if s["for"] != nil {
			out = append(out, word("for"), val("for", s["for"]))
		}
		if s["once"] != nil {
			out = append(out, word("once"), val("once", s["once"]))
		}
		out = append(out, block("then")...)
		if _, ok := s["else"]; ok {
			out = append(append(out, word("else")), block("else")...)
		}
		return out
	case s["each"] != nil:
		out := append(verb("flow.each", "flow"), val("each", s["each"]), word("as"), val("as", s["as"]))
		if m, ok := s["max"]; ok {
			out = append(out, word("max"), val("max", m))
		}
		return append(out, block("do")...)
	case s["repeat"] != nil:
		return append(append(append(verb("flow.repeat", "flow"), block("repeat")...), word("until")), cond("until")...)
	case s["try"] != nil:
		return append(append(append(verb("flow.try", "flow"), block("try")...), word("catch")), block("catch")...)
	case s["set"] != nil:
		return append(verb("var.set", "flow"), val("set", s["set"]), word("="), val("to", s["to"]))
	case s["stop"] != nil:
		return verb("flow.stop", "flow")
	case s["give"] != nil:
		return append(verb("flow.give", "flow"), val("give", s["give"]))
	}
	return []Tok{{Text: "?", Kind: "word", Step: path}}
}

// params are a verb's params, declared ones in order, then any other given ones.
func params(cat *routine.Catalog, verb string, with map[string]any) []routine.Param {
	out := cat.Params(verb)
	for _, k := range slices.Sorted(keys(with)) {
		if !slices.ContainsFunc(out, func(p routine.Param) bool { return p.Name == k }) {
			out = append(out, routine.Param{Name: k, Optional: true})
		}
	}
	return out
}

func keys(m map[string]any) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// Say is one value as Subroutine's text writes it: a ref or word as it is, text in quotes
// where it would read as something else, a list in [ ], a map in { }.
func Say(v any) string {
	switch v := v.(type) {
	case string:
		if plainWord(v) {
			return v
		}
		return Quote(v)
	case []any:
		out := make([]string, len(v))
		for i, x := range v {
			out[i] = Say(x)
		}
		return "[" + strings.Join(out, ", ") + "]"
	case map[string]any:
		ks := slices.Sorted(keys(v))
		out := make([]string, len(ks))
		for i, k := range ks {
			out[i] = k + ": " + Say(v[k])
		}
		return "{" + strings.Join(out, ", ") + "}"
	case nil:
		return "nothing"
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

// Quote is text in double quotes, escaped as JSON escapes it (but < > & as they are).
func Quote(s string) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

// plainWord: text that reads back as itself unquoted.
func plainWord(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t\n\"'[]{},:›;|=") || strings.HasPrefix(s, "#") {
		return strings.HasPrefix(s, "${") && !strings.ContainsAny(s, " \t\n\"")
	}
	if strings.HasPrefix(s, "$") {
		return true
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return false
	}
	switch s {
	case "true", "false", "nothing", "else", "catch", "until", "once", "for", "as", "max", "takes", ">", "<", ">=", "<=", "==", "!=", "empty", "notEmpty":
		return false
	}
	return true
}
