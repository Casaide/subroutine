// Package check is proof's check language in Go (github.com/Drache93/proof,
// docs/spec.md section 3): a few clauses over trace events that a rule is judged
// by. The grammar, the results and every message are kept identical to proof's
// JavaScript implementation, and conformance_test.go holds the two together on
// cases proof itself evaluated.
//
//	block   := line*                       (one per line, nesting by indent)
//	line    := 'forall' pattern ['where' pattern] ':'
//	         | 'expect' pattern | 'once' pattern
//	         | 'never' pattern ['until' pattern]
//	         | pattern 'before' pattern
//	         | 'count' pattern ('==' | '<=' | '>=' | '<' | '>') number
//	pattern := type ['{' field ':' value (',' field ':' value)* '}'] ['on' value]
//	value   := ['!'] ($var | _ | word | number | true | false | null | "string")
package check

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// SyntaxError is a check that can't be parsed. Line is 0 when no line is to blame.
type SyntaxError struct {
	Msg  string
	Line int
}

func (e *SyntaxError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
	}
	return e.Msg
}

// Kinds of value in a pattern.
const (
	Lit = "lit" // a literal: a word, number, true, false, null or "string"
	Any = "any" // _ : present, whatever it is
	Var = "var" // $name: binds on first use, must match afterwards
)

// Value is one value in a pattern.
type Value struct {
	Kind   string
	Lit    any // for Lit: string, float64, bool or nil
	Name   string
	Negate bool
}

// Field is one field: value of a pattern. Key may be a dot path into data.
type Field struct {
	Key   string
	Value Value
}

// Pattern matches events: by type ("*" for any), by fields of data and by actor.
type Pattern struct {
	Type   string
	Fields []Field
	Actor  *Value // nil: any actor
}

// Kinds of node.
const (
	Forall = "forall"
	Expect = "expect"
	Once   = "once"
	Never  = "never"
	Before = "before"
	Count  = "count"
)

// Node is one clause, or a forall scope with its clauses in Body.
type Node struct {
	Kind string
	Line int
	Text string // the line as written, trimmed

	Pattern *Pattern // expect, once, never, count
	Until   *Pattern // never ... until
	Anchor  *Pattern // forall
	Where   *Pattern // forall ... where
	First   *Pattern // first before then
	Then    *Pattern
	Op      string // count
	N       int    // count
	Body    []*Node
}

// Check is a parsed check block.
type Check struct {
	Body []*Node
}

type token struct {
	kind  string // str, punct, word
	value string
	str   string // a str token's decoded value (value holds it too, as proof's errors show it)
}

var tokenRE = regexp.MustCompile(`^[\s]*(?:("(?:[^"\\]|\\.)*")|(==|<=|>=|[{}:,!<>])|([^\s{}:,!<>="]+))`)

func tokenize(text string, line int) ([]token, error) {
	var out []token
	for i := 0; i < len(text); {
		m := tokenRE.FindStringSubmatchIndex(text[i:])
		if m == nil || m[1] == 0 {
			if strings.TrimSpace(text[i:]) == "" {
				break
			}
			return nil, &SyntaxError{fmt.Sprintf("unexpected %q", strings.TrimSpace(text[i:])), line}
		}
		group := func(g int) (string, bool) {
			if m[2*g] < 0 {
				return "", false
			}
			return text[i+m[2*g] : i+m[2*g+1]], true
		}
		if s, ok := group(1); ok {
			var v string
			if err := json.Unmarshal([]byte(s), &v); err != nil {
				return nil, &SyntaxError{fmt.Sprintf("bad string %s", s), line}
			}
			out = append(out, token{kind: "str", value: v, str: v})
		} else if s, ok := group(2); ok {
			out = append(out, token{kind: "punct", value: s})
		} else if s, ok := group(3); ok {
			out = append(out, token{kind: "word", value: s})
		}
		i += m[1]
	}
	return out, nil
}

type cursor struct {
	tokens []token
	i      int
	line   int
}

func (c *cursor) peek() *token {
	if c.i < len(c.tokens) {
		return &c.tokens[c.i]
	}
	return nil
}

func (c *cursor) next() (token, error) {
	if c.i >= len(c.tokens) {
		return token{}, &SyntaxError{"unexpected end of line", c.line}
	}
	c.i++
	return c.tokens[c.i-1], nil
}

func (c *cursor) isWord(v string) bool {
	t := c.peek()
	return t != nil && t.kind == "word" && t.value == v
}

func (c *cursor) isPunct(v string) bool {
	t := c.peek()
	return t != nil && t.kind == "punct" && t.value == v
}

func (c *cursor) expectPunct(v string) error {
	t, err := c.next()
	if err != nil {
		return err
	}
	if t.kind != "punct" || t.value != v {
		return &SyntaxError{fmt.Sprintf("expected %q, got %q", v, t.value), c.line}
	}
	return nil
}

var keywords = map[string]bool{"forall": true, "where": true, "expect": true, "once": true, "never": true, "until": true, "before": true, "count": true, "on": true}

var (
	numberRE = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	varRE    = regexp.MustCompile(`^\$[A-Za-z_]\w*$`)
	typeRE   = regexp.MustCompile(`^[A-Za-z][\w-]*(\.[A-Za-z][\w-]*)*$`)
	wholeRE  = regexp.MustCompile(`^\d+$`)
)

func literal(word string) any {
	switch word {
	case "true":
		return true
	case "false":
		return false
	case "null":
		return nil
	}
	if numberRE.MatchString(word) {
		f, _ := strconv.ParseFloat(word, 64)
		return f
	}
	return word
}

func parseValue(c *cursor) (Value, error) {
	negate := false
	if c.isPunct("!") {
		c.next()
		negate = true
	}
	t, err := c.next()
	if err != nil {
		return Value{}, err
	}
	var v Value
	switch {
	case t.kind == "str":
		v = Value{Kind: Lit, Lit: t.str}
	case t.kind != "word":
		return Value{}, &SyntaxError{fmt.Sprintf("expected a value, got %q", t.value), c.line}
	case t.value == "_":
		v = Value{Kind: Any}
	case strings.HasPrefix(t.value, "$"):
		if !varRE.MatchString(t.value) {
			return Value{}, &SyntaxError{fmt.Sprintf("bad variable %q", t.value), c.line}
		}
		v = Value{Kind: Var, Name: t.value[1:]}
	default:
		v = Value{Kind: Lit, Lit: literal(t.value)}
	}
	if negate {
		if v.Kind == Any {
			return Value{}, &SyntaxError{`"!_" matches nothing`, c.line}
		}
		v.Negate = true
	}
	return v, nil
}

func parsePattern(c *cursor) (*Pattern, error) {
	t, err := c.next()
	if err != nil {
		return nil, err
	}
	if t.kind != "word" || keywords[t.value] {
		return nil, &SyntaxError{fmt.Sprintf("expected an event type, got %q", t.value), c.line}
	}
	if t.value != "*" && !typeRE.MatchString(t.value) {
		return nil, &SyntaxError{fmt.Sprintf("bad event type %q", t.value), c.line}
	}
	p := &Pattern{Type: t.value}
	if c.isPunct("{") {
		c.next()
		for !c.isPunct("}") {
			key, err := c.next()
			if err != nil {
				return nil, err
			}
			if key.kind != "word" {
				return nil, &SyntaxError{fmt.Sprintf("expected a field name, got %q", key.value), c.line}
			}
			if err := c.expectPunct(":"); err != nil {
				return nil, err
			}
			v, err := parseValue(c)
			if err != nil {
				return nil, err
			}
			p.Fields = append(p.Fields, Field{Key: key.value, Value: v})
			if c.isPunct(",") {
				c.next()
			} else if !c.isPunct("}") {
				return nil, &SyntaxError{`expected "," or "}"`, c.line}
			}
		}
		c.next()
	}
	if c.isWord("on") {
		c.next()
		v, err := parseValue(c)
		if err != nil {
			return nil, err
		}
		if v.Kind != Any {
			p.Actor = &v
		}
	}
	return p, nil
}

func parseLine(text string, line int) (*Node, error) {
	tokens, err := tokenize(text, line)
	if err != nil {
		return nil, err
	}
	c := &cursor{tokens: tokens, line: line}
	var n *Node
	switch {
	case c.isWord("forall"):
		c.next()
		n = &Node{Kind: Forall}
		if n.Anchor, err = parsePattern(c); err != nil {
			return nil, err
		}
		if c.isWord("where") {
			c.next()
			if n.Where, err = parsePattern(c); err != nil {
				return nil, err
			}
		}
		if err := c.expectPunct(":"); err != nil {
			return nil, err
		}
	case c.isWord("expect"), c.isWord("once"):
		t, _ := c.next()
		n = &Node{Kind: t.value}
		if n.Pattern, err = parsePattern(c); err != nil {
			return nil, err
		}
	case c.isWord("never"):
		c.next()
		n = &Node{Kind: Never}
		if n.Pattern, err = parsePattern(c); err != nil {
			return nil, err
		}
		if c.isWord("until") {
			c.next()
			if n.Until, err = parsePattern(c); err != nil {
				return nil, err
			}
		}
	case c.isWord("count"):
		c.next()
		n = &Node{Kind: Count}
		if n.Pattern, err = parsePattern(c); err != nil {
			return nil, err
		}
		op, err := c.next()
		if err != nil {
			return nil, err
		}
		switch {
		case op.kind == "punct" && (op.value == "==" || op.value == "<=" || op.value == ">=" || op.value == "<" || op.value == ">"):
		default:
			return nil, &SyntaxError{fmt.Sprintf("expected a comparison, got %q", op.value), line}
		}
		num, err := c.next()
		if err != nil {
			return nil, err
		}
		if num.kind != "word" || !wholeRE.MatchString(num.value) {
			return nil, &SyntaxError{"expected a whole number", line}
		}
		n.Op = op.value
		n.N, _ = strconv.Atoi(num.value)
	default:
		first, err := parsePattern(c)
		if err != nil {
			return nil, err
		}
		if !c.isWord("before") {
			return nil, &SyntaxError{`expected a clause (expect, once, never, count, forall or "P before Q")`, line}
		}
		c.next()
		n = &Node{Kind: Before, First: first}
		if n.Then, err = parsePattern(c); err != nil {
			return nil, err
		}
	}
	if t := c.peek(); t != nil {
		return nil, &SyntaxError{fmt.Sprintf("unexpected %q", t.value), line}
	}
	n.Line = line
	n.Text = strings.TrimSpace(text)
	return n, nil
}

// stripComment cuts a line at a # outside a quoted string.
func stripComment(line string) string {
	quoted := false
	for i := 0; i < len(line); i++ {
		switch ch := line[i]; {
		case quoted && ch == '\\':
			i++
		case ch == '"':
			quoted = !quoted
		case ch == '#' && !quoted:
			return line[:i]
		}
	}
	return line
}

type frame struct {
	indent int
	body   *[]*Node
	set    *int // the indent of the nodes in body, -2 until the first
}

// Parse parses a check block. firstLine is the line number of its first line in
// the file it came from, so errors and failures name the line a person sees.
func Parse(src string, firstLine int) (*Check, error) {
	root := &Check{}
	rootSet := -2
	stack := []frame{{indent: -1, body: &root.Body, set: &rootSet}}
	var pending *frame
	var pendingNode *Node
	lines := regexp.MustCompile(`\r?\n`).Split(src, -1)
	for i, l := range lines {
		raw := stripComment(l)
		if strings.TrimSpace(raw) == "" {
			continue
		}
		line := firstLine + i
		trimmed := strings.TrimLeftFunc(raw, unicode.IsSpace)
		indent := len(raw) - len(trimmed)
		if strings.Contains(raw[:indent], "\t") {
			return nil, &SyntaxError{"indent with spaces, not tabs", line}
		}
		if pending != nil {
			if indent <= pending.indent {
				return nil, &SyntaxError{"a forall needs at least one indented clause", pendingNode.Line}
			}
			stack = append(stack, *pending)
			pending = nil
		}
		for indent <= stack[len(stack)-1].indent {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1]
		if len(*parent.body) > 0 && *parent.set != indent {
			return nil, &SyntaxError{"inconsistent indentation", line}
		}
		*parent.set = indent
		n, err := parseLine(raw, line)
		if err != nil {
			return nil, err
		}
		*parent.body = append(*parent.body, n)
		if n.Kind == Forall {
			set := -2
			pending = &frame{indent: indent, body: &n.Body, set: &set}
			pendingNode = n
		}
	}
	if pending != nil {
		return nil, &SyntaxError{"a forall needs at least one indented clause", pendingNode.Line}
	}
	if len(root.Body) == 0 {
		return nil, &SyntaxError{Msg: "empty check"}
	}
	return root, nil
}

// Types lists the event types a check mentions, by how it uses them, each in the
// order first mentioned.
type Types struct {
	Anchors []string // forall anchors
	Absent  []string // never P
	Present []string // types that must happen for the check to mean anything
	// Vacuous holds the types whose absence would make a clause pass without
	// proving anything: never P, P in count P <= n, Q in P before Q. A type missing
	// from expect or once makes the clause fail, which is evidence, so those aren't
	// listed.
	Vacuous []string
}

// Types returns the event types the check mentions, by use.
func (c *Check) Types() Types {
	var t Types
	add := func(list *[]string, typ string) {
		for _, x := range *list {
			if x == typ {
				return
			}
		}
		*list = append(*list, typ)
	}
	var walk func([]*Node)
	walk = func(nodes []*Node) {
		for _, n := range nodes {
			switch n.Kind {
			case Forall:
				add(&t.Anchors, n.Anchor.Type)
				if n.Where != nil {
					add(&t.Present, n.Where.Type)
				}
				walk(n.Body)
			case Never:
				add(&t.Absent, n.Pattern.Type)
				add(&t.Vacuous, n.Pattern.Type)
				if n.Until != nil {
					add(&t.Present, n.Until.Type)
				}
			case Before:
				add(&t.Present, n.First.Type)
				add(&t.Present, n.Then.Type)
				add(&t.Vacuous, n.Then.Type)
			default:
				add(&t.Present, n.Pattern.Type)
				if n.Kind == Count && (n.Op == "<=" || n.Op == "<" || (n.Op == "==" && n.N == 0)) {
					add(&t.Vacuous, n.Pattern.Type)
				}
			}
		}
	}
	walk(c.Body)
	return t
}
