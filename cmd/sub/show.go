package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// show prints what a routine gave: on a terminal, as JSON indented and coloured the way jq
// prints it, or with -table a list of things as a table and a map as a tree; piped or with
// -raw, as compact JSON on one line.
func show(w io.Writer, v any, raw, table bool) {
	if raw || !isTerminal(w) {
		b, _ := json.Marshal(v)
		fmt.Fprintln(w, string(b))
		return
	}
	st := styleFor(w)
	p := printer{w: w, bold: st.Bold, dim: st.Dim, num: "\x1b[36m", yes: st.Green, reset: st.Reset, key: "\x1b[1;34m", str: "\x1b[32m"}
	if st.Reset == "" || os.Getenv("NO_COLOR") != "" {
		p.num, p.key, p.str = "", "", ""
	}
	if table {
		p.value("", v, 0)
		return
	}
	var b strings.Builder
	p.json(&b, v, 0)
	fmt.Fprintln(w, b.String())
}

// json writes v as indented JSON, keys sorted, coloured as jq colours it.
func (p printer) json(b *strings.Builder, v any, depth int) {
	pad := strings.Repeat("  ", depth+1)
	end := strings.Repeat("  ", depth)
	switch v := v.(type) {
	case map[string]any:
		if len(v) == 0 {
			b.WriteString(p.bold + "{}" + p.reset)
			return
		}
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString(p.bold + "{" + p.reset + "\n")
		for i, k := range keys {
			kb, _ := json.Marshal(k)
			b.WriteString(pad + p.key + string(kb) + p.reset + ": ")
			p.json(b, v[k], depth+1)
			if i < len(keys)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString(end + p.bold + "}" + p.reset)
	case []any:
		if len(v) == 0 {
			b.WriteString(p.bold + "[]" + p.reset)
			return
		}
		b.WriteString(p.bold + "[" + p.reset + "\n")
		for i, x := range v {
			b.WriteString(pad)
			p.json(b, x, depth+1)
			if i < len(v)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString(end + p.bold + "]" + p.reset)
	case string:
		sb, _ := json.Marshal(v)
		b.WriteString(p.str + string(sb) + p.reset)
	case nil:
		b.WriteString(p.dim + "null" + p.reset)
	case bool:
		b.WriteString(p.yes + strconv.FormatBool(v) + p.reset)
	default:
		nb, _ := json.Marshal(v)
		b.WriteString(p.num + string(nb) + p.reset)
	}
}

type printer struct {
	w                                    io.Writer
	bold, dim, num, yes, reset, key, str string
}

func (p printer) value(title string, v any, depth int) {
	switch v := v.(type) {
	case map[string]any:
		if len(v) == 1 { // {"networks": [...]}: the list is the answer
			for k, x := range v {
				if l, ok := x.([]any); ok {
					p.value(k, l, depth)
					return
				}
			}
		}
		p.tree(v, depth)
	case []any:
		if rows, ok := objects(v); ok {
			if title != "" {
				fmt.Fprintf(p.w, "%s%s%s %s· %d%s\n", p.bold, title, p.reset, p.dim, len(v), p.reset)
			}
			p.table(rows)
			return
		}
		if title != "" {
			fmt.Fprintf(p.w, "%s%s%s %s· %d%s\n", p.bold, title, p.reset, p.dim, len(v), p.reset)
		}
		for _, x := range v {
			fmt.Fprintf(p.w, "%s• %s\n", strings.Repeat("  ", depth), p.cell(x))
		}
	default:
		fmt.Fprintln(p.w, p.cell(v))
	}
}

// tree is a map as aligned name: value lines, inner maps indented under their name.
func (p printer) tree(m map[string]any, depth int) {
	keys := make([]string, 0, len(m))
	wide := 0
	for k := range m {
		keys = append(keys, k)
		wide = max(wide, len(k))
	}
	sort.Strings(keys)
	pad := strings.Repeat("  ", depth)
	for _, k := range keys {
		switch x := m[k].(type) {
		case map[string]any:
			fmt.Fprintf(p.w, "%s%s%s%s\n", pad, p.bold, k, p.reset)
			p.tree(x, depth+1)
		case []any:
			if rows, ok := objects(x); ok && len(rows) > 0 {
				fmt.Fprintf(p.w, "%s%s%s%s %s· %d%s\n", pad, p.bold, k, p.reset, p.dim, len(x), p.reset)
				p.table(rows)
				continue
			}
			fmt.Fprintf(p.w, "%s%s%-*s%s  %s\n", pad, p.dim, wide, k, p.reset, p.list(x))
		default:
			fmt.Fprintf(p.w, "%s%s%-*s%s  %s\n", pad, p.dim, wide, k, p.reset, p.cell(x))
		}
	}
}

// table draws rows of things with a column per field: names first, numbers right-aligned.
func (p printer) table(rows []map[string]any) {
	cols := columns(rows)
	width := make([]int, len(cols))
	numeric := make([]bool, len(cols))
	cells := make([][]string, len(rows))
	for i, c := range cols {
		width[i] = len(c)
		numeric[i] = true
		for _, r := range rows {
			if x, ok := r[c]; ok && x != nil {
				if !isNum(x) {
					numeric[i] = false
				}
			}
		}
	}
	for j, r := range rows {
		for i, c := range cols {
			s := plain(r[c])
			if utf8.RuneCountInString(s) > 32 {
				s = string([]rune(s)[:31]) + "…"
			}
			cells[j] = append(cells[j], s)
			width[i] = max(width[i], utf8.RuneCountInString(s))
		}
	}
	line := func(get func(i int) (string, string)) {
		var b strings.Builder
		for i := range cols {
			s, colour := get(i)
			gap := strings.Repeat(" ", width[i]-utf8.RuneCountInString(s))
			if i > 0 {
				b.WriteString("  ")
			}
			if numeric[i] {
				b.WriteString(gap + colour + s + p.reset)
			} else {
				b.WriteString(colour + s + p.reset + gap)
			}
		}
		fmt.Fprintln(p.w, strings.TrimRight(b.String(), " "))
	}
	line(func(i int) (string, string) { return cols[i], p.dim })
	for j, r := range rows {
		line(func(i int) (string, string) {
			if isNum(r[cols[i]]) {
				return cells[j][i], p.num
			}
			switch x := r[cols[i]].(type) {
			case bool:
				if x {
					return cells[j][i], p.yes
				}
				return cells[j][i], p.dim
			case nil:
				return cells[j][i], p.dim
			}
			return cells[j][i], ""
		})
	}
}

func (p printer) cell(v any) string {
	if isNum(v) {
		return p.num + plain(v) + p.reset
	}
	switch v.(type) {
	case map[string]any, []any:
		b, _ := json.Marshal(v)
		return string(b)
	}
	return plain(v)
}

func (p printer) list(l []any) string {
	var s []string
	for _, x := range l {
		s = append(s, plain(x))
	}
	return "[" + strings.Join(s, ", ") + "]"
}

func plain(v any) string {
	switch v := v.(type) {
	case nil:
		return "—"
	case string:
		return v
	case bool:
		if v {
			return "yes"
		}
		return "no"
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	if isNum(v) {
		return fmt.Sprint(v)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func isNum(v any) bool {
	switch v.(type) {
	case float64, float32, int, int64, int32, json.Number:
		return true
	}
	return false
}

func objects(l []any) ([]map[string]any, bool) {
	if len(l) == 0 {
		return nil, false
	}
	var out []map[string]any
	for _, x := range l {
		m, ok := x.(map[string]any)
		if !ok {
			return nil, false
		}
		out = append(out, m)
	}
	return out, true
}

// columns are the fields of the rows: what names a thing first, then the rest as they come.
func columns(rows []map[string]any) []string {
	var cols []string
	for _, r := range rows {
		keys := make([]string, 0, len(r))
		for k := range r {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !slices.Contains(cols, k) {
				cols = append(cols, k)
			}
		}
	}
	first := []string{"name", "title", "label", "ssid", "id"}
	sort.SliceStable(cols, func(i, j int) bool {
		a, b := slices.Index(first, cols[i]), slices.Index(first, cols[j])
		if a < 0 {
			a = len(first)
		}
		if b < 0 {
			b = len(first)
		}
		return a < b
	})
	return cols
}
