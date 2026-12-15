package diag

import (
	"fmt"
	"io"
	"strings"
)

// Source is the text a routine was written in, and where each step and field sits in it,
// so a diagnostic can point: an inline program as typed, or a routine as pseudo-code.
type Source struct {
	Name  string           // "inline", "scan.cue"
	Text  string           // one line
	Spans map[string]Range // by step path, and by step path + " " + field
}

// Range is [Start, End) in bytes of Text.
type Range struct{ Start, End int }

// At is where d points: its field if the source knows it, else its step, else nowhere.
func (s Source) At(d Diagnostic) (Range, bool) {
	if r, ok := s.Spans[d.Step+" "+d.Field]; ok && d.Field != "" {
		return r, true
	}
	if r, ok := s.Spans[d.Step+" call"]; ok {
		return r, true
	}
	r, ok := s.Spans[d.Step]
	return r, ok
}

// Style colours the parts of a rendered diagnostic; Plain draws none.
type Style struct{ Err, Warn, Blue, Green, Bold, Dim, Reset string }

var (
	Plain = Style{}
	ANSI  = Style{Err: "\x1b[1;31m", Warn: "\x1b[1;33m", Blue: "\x1b[1;34m", Green: "\x1b[1;32m", Bold: "\x1b[1m", Dim: "\x1b[2m", Reset: "\x1b[0m"}
)

// Render draws each diagnostic as a compiler would:
//
//	error[missing-param]: list.sort needs `field`: which field to sort by
//	 --> inline
//	  |
//	1 | wifi.scan > list.sort in=$networks
//	  |             ^^^^^^^^^ `field` is missing
//	  |
//	  = list.sort takes: in (a list), field (text), desc? (true or false)
//	help: add field=rssi
func Render(w io.Writer, src Source, l List, st Style) {
	for i, d := range l {
		if i > 0 {
			fmt.Fprintln(w)
		}
		col := st.Err
		if d.Severity == Warning {
			col = st.Warn
		}
		fmt.Fprintf(w, "%s%s[%s]%s%s: %s%s\n", col, d.Severity, d.Code, st.Reset, st.Bold, d.Message, st.Reset)
		gutter := " "
		r, ok := src.At(d)
		if src.Name != "" {
			fmt.Fprintf(w, "%s%s-->%s %s\n", gutter, st.Blue, st.Reset, src.Name)
		}
		if ok && src.Text != "" {
			bar := st.Blue + "  |" + st.Reset
			fmt.Fprintln(w, bar)
			fmt.Fprintf(w, "%s1 |%s %s\n", st.Blue, st.Reset, src.Text)
			n := max(1, len([]rune(src.Text[r.Start:min(r.End, len(src.Text))])))
			pad := strings.Repeat(" ", len([]rune(src.Text[:r.Start])))
			label := ""
			if d.Label != "" {
				label = " " + d.Label
			}
			fmt.Fprintf(w, "%s %s%s%s%s%s\n", bar, pad, col, strings.Repeat("^", n), label, st.Reset)
			fmt.Fprintln(w, bar)
		} else if d.Step != "" {
			fmt.Fprintf(w, "%s  = at step %s%s\n", st.Blue, d.Step, st.Reset)
		}
		for _, n := range d.Notes {
			fmt.Fprintf(w, "%s  =%s %snote%s: %s\n", st.Blue, st.Reset, st.Bold, st.Reset, n)
		}
		for i, f := range d.Fixes {
			if i == 3 {
				fmt.Fprintf(w, "%shelp%s: … %d more\n", st.Green, st.Reset, len(d.Fixes)-3)
				break
			}
			fmt.Fprintf(w, "%shelp%s: %s\n", st.Green, st.Reset, f.Say)
		}
	}
	errs := len(l.Errors())
	if errs > 0 {
		fmt.Fprintf(w, "\n%serror%s%s: %d problem%s stop%s it running%s\n", st.Err, st.Reset, st.Bold, errs, plural(errs), map[bool]string{true: "", false: "s"}[errs != 1], st.Reset)
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
