package syntax

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/casaide/subroutine/compose"
	"github.com/casaide/subroutine/diag"
	"github.com/casaide/subroutine/routine"
)

// Parse reads Subroutine text into a draft, with where each step and field was written.
// Steps go in as their composer keys would: a list param left out is fed from the step
// before, naming that step if it has no name yet. What can't be read is said as diagnostics
// (code syntax), pointing at the place.
func Parse(cat *routine.Catalog, text string) (compose.Draft, diag.Source, diag.List) {
	p := &parser{cat: cat, toks: lex(text), src: diag.Source{Text: text, Spans: map[string]diag.Range{}}}
	p.d.Title = ""
	p.stmts("", true)
	if p.i < len(p.toks) && len(p.errs) == 0 {
		t := p.toks[p.i]
		p.fail(t, "`%s` doesn't belong here", t.s)
	}
	return p.d, p.src, p.errs
}

type tok struct {
	kind  string // word, label, str, sep, [, ], {, }, ",", "="
	s     string
	start int
	end   int
}

func lex(text string) []tok {
	var out []tok
	i := 0
	for i < len(text) {
		r, n := utf8.DecodeRuneInString(text[i:])
		switch {
		case r == ' ' || r == '\t' || r == '\r':
			i += n
		case r == '\n' || r == ';' || r == '›':
			out = append(out, tok{"sep", string(r), i, i + n})
			i += n
		case strings.ContainsRune("[]{},", r):
			out = append(out, tok{string(r), string(r), i, i + n})
			i += n
		case r == '"':
			j := i + 1
			for j < len(text) && text[j] != '"' {
				if text[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(text))
			s, err := strconv.Unquote(text[i:j])
			if err != nil {
				s = strings.Trim(text[i:j], `"`)
			}
			out = append(out, tok{"str", s, i, j})
			i = j
		default:
			j := i
			for j < len(text) {
				c := text[j]
				if c == '$' && j+1 < len(text) && text[j+1] == '{' { // ${film.name}: one word
					k := strings.IndexByte(text[j:], '}')
					if k < 0 {
						j = len(text)
						break
					}
					j += k + 1
					continue
				}
				if strings.ContainsRune(" \t\r\n;[]{},\"", rune(c)) || strings.HasPrefix(text[j:], "›") {
					break
				}
				j++
			}
			w := text[i:j]
			if m := namedRE.FindStringSubmatch(w); m != nil { // name=value: a label, then the value
				k := i + len(m[1]) + 1
				out = append(out, tok{"label", m[1], i, k})
				i = k
				continue
			}
			switch {
			case w == "=":
				out = append(out, tok{"=", w, i, j})
			case len(w) > 1 && strings.HasSuffix(w, ":") && !strings.HasPrefix(w, "$"):
				out = append(out, tok{"label", strings.TrimSuffix(w, ":"), i, j})
			default:
				out = append(out, tok{"word", w, i, j})
			}
			i = j
		}
	}
	return out
}

// atRE is a time of day as time.at takes it, and daysRE the days it may follow with; the
// same forms the routine schema allows.
var (
	atRE   = regexp.MustCompile(`^([01]?[0-9]|2[0-3]):[0-5][0-9]$`)
	daysRE = regexp.MustCompile(`^(weekdays|weekends|(mon|tue|wed|thu|fri|sat|sun)(,(mon|tue|wed|thu|fri|sat|sun))*)$`)
	dayRE  = regexp.MustCompile(`^(weekdays|weekends|mon|tue|wed|thu|fri|sat|sun)$`)
)

// namedRE is name=value written as one word, as in `sub run 'list.sort field=rssi'`; not
// == or a comparison.
var namedRE = regexp.MustCompile(`^([a-zA-Z_][a-zA-Z0-9_]*)=([^=]|$)`)

type parser struct {
	cat  *routine.Catalog
	toks []tok
	i    int
	d    compose.Draft
	src  diag.Source
	errs diag.List
}

func (p *parser) peek() (tok, bool) {
	if p.i < len(p.toks) {
		return p.toks[p.i], true
	}
	return tok{}, false
}

func (p *parser) next() (tok, bool) {
	t, ok := p.peek()
	if ok {
		p.i++
	}
	return t, ok
}

func (p *parser) fail(t tok, format string, a ...any) {
	n := fmt.Sprint(len(p.errs))
	p.src.Spans["syntax "+n] = diag.Range{Start: t.start, End: max(t.end, t.start+1)} // step+" "+field, as Render looks it up
	p.errs = append(p.errs, diag.Diagnostic{Severity: diag.Error, Code: "syntax", Step: "syntax", Field: n, Message: fmt.Sprintf(format, a...)})
	p.i = len(p.toks) // one syntax error at a time: what follows would only say it again
}

// isSep: a step ends at a separator; > and | count as one between steps.
func isSep(t tok) bool {
	return t.kind == "sep" || t.kind == "word" && (t.s == ">" || t.s == "|")
}

// stmts reads steps into the list at base ("" is the top) until } or the end.
func (p *parser) stmts(base string, top bool) {
	n := 0
	for {
		for {
			t, ok := p.peek()
			if !ok || !isSep(t) {
				break
			}
			p.i++
		}
		t, ok := p.peek()
		if !ok || t.kind == "}" {
			return
		}
		path := strconv.Itoa(n)
		if base != "" {
			path = base + "." + path
		}
		if top && p.header(t) {
			continue
		}
		if !p.stmt(path) {
			return
		}
		n++
		t, ok = p.peek()
		if ok && !isSep(t) && t.kind != "}" {
			p.fail(t, "`%s` doesn't belong here: steps are joined by ›", t.s)
			return
		}
	}
}

// header reads the draft's title, start or what it is pressed on.
func (p *parser) header(t tok) bool {
	switch t.s {
	case "title":
		if len(p.d.Steps) > 0 || t.kind != "word" {
			return false
		}
		p.i++
		v, ok := p.next()
		if !ok || v.kind != "str" && v.kind != "word" {
			p.fail(t, "title takes text, in quotes")
			return true
		}
		p.d.Title = v.s
		return true
	case "time.every", "every":
		if len(p.d.Steps) > 0 {
			return false
		}
		p.i++
		v, ok := p.next()
		if !ok || v.kind != "word" {
			p.fail(t, "time.every takes how often, e.g. 15m")
			return true
		}
		p.d.Every = v.s
		return true
	case "time.at":
		if len(p.d.Steps) > 0 {
			return false
		}
		p.i++
		v, ok := p.next()
		if !ok || v.kind != "word" || !atRE.MatchString(v.s) {
			p.fail(t, "time.at takes a time of day, e.g. 7:30")
			return true
		}
		p.d.At, p.d.Days = v.s, ""
		// the days follow as words: weekdays, weekends, or day names (time.at 9:00 sat sun)
		var days []string
		for {
			n, ok := p.peek()
			if !ok || n.kind != "word" || !dayRE.MatchString(n.s) {
				break
			}
			p.i++
			days = append(days, n.s)
		}
		p.d.Days = strings.Join(days, ",")
		if p.d.Days != "" && !daysRE.MatchString(p.d.Days) {
			p.fail(t, "time.at takes weekdays, weekends, or day names: time.at 9:00 sat sun")
		}
		return true
	case "when":
		if len(p.d.Steps) > 0 {
			return false
		}
		p.i++
		ev, ok := p.next()
		if !ok || ev.kind != "word" {
			p.fail(t, "when takes the event it runs on: when sensors.light as reading")
			return true
		}
		p.d.When, p.d.As = ev.s, ""
		if a, ok := p.peek(); ok && a.s == "as" {
			p.i++
			n, ok := p.next()
			if !ok || n.kind != "word" {
				p.fail(a, "as takes what the event's reading is called: when sensors.light as reading")
				return true
			}
			p.d.As = n.s
		}
		return true
	case "takes":
		if len(p.d.Steps) > 0 {
			return false
		}
		p.i++
		for {
			n, ok := p.peek()
			if !ok || n.kind != "word" {
				break
			}
			p.i++
			p.d.Params = append(p.d.Params, n.s)
			if c, ok := p.peek(); ok && c.kind == "," {
				p.i++
			}
		}
		return true
	case "on":
		if len(p.d.Steps) > 0 {
			return false
		}
		p.i++
		ent, ok1 := p.next()
		as, ok2 := p.next()
		item, ok3 := p.next()
		if !ok1 || !ok2 || !ok3 || as.s != "as" {
			p.fail(t, "on takes what it is pressed on and its name: on media as film")
			return true
		}
		p.d.On, p.d.Item = ent.s, item.s
		return true
	}
	return false
}

// put puts a step in at path and remembers where it was written.
func (p *parser) put(path string, s compose.Step, start int) {
	p.d, _ = p.d.Insert(path, s)
	p.src.Spans[path] = diag.Range{Start: start, End: p.lastEnd()}
}

func (p *parser) lastEnd() int {
	if p.i == 0 {
		return 0
	}
	return p.toks[p.i-1].end
}

// stmt reads one step at path; false when it couldn't.
func (p *parser) stmt(path string) bool {
	t, _ := p.next()
	start := t.start
	switch t.s {
	case "flow.stop", "stop":
		p.put(path, compose.Step{"stop": true}, start)
		return true
	case "flow.give", "give":
		v, ok := p.value()
		if !ok {
			p.fail(t, "flow.give takes the value it gives")
			return false
		}
		p.put(path, compose.Step{"give": v}, start)
		return true
	case "var.set", "set":
		name, ok := p.next()
		eq, ok2 := p.next()
		if !ok || !ok2 || name.kind != "word" || eq.kind != "=" {
			p.fail(t, "var.set takes a name and a value: var.set count = 0")
			return false
		}
		v, ok := p.value()
		if !ok {
			p.fail(eq, "var.set needs a value after =")
			return false
		}
		p.put(path, compose.Step{"set": name.s, "to": v}, start)
		return true
	case "flow.if", "if":
		var c map[string]any
		ok := true
		if nt, has := p.peek(); has && (nt.s == "notEmpty" || nt.s == "empty") { // the step before's list
			p.i++
			v, fed := p.fedList(path)
			if !fed {
				p.fail(t, "flow.if %s tests the list the step before gives, and there is none", nt.s)
				return false
			}
			c = map[string]any{"value": v, "op": nt.s}
		} else {
			c, ok = p.cond(t)
		}
		if !ok {
			return false
		}
		s := compose.Step{"if": c, "then": []any{}}
		if nt, ok := p.peek(); ok && nt.s == "for" {
			p.i++
			if w, ok := p.peek(); ok && w.kind == "word" && forTime.MatchString(w.s) {
				p.i++
				s["for"] = w.s
			} else if v, ok := p.value(); ok && isWhole(v) {
				s["for"] = v
			} else {
				p.fail(nt, "for takes how many runs in a row or how long: for 2, for 2s")
				return false
			}
		}
		if nt, ok := p.peek(); ok && nt.s == "once" {
			p.i++
			if n, ok := p.peek(); ok && (n.kind == "{" || n.s == "for") {
				s["once"] = true // once for this if
				if op := c["op"]; op == "empty" || op == "notEmpty" {
					s["once"] = c["value"] // once for the list it tests
				}
				goto onced
			}
			v, ok := p.value()
			if !ok {
				p.fail(nt, "once takes what it is once for: once $car.items")
				return false
			}
			s["once"] = v
		}
	onced:
		p.put(path, s, start)
		if !p.block(path+".then", t) {
			return false
		}
		if nt, ok := p.peek(); ok && nt.s == "else" {
			p.i++
			if !p.blockInto(path, "else", nt) {
				return false
			}
		}
		p.src.Spans[path] = diag.Range{Start: start, End: p.lastEnd()}
		return true
	case "flow.each", "each":
		var v any
		ok := true
		if nt, has := p.peek(); has && nt.s == "as" { // fed the list of the step before
			v, ok = p.fedList(path)
		} else {
			v, ok = p.value()
		}
		as, ok2 := p.next()
		name, ok3 := p.next()
		if !ok || !ok2 || !ok3 || as.s != "as" {
			p.fail(t, "flow.each takes a list and a name for each item: flow.each $around.devices as device { … }")
			return false
		}
		s := compose.Step{"each": v, "as": name.s, "do": []any{}}
		if nt, ok := p.peek(); ok && nt.s == "max" {
			p.i++
			m, ok := p.value()
			if !ok {
				p.fail(nt, "max takes a number")
				return false
			}
			s["max"] = m
		}
		p.put(path, s, start)
		if !p.block(path+".do", t) {
			return false
		}
		p.src.Spans[path] = diag.Range{Start: start, End: p.lastEnd()}
		return true
	case "flow.repeat", "repeat":
		p.put(path, compose.Step{"repeat": []any{}}, start)
		if !p.block(path+".repeat", t) {
			return false
		}
		u, ok := p.next()
		if !ok || u.s != "until" {
			p.fail(t, "flow.repeat { … } needs until and a condition after it")
			return false
		}
		c, ok := p.cond(u)
		if !ok {
			return false
		}
		p.d, _ = p.d.Set(path, "until", c)
		p.src.Spans[path] = diag.Range{Start: start, End: p.lastEnd()}
		return true
	case "flow.try", "try":
		p.put(path, compose.Step{"try": []any{}}, start)
		if !p.block(path+".try", t) {
			return false
		}
		c, ok := p.next()
		if !ok || c.s != "catch" {
			p.fail(t, "flow.try { … } needs catch { … } after it")
			return false
		}
		if !p.blockInto(path, "catch", c) {
			return false
		}
		p.src.Spans[path] = diag.Range{Start: start, End: p.lastEnd()}
		return true
	}
	// [name =] verb args
	name := ""
	if nt, ok := p.peek(); ok && nt.kind == "=" && t.kind == "word" {
		p.i++
		name = t.s
		if t, ok = p.next(); !ok {
			p.fail(nt, "a name = needs a verb after it")
			return false
		}
	}
	if t.kind != "word" || !strings.Contains(t.s, ".") {
		p.fail(t, "`%s` isn't a step: a step is a verb like wifi.scan, or a flow like flow.if", t.s)
		return false
	}
	s := compose.Step{}
	if r, ok := strings.CutPrefix(t.s, "my."); ok {
		s["run"] = r
	} else {
		s["call"] = t.s
	}
	if name != "" {
		s["as"] = name
	}
	callAt := diag.Range{Start: t.start, End: t.end}
	with := map[string]any{}
	var positional []any
	for {
		a, ok := p.peek()
		if !ok || isSep(a) || a.kind == "}" {
			break
		}
		if a.kind == "label" {
			p.i++
			v, ok := p.value()
			if !ok {
				p.fail(a, "%s: needs a value after it", a.s)
				return false
			}
			with[a.s] = v
			p.src.Spans[path+" with."+a.s] = diag.Range{Start: a.start, End: p.lastEnd()}
			continue
		}
		at := a.start
		v, ok := p.value()
		if !ok {
			p.fail(a, "`%s` isn't a value", a.s)
			return false
		}
		positional = append(positional, v)
		p.src.Spans[path+" pos."+strconv.Itoa(len(positional)-1)] = diag.Range{Start: at, End: p.lastEnd()}
	}
	verb, _ := s["call"].(string)
	if len(positional) == 0 || !isListy(positional[0]) { // a list written first is the list it takes
		p.feed(path, verb, with)
	}
	if len(positional) > 0 { // values without labels fill the params left, in their order
		k := 0
		for _, prm := range p.cat.Params(verb) {
			if _, given := with[prm.Name]; given || k >= len(positional) {
				continue
			}
			with[prm.Name] = positional[k]
			p.src.Spans[path+" with."+prm.Name] = p.src.Spans[path+" pos."+strconv.Itoa(k)]
			k++
		}
		if k < len(positional) {
			r := p.src.Spans[path+" pos."+strconv.Itoa(k)]
			p.fail(tok{start: r.Start, end: r.End, s: Value(positional[k])}, "%s takes no more values: write them as label: value", verb)
			return false
		}
	}
	if len(with) > 0 {
		s["with"] = with
	}
	p.put(path, s, callAt.Start)
	p.src.Spans[path+" call"] = callAt
	return true
}

// feed fills a required list param left out from the step before, as the composer's key
// would, naming that step if it has no name yet.
func (p *parser) feed(path, verb string, with map[string]any) {
	missing, wantsMap := false, ""
	for _, prm := range p.cat.Params(verb) {
		if _, given := with[prm.Name]; !given && !prm.Optional {
			switch prm.Type {
			case "a list":
				missing = true
			case "a map":
				if wantsMap == "" {
					wantsMap = prm.Name
				}
			}
		}
	}
	if !missing && wantsMap == "" {
		return
	}
	parts := strings.Split(path, ".")
	n, _ := strconv.Atoi(parts[len(parts)-1])
	if n == 0 {
		return
	}
	before := strings.Join(append(parts[:len(parts)-1:len(parts)-1], strconv.Itoa(n-1)), ".")
	prev := p.d.Step(before)
	if prev == nil || prev["call"] == nil && prev["run"] == nil {
		return
	}
	if _, named := prev["as"]; !named {
		id, _ := prev["call"].(string)
		_, fn, _ := strings.Cut(id, ".")
		if fn == "" {
			fn, _ = prev["run"].(string)
		}
		p.d, _ = p.d.Set(before, "as", strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, fn)+strconv.Itoa(n))
	}
	if !missing { // a map: the answer of the step before, or the one value Helm's own parts give
		as, _ := p.d.Step(before)["as"].(string)
		ref := "$" + as
		if call, _ := p.d.Step(before)["call"].(string); givesValue(p.cat, call) {
			ref += ".value"
		}
		with[wantsMap] = ref
		return
	}
	for _, k := range p.d.Fits(p.cat, path, func(string) bool { return true }, nil) {
		if k.ID != verb || k.Step == nil {
			continue
		}
		kw, _ := k.Step["with"].(map[string]any)
		filled := false
		for f, v := range kw {
			if _, given := with[f]; !given {
				with[f], filled = v, true
			}
		}
		if filled {
			return
		}
	}
	// No key fits (list.get after list.sort, say): the list the step before gives, by its
	// verb's items field.
	if call, _ := p.d.Step(before)["call"].(string); call != "" {
		if vb, ok := p.cat.Verb(call); ok && vb.Items != "" {
			as, _ := p.d.Step(before)["as"].(string)
			for _, prm := range p.cat.Params(verb) {
				if _, given := with[prm.Name]; !given && !prm.Optional && prm.Type == "a list" {
					with[prm.Name] = "$" + as + "." + vb.Items
					return
				}
			}
		}
	}
}

// block reads { steps } into the list at path (already made, empty).
func (p *parser) block(path string, owner tok) bool {
	t, ok := p.next()
	if !ok || t.kind != "{" {
		p.fail(owner, "%s needs { … } with its steps", owner.s)
		return false
	}
	p.stmts(path, false)
	if len(p.errs) > 0 {
		return false
	}
	t, ok = p.next()
	if !ok || t.kind != "}" {
		p.fail(owner, "%s's { has no }", owner.s)
		return false
	}
	return true
}

// blockInto makes field a step list of the step at path, then reads it.
func (p *parser) blockInto(path, field string, owner tok) bool {
	s := p.d.Step(path)
	s[field] = []any{}
	return p.block(path+"."+field, owner)
}

var ops = map[string]string{"==": "==", "=": "==", "!=": "!=", ">": ">", ">=": ">=", "<": "<", "<=": "<=", "empty": "empty", "notEmpty": "notEmpty"}

// cond reads value op [than].
func (p *parser) cond(owner tok) (map[string]any, bool) {
	v, ok := p.value()
	if !ok {
		p.fail(owner, "%s needs a condition: $x.count > 0, or $x.items notEmpty", owner.s)
		return nil, false
	}
	o, ok := p.next()
	op, known := ops[o.s]
	if !ok || !known {
		p.fail(owner, "%s's condition needs one of == != > >= < <= empty notEmpty", owner.s)
		return nil, false
	}
	c := map[string]any{"value": v, "op": op}
	if op != "empty" && op != "notEmpty" {
		than, ok := p.value()
		if !ok {
			p.fail(o, "%s needs a value after it", o.s)
			return nil, false
		}
		c["than"] = than
	}
	return c, true
}

// value reads one value: text, a number, true/false, nothing, a ref, a list or a map.
func (p *parser) value() (any, bool) {
	t, ok := p.next()
	if !ok {
		return nil, false
	}
	switch t.kind {
	case "str":
		return t.s, true
	case "[":
		out := []any{}
		for {
			n, ok := p.peek()
			if !ok {
				return nil, false
			}
			if n.kind == "]" {
				p.i++
				return out, true
			}
			if n.kind == "," {
				p.i++
				continue
			}
			v, ok := p.value()
			if !ok {
				return nil, false
			}
			out = append(out, v)
		}
	case "{":
		out := map[string]any{}
		for {
			n, ok := p.next()
			if !ok {
				return nil, false
			}
			if n.kind == "}" {
				return out, true
			}
			if n.kind == "," {
				continue
			}
			if n.kind != "label" {
				return nil, false
			}
			v, ok := p.value()
			if !ok {
				return nil, false
			}
			out[n.s] = v
		}
	case "word":
		switch t.s {
		case "true":
			return true, true
		case "false":
			return false, true
		case "nothing":
			return nil, true
		}
		if !strings.HasPrefix(t.s, "$") {
			var f float64
			if err := json.Unmarshal([]byte(t.s), &f); err == nil {
				return f, true
			}
		}
		return t.s, true
	}
	p.i--
	return nil, false
}

func isListy(v any) bool {
	if _, ok := v.([]any); ok {
		return true
	}
	r, ok := v.(string)
	return ok && strings.HasPrefix(r, "$")
}

// givesValue: a verb of Helm's own parts with no list gives {value} (list.get, map.get).
func givesValue(cat *routine.Catalog, verb string) bool {
	if vb, ok := cat.Verb(verb); !ok || vb.Items != "" {
		return false
	}
	for _, a := range cat.Adapters() {
		if a.Own && slices.Contains(a.Verbs, verb) {
			return true
		}
	}
	return false
}

// fedList is the list the step before path gives, as the next key would read it, naming
// that step if it has no name yet: $trouble.items.
func (p *parser) fedList(path string) (string, bool) {
	parts := strings.Split(path, ".")
	n, _ := strconv.Atoi(parts[len(parts)-1])
	if n == 0 {
		return "", false
	}
	before := strings.Join(append(parts[:len(parts)-1:len(parts)-1], strconv.Itoa(n-1)), ".")
	prev := p.d.Step(before)
	call, _ := prev["call"].(string)
	if call == "" {
		return "", false
	}
	as, _ := prev["as"].(string)
	if as == "" {
		_, fn, _ := strings.Cut(call, ".")
		as = fn + strconv.Itoa(n)
		p.d, _ = p.d.Set(before, "as", as)
	}
	ref := "$" + as
	if vb, ok := p.cat.Verb(call); ok && vb.Items != "" {
		ref += "." + vb.Items
	}
	return ref, true
}

// forTime is how a for's time is written: 2s, 5m, 1h.
var forTime = regexp.MustCompile(`^[1-9][0-9]*[smh]$`)

func isWhole(v any) bool { n, ok := v.(float64); return ok && n == float64(int(n)) }
