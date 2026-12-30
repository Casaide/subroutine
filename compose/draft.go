// Package compose is the composer's model: a routine being put together with presses,
// as data in the stored form, with a cursor where the next press goes. It says what the
// draft reads as (Tokens, one part per step, the way the pseudo-code view shows it) and
// what fits at the cursor (Fits). It draws nothing: any renderer can lay it out.
package compose

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/casaide/subroutine/routine"
)

// Step is one step in its stored form: {call, with, as}, {if, then, else}, {each, as, do}…
type Step = map[string]any

// Draft is a routine being composed.
type Draft struct {
	Title string `json:"t,omitempty"`
	Every string `json:"e,omitempty"`  // start: every, or "" for by hand
	At    string `json:"at,omitempty"` // start: the time of day it runs, "7:30", or ""
	Days  string `json:"dy,omitempty"` // with At: "weekdays", "weekends", "mon,wed"; "" every day
	When  string `json:"w,omitempty"`  // start: the event it runs on each time, or ""
	As    string `json:"a,omitempty"`  // what the event's reading is called in the steps; "" is "event"
	On    string `json:"o,omitempty"`  // offered on every item of this entity, as a press on its card
	Item  string `json:"i,omitempty"`  // what that item is called in the steps
	Steps []any  `json:"s,omitempty"`
	// Params are the names a routine file takes ($n), so its steps can read them.
	Params []string `json:"p,omitempty"`

	in     *Inside           // while reading: which routines are opened, and their steps
	prefix string            // while reading an opened routine: the path it was opened at, and "/"
	chain  []string          // the routines opened around it, so one that runs itself stops
	pipes  map[string]string // while reading: the steps fed as a pipe (see Pipes)
}

// blocks are the fields of a step that hold steps, in the order they read.
var blocks = []string{"then", "else", "do", "repeat", "try", "catch"}

// Read is a draft from its compact form (as an address carries it); a broken one is empty.
func Read(s string) Draft {
	var d Draft
	if json.Unmarshal([]byte(s), &d) != nil {
		return Draft{}
	}
	return d
}

// String is the draft's compact form.
func (d Draft) String() string {
	b, _ := json.Marshal(d)
	return string(b)
}

func (d Draft) clone() Draft {
	var c Draft
	json.Unmarshal([]byte(d.String()), &c)
	if c.Steps == nil {
		c.Steps = []any{}
	}
	return c
}

// Name is the routine's name: its title as a slug, or "draft".
func (d Draft) Name() string {
	if n := routine.Slug(d.Title); n != "" {
		return n
	}
	return "draft"
}

// Source is the draft as a routine file, formatted.
func (d Draft) Source() []byte {
	m := map[string]any{"name": d.Name(), "title": cmpOr(d.Title, "Draft"), "steps": cmpSteps(d.Steps)}
	if d.Every != "" {
		m["start"] = map[string]any{"every": d.Every}
	}
	if d.At != "" {
		at := map[string]any{"at": d.At}
		if d.Days != "" {
			at["days"] = d.Days
		}
		m["start"] = at
	}
	if d.When != "" {
		when := map[string]any{"event": d.When}
		if d.As != "" && d.As != "event" {
			when["as"] = d.As
		}
		m["start"] = map[string]any{"when": when}
	}
	if d.On != "" {
		m["on"], m["item"] = d.On, cmpOr(d.Item, "item")
	}
	if len(d.Params) > 0 {
		ps := map[string]any{}
		for _, p := range d.Params {
			ps[p] = "\x00any"
		}
		m["params"] = ps
	}
	b, _ := json.Marshal(m)
	b = bytes.ReplaceAll(b, []byte(`"\u0000any"`), []byte("_")) // any value: CUE's top
	b = b[1 : len(b)-1]                                         // the file's fields, not one struct: JSON fields are CUE
	if f, err := routine.Format(b); err == nil {
		return f
	}
	return b
}

func cmpSteps(s []any) []any {
	if s == nil {
		return []any{}
	}
	return s
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// split is a path's parts: "1.then.0" is [1 then 0].
func split(path string) []string {
	if path == "" {
		return nil
	}
	return strings.Split(path, ".")
}

// edit changes the list path's last index is in: f gets that list and the index and gives
// the list back. It is false for a path that leads nowhere.
func edit(list []any, parts []string, f func(list []any, at int) ([]any, bool)) ([]any, bool) {
	if len(parts) == 0 || len(parts)%2 == 0 {
		return list, false
	}
	n, err := strconv.Atoi(parts[0])
	if err != nil || n < 0 || n > len(list) {
		return list, false
	}
	if len(parts) == 1 {
		return f(list, n)
	}
	if n == len(list) || !slices.Contains(blocks, parts[1]) {
		return list, false
	}
	step, _ := list[n].(map[string]any)
	if step == nil {
		return list, false
	}
	inner, _ := step[parts[1]].([]any)
	inner, ok := edit(inner, parts[2:], f)
	if ok {
		step[parts[1]] = inner
	}
	return list, ok
}

// Step is the step at path, or nil.
func (d Draft) Step(path string) Step {
	c := d.clone()
	return c.at(path)
}

// at is the step at path in d itself, to change in place.
func (d *Draft) at(path string) Step {
	var out Step
	edit(d.Steps, split(path), func(l []any, at int) ([]any, bool) {
		if at < len(l) {
			out, _ = l[at].(map[string]any)
		}
		return l, true
	})
	return out
}

// Insert puts s at cursor and says where the cursor goes: into a block step's first
// block, otherwise after it. A cursor that leads nowhere is the end.
func (d Draft) Insert(cursor string, s Step) (Draft, string) {
	c := d.clone()
	var at int
	ins := func(l []any, n int) ([]any, bool) { at = n; return slices.Insert(l, n, any(s)), true }
	var ok bool
	if c.Steps, ok = edit(c.Steps, split(cursor), ins); !ok {
		cursor = strconv.Itoa(len(c.Steps))
		c.Steps, _ = edit(c.Steps, split(cursor), ins)
	}
	base := strings.Join(split(cursor)[:len(split(cursor))-1], ".")
	here := join(base, strconv.Itoa(at))
	for _, b := range blocks {
		if _, ok := s[b]; ok {
			return c, here + "." + b + ".0"
		}
	}
	return c, join(base, strconv.Itoa(at+1))
}

func join(base, last string) string {
	if base == "" {
		return last
	}
	return base + "." + last
}

// Remove takes the step at path away, with any steps inside it.
func (d Draft) Remove(path string) Draft {
	c := d.clone()
	c.Steps, _ = edit(c.Steps, split(path), func(l []any, at int) ([]any, bool) {
		if at >= len(l) {
			return l, false
		}
		return slices.Delete(l, at, at+1), true
	})
	return c
}

// Set gives the step at path a value at field, a dotted path inside it ("with.id",
// "if.than", "each"); nil takes the field away.
func (d Draft) Set(path, field string, v any) (Draft, error) {
	c := d.clone()
	m := c.at(path)
	if m == nil {
		return d, fmt.Errorf("no step at %s", path)
	}
	keys := strings.Split(field, ".")
	for _, k := range keys[:len(keys)-1] {
		inner, _ := m[k].(map[string]any)
		if inner == nil {
			inner = map[string]any{}
			m[k] = inner
		}
		m = inner
	}
	last := keys[len(keys)-1]
	if slices.Contains(blocks, last) {
		return d, fmt.Errorf("%s holds steps", last)
	}
	if v == nil {
		delete(m, last)
	} else {
		m[last] = v
	}
	return c, nil
}

// Get is the value at field of the step at path.
func (d Draft) Get(path, field string) any {
	var v any = d.Step(path)
	for _, k := range strings.Split(field, ".") {
		m, _ := v.(map[string]any)
		v = m[k]
	}
	return v
}

// Backspace is the keyboard's: it takes away the step just before cursor and says where the
// cursor is then. At the start of a block it takes nothing, and the cursor steps out to just
// before the block's step; at the very start it takes the start (every) away.
func (d Draft) Backspace(cursor string) (Draft, string) {
	parts := split(cursor)
	if len(parts) == 0 {
		parts = []string{strconv.Itoa(len(d.Steps))}
	}
	n, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return d, cursor
	}
	base := strings.Join(parts[:len(parts)-1], ".")
	if n > 0 {
		before := join(base, strconv.Itoa(n-1))
		return d.Remove(before), before
	}
	if len(parts) >= 3 {
		return d, strings.Join(parts[:len(parts)-2], ".")
	}
	c := d.clone()
	c.Every, c.At, c.Days, c.When, c.As = "", "", "", "", ""
	return c, "0"
}
