// Package syntax is Subroutine's one text form: what the composer line shows, what sub run
// takes and sub say prints. It is the stored form (CUE) written for people, one to one:
// Print then Parse gives back the same steps. A step named only for the next to read, in
// the param a press would fill anyway, is a pipe: its name and that param are left out
// (Parse names it afresh), so most lines read as one action into the next.
//
//	bluetooth.scan › car = list.where field: name op: = value: Car
//	  › flow.if $car.items notEmpty once $car.items { notice.tell title: "The car is near" }
//
// Steps are joined by › (or >, ; or a new line); a step is [name =] verb [label: value]...,
// or one of the flow forms: flow.if, flow.each, flow.repeat, flow.try, flow.stop, flow.give
// and var.set. A draft's start (time.every 5m), what it is pressed on (on media as film) and
// its title (title "Nearest three") lead.
package syntax

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/casaide/subroutine/compose"
	"github.com/casaide/subroutine/diag"
	"github.com/casaide/subroutine/routine"
)

// Print is the draft in Subroutine's text form, on one line, with where each step and
// field sits in it.
func Print(cat *routine.Catalog, d compose.Draft) diag.Source {
	p := printer{cat: cat, src: diag.Source{Spans: map[string]diag.Range{}}, pipes: d.Pipes(cat)}
	var head []string
	if d.Title != "" {
		head = append(head, "title "+quote(d.Title))
	}
	if d.Every != "" {
		head = append(head, "time.every "+d.Every)
	}
	if d.At != "" {
		head = append(head, strings.TrimSpace("time.at "+d.At+" "+strings.ReplaceAll(d.Days, ",", " ")))
	}
	if d.On != "" {
		head = append(head, "on "+d.On+" as "+cmpOr(d.Item, "item"))
	}
	if len(d.Params) > 0 {
		head = append(head, "takes "+strings.Join(d.Params, ", "))
	}
	if d.When != "" {
		w := "when " + d.When
		if d.As != "" && d.As != "event" {
			w += " as " + d.As
		}
		head = append(head, w)
	}
	for _, h := range head {
		p.write(h)
		p.write(" › ")
	}
	p.steps(d.Steps, "")
	p.src.Text = p.b.String()
	return p.src
}

// String is Print's text alone.
func String(cat *routine.Catalog, d compose.Draft) string { return Print(cat, d).Text }

type printer struct {
	cat   *routine.Catalog
	pipes map[string]string // steps fed by the one before: no name, no fed param
	b     strings.Builder
	src   diag.Source
}

func (p *printer) write(s string) { p.b.WriteString(s) }

func (p *printer) mark(key string, start int) {
	p.src.Spans[key] = diag.Range{Start: start, End: p.b.Len()}
}

func (p *printer) steps(list []any, base string) {
	for i, x := range list {
		if i > 0 {
			p.write(" › ")
		}
		path := strconv.Itoa(i)
		if base != "" {
			path = base + "." + path
		}
		p.step(asStep(x), path)
	}
}

func (p *printer) block(list []any, path string) {
	p.write("{ ")
	p.steps(list, path)
	if len(list) > 0 {
		p.write(" ")
	}
	p.write("}")
}

func (p *printer) step(s compose.Step, path string) {
	start := p.b.Len()
	defer p.mark(path, start)
	as, _ := s["as"].(string)
	switch {
	case s["call"] != nil || s["run"] != nil:
		if as != "" && p.pipes[compose.Next(path)] == "" {
			p.write(as + " = ")
		}
		verb, _ := s["call"].(string)
		at := p.b.Len()
		if r, ok := s["run"].(string); ok {
			p.write("my." + r)
		} else {
			p.write(verb)
		}
		p.mark(path+" call", at)
		with, _ := s["with"].(map[string]any)
		for _, k := range p.order(verb, with) {
			if p.pipes[path] == "with."+k {
				continue
			}
			p.write(" ")
			at := p.b.Len()
			p.write(k + ": " + Value(with[k]))
			p.mark(path+" with."+k, at)
		}
	case s["set"] != nil:
		n, _ := s["set"].(string)
		p.write("var.set " + n + " = ")
		at := p.b.Len()
		p.write(Value(s["to"]))
		p.mark(path+" to", at)
	case s["stop"] != nil:
		p.write("flow.stop")
	case hasKey(s, "give"):
		p.write("flow.give ")
		at := p.b.Len()
		p.write(Value(s["give"]))
		p.mark(path+" give", at)
	case s["if"] != nil:
		p.write("flow.if ")
		fed := p.pipes[path] == "if"
		if fed { // fed by the step before: only the test
			m, _ := s["if"].(map[string]any)
			p.write(fmt.Sprint(m["op"]))
		} else {
			p.cond(s["if"], path, "if")
		}
		if t, ok := s["for"].(string); ok {
			p.write(" for " + t)
		} else if n, ok := s["for"]; ok {
			p.write(" for " + Value(n))
		}
		if s["once"] == true {
			p.write(" once")
		} else if o, ok := s["once"].(string); ok {
			if fed {
				p.write(" once")
			} else {
				p.write(" once " + o)
			}
		}
		p.write(" ")
		p.block(list(s["then"]), path+".then")
		if e := list(s["else"]); len(e) > 0 {
			p.write(" else ")
			p.block(e, path+".else")
		}
	case s["each"] != nil:
		p.write("flow.each")
		if p.pipes[path] != "each" {
			p.write(" ")
			at := p.b.Len()
			p.write(Value(s["each"]))
			p.mark(path+" each", at)
		}
		p.write(" as " + cmpOr(as, "item"))
		if m, ok := s["max"]; ok {
			p.write(" max " + Value(m))
		}
		p.write(" ")
		p.block(list(s["do"]), path+".do")
	case s["repeat"] != nil:
		p.write("flow.repeat ")
		p.block(list(s["repeat"]), path+".repeat")
		p.write(" until ")
		p.cond(s["until"], path, "until")
	case s["try"] != nil:
		p.write("flow.try ")
		p.block(list(s["try"]), path+".try")
		p.write(" catch ")
		p.block(list(s["catch"]), path+".catch")
	default:
		b, _ := json.Marshal(s)
		p.write(string(b))
	}
}

func (p *printer) cond(c any, path, field string) {
	m, _ := c.(map[string]any)
	op, _ := m["op"].(string)
	at := p.b.Len()
	p.write(Value(m["value"]))
	p.mark(path+" "+field+".value", at)
	p.write(" " + op)
	if op != "empty" && op != "notEmpty" {
		p.write(" ")
		at := p.b.Len()
		p.write(Value(m["than"]))
		p.mark(path+" "+field+".than", at)
	}
}

// order is a step's params: those its verb declares, in that order, then any other by name.
func (p *printer) order(verb string, with map[string]any) []string {
	var names []string
	if verb != "" {
		for _, x := range p.cat.Params(verb) {
			if _, ok := with[x.Name]; ok {
				names = append(names, x.Name)
			}
		}
	}
	var extra []string
	for k := range with {
		if !slices.Contains(names, k) {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	return append(names, extra...)
}

// Value is one value as written (compose.Say: the composer line writes it the same).
func Value(v any) string { return compose.Say(v) }

func quote(s string) string { return compose.Quote(s) }

func asStep(x any) compose.Step {
	if s, ok := x.(map[string]any); ok {
		return s
	}
	return compose.Step{}
}

func list(x any) []any { l, _ := x.([]any); return l }

func hasKey(s compose.Step, k string) bool { _, ok := s[k]; return ok }

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
