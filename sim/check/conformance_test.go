package check

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/casaide/subroutine/sim/trace"
)

// The conformance suite: testdata/cases.json holds checks, traces and rules;
// testdata/golden.json is what proof's own JavaScript made of each one (written
// by testdata/gen.cjs). Every case must come out the same here, so a rule proof
// accepts means the same thing in Helm. To add a case, add it to cases.json and
// run: node testdata/gen.cjs /path/to/proof > testdata/golden.json

type cases struct {
	Parse []string `json:"parse"`
	Eval  []struct {
		Name   string  `json:"name"`
		Mode   string  `json:"mode"`
		Trace  [][]any `json:"trace"`
		Checks []string
	} `json:"eval"`
	Judge []struct {
		Name      string  `json:"name"`
		Mode      string  `json:"mode"`
		Check     *string `json:"check"`
		Scenarios any     `json:"scenarios"`
		Runs      []struct {
			Scenario string  `json:"scenario"`
			Seed     int     `json:"seed"`
			Lane     string  `json:"lane"`
			Crashed  string  `json:"crashed"`
			Skipped  string  `json:"skipped"`
			Trace    [][]any `json:"trace"`
		} `json:"runs"`
	} `json:"judge"`
}

type golden struct {
	Parse []map[string]any   `json:"parse"`
	Eval  [][]map[string]any `json:"eval"`
	Judge []map[string]any   `json:"judge"`
}

func readJSON(t *testing.T, file string, v any) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
}

// rows builds a trace as proof's tests do: [actor, type, data?, cause?] per event.
func rows(t *testing.T, rs [][]any) []trace.Event {
	t.Helper()
	lseq := map[string]int{}
	out := make([]trace.Event, len(rs))
	for i, r := range rs {
		actor, typ := r[0].(string), r[1].(string)
		n, seen := lseq[actor]
		if seen {
			n++
		}
		lseq[actor] = n
		e := trace.Event{V: 1, Seq: i, Actor: actor, Lseq: n, Type: typ, Data: map[string]any{}}
		if len(r) > 2 {
			e.Data = r[2]
		}
		if len(r) > 3 {
			for _, c := range r[3].([]any) {
				pair := c.([]any)
				e.Cause = append(e.Cause, trace.Ref{Actor: pair[0].(string), Lseq: int(pair[1].(float64))})
			}
		}
		out[i] = e
	}
	return out
}

// plain turns any value into JSON's shapes, with null and empty lists alike.
func plain(v any) any {
	b, _ := json.Marshal(v)
	var out any
	json.Unmarshal(b, &out)
	return squash(out)
}

func squash(v any) any {
	switch v := v.(type) {
	case []any:
		if len(v) == 0 {
			return nil
		}
		for i := range v {
			v[i] = squash(v[i])
		}
	case map[string]any:
		for k, x := range v {
			if x = squash(x); x == nil {
				delete(v, k)
			} else {
				v[k] = x
			}
		}
	}
	return v
}

func valueJS(v Value) map[string]any {
	m := map[string]any{"kind": v.Kind}
	switch v.Kind {
	case Lit:
		m["value"] = v.Lit
	case Var:
		m["name"] = v.Name
	}
	if v.Negate {
		m["negate"] = true
	}
	return m
}

func patternJS(p *Pattern) any {
	if p == nil {
		return nil
	}
	fields := []any{}
	for _, f := range p.Fields {
		fields = append(fields, map[string]any{"key": f.Key, "value": valueJS(f.Value)})
	}
	m := map[string]any{"type": p.Type, "fields": fields, "actor": nil}
	if p.Actor != nil {
		m["actor"] = valueJS(*p.Actor)
	}
	return m
}

// nodesJS writes the AST in the shape proof's parser gives it.
func nodesJS(nodes []*Node) []any {
	out := []any{}
	for _, n := range nodes {
		m := map[string]any{"kind": n.Kind, "line": n.Line, "text": n.Text}
		switch n.Kind {
		case Forall:
			m["anchor"], m["where"], m["body"] = patternJS(n.Anchor), patternJS(n.Where), nodesJS(n.Body)
		case Never:
			m["pattern"], m["until"] = patternJS(n.Pattern), patternJS(n.Until)
		case Before:
			m["first"], m["then"] = patternJS(n.First), patternJS(n.Then)
		case Count:
			m["pattern"], m["op"], m["n"] = patternJS(n.Pattern), n.Op, n.N
		default:
			m["pattern"] = patternJS(n.Pattern)
		}
		out = append(out, m)
	}
	return out
}

func diff(t *testing.T, name string, got, want any) {
	t.Helper()
	g, w := plain(got), plain(want)
	if !reflect.DeepEqual(g, w) {
		gb, _ := json.MarshalIndent(g, "", " ")
		wb, _ := json.MarshalIndent(w, "", " ")
		t.Errorf("%s\n go: %s\n js: %s", name, gb, wb)
	}
}

func TestConformanceWithProof(t *testing.T) {
	var c cases
	var g golden
	readJSON(t, "testdata/cases.json", &c)
	readJSON(t, "testdata/golden.json", &g)
	if len(g.Parse) != len(c.Parse) || len(g.Eval) != len(c.Eval) || len(g.Judge) != len(c.Judge) {
		t.Fatal("golden.json is out of date: run node testdata/gen.cjs /path/to/proof > testdata/golden.json")
	}

	for i, src := range c.Parse {
		name := fmt.Sprintf("parse %q", src)
		ck, err := Parse(src, 10)
		if err != nil {
			diff(t, name, map[string]any{"error": err.Error()}, g.Parse[i])
			continue
		}
		ty := ck.Types()
		diff(t, name, map[string]any{"ast": nodesJS(ck.Body), "types": map[string]any{"anchors": ty.Anchors, "absent": ty.Absent, "present": ty.Present, "vacuous": ty.Vacuous}}, g.Parse[i])
	}

	for i, e := range c.Eval {
		events := rows(t, e.Trace)
		mode := e.Mode
		if mode == "" {
			mode = Strict
		}
		for j, src := range e.Checks {
			name := fmt.Sprintf("eval %s: %q", e.Name, src)
			ck, err := Parse(src, 1)
			if err != nil {
				diff(t, name, map[string]any{"error": err.Error()}, g.Eval[i][j])
				continue
			}
			res, err := Evaluate(ck, events, mode)
			if err != nil {
				diff(t, name, map[string]any{"error": err.Error()}, g.Eval[i][j])
				continue
			}
			diff(t, name, res, g.Eval[i][j])
		}
	}

	for i, j := range c.Judge {
		var all []string
		var runs []Run
		for _, r := range j.Runs {
			base, _, _ := strings.Cut(r.Scenario, "~")
			if !contains(all, base) {
				all = append(all, base)
			}
			runs = append(runs, Run{Scenario: r.Scenario, Seed: r.Seed, Lane: r.Lane, File: fmt.Sprintf("t%d", r.Seed), Events: rows(t, r.Trace), Crashed: r.Crashed, Skipped: r.Skipped})
		}
		rule := Rule{ID: "R-01", Title: j.Name}
		switch s := j.Scenarios.(type) {
		case string: // "*": every scenario
		case []any:
			for _, x := range s {
				rule.Scenarios = append(rule.Scenarios, x.(string))
			}
		}
		if j.Check != nil {
			ck, err := Parse(*j.Check, 1)
			if err != nil {
				t.Fatalf("judge %s: %v", j.Name, err)
			}
			rule.Check = ck
		}
		mode := j.Mode
		if mode == "" {
			mode = Strict
		}
		v, err := Judge(rule, runs, mode)
		if err != nil {
			t.Fatalf("judge %s: %v", j.Name, err)
		}
		diff(t, "judge "+j.Name, judged(v), judgedJS(g.Judge[i]))
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// judged and judgedJS project a verdict onto the fields both implementations
// give: proof adds contract fields (proof:, scenarios) that belong to its runner.
func judged(v Verdict) map[string]any {
	m := plain(v).(map[string]any)
	return project(m)
}

func judgedJS(m map[string]any) map[string]any {
	return project(plain(m).(map[string]any))
}

func project(m map[string]any) map[string]any {
	out := map[string]any{}
	for _, k := range []string{"id", "title", "status", "runs", "reason", "skipped", "seeds", "failures", "unproven"} {
		if v, ok := m[k]; ok {
			out[k] = v
		}
	}
	// Failures from a crashed run carry only where it was and why
	if fs, ok := out["failures"].([]any); ok {
		for _, f := range fs {
			f := f.(map[string]any)
			for k, v := range f {
				if v == float64(0) || v == "" {
					delete(f, k)
				}
			}
		}
	}
	return out
}
