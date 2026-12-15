package syntax

import (
	"strconv"
	"strings"
)

// Colours are what Highlight puts before each kind of part (and Reset after it). The
// zero value leaves a line as it is.
type Colours struct {
	Verb  string // a plugin's verb: volume.clean
	Own   string // the person's own routine: my.nearly-full
	Flow  string // the language's own words: title, takes, flow.each, as
	Name  string // a name being given: full = …, takes over, as disk
	Ref   string // a name being read: $disk.id
	Label string // a param: id:
	Str   string // "text"
	Lit   string // numbers, true, false
	Punct string // › = { } [ ] ,
	Reset string
}

var words = map[string]bool{"title": true, "takes": true, "as": true, "else": true, "on": true, "item": true}

// Highlight colours one line of the syntax, part by part, leaving the text itself alone.
func Highlight(line string, c Colours) string {
	if c == (Colours{}) {
		return line
	}
	toks := lex(line)
	var b strings.Builder
	at := 0
	paint := func(t tok, col string) {
		b.WriteString(line[at:t.start])
		b.WriteString(col + line[t.start:t.end] + c.Reset)
		at = t.end
	}
	for i, t := range toks {
		prev := func(k int) string {
			if i-k < 0 {
				return ""
			}
			return toks[i-k].s
		}
		switch t.kind {
		case "sep", "=", "{", "}", "[", "]", ",":
			paint(t, c.Punct)
		case "str":
			paint(t, c.Str)
		case "label":
			paint(t, c.Label)
		default:
			w := t.s
			_, num := strconv.ParseFloat(w, 64)
			switch {
			case strings.HasPrefix(w, "$"):
				paint(t, c.Ref)
			case words[w] || strings.HasPrefix(w, "flow."):
				paint(t, c.Flow)
			case strings.HasPrefix(w, "my."):
				paint(t, c.Own)
			case i+1 < len(toks) && toks[i+1].kind == "=", prev(1) == "takes", prev(1) == "as":
				paint(t, c.Name)
			case num == nil, w == "true", w == "false":
				paint(t, c.Lit)
			case strings.Contains(w, "."):
				paint(t, c.Verb)
			}
		}
	}
	b.WriteString(line[at:])
	return b.String()
}
