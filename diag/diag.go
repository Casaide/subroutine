// Package diag is what goes wrong in a routine, said the way a good compiler says it: what
// the problem is, exactly where (a step, and a field of it), what is known around it, and
// how to fix it, as fixes a person (or a composer key) can apply. The CLI draws them under
// the source line; Helm's composer marks the step and offers each fix as a press.
package diag

import (
	"fmt"
	"strings"
)

// Severity is how bad it is.
type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

// Diagnostic is one problem.
type Diagnostic struct {
	Severity Severity `json:"severity"`
	Code     string   `json:"code"`            // short and stable: missing-param, unknown-name
	Message  string   `json:"message"`         // what is wrong, in a sentence
	Step     string   `json:"step,omitempty"`  // the step's path: "1", "2.then.0"
	Field    string   `json:"field,omitempty"` // within it: "with.field", "call"
	Label    string   `json:"label,omitempty"` // said under the place it points at
	Notes    []string `json:"notes,omitempty"` // what is known that helps: what it takes, what is there
	Fixes    []Fix    `json:"fixes,omitempty"` // ways out, likeliest first
}

// Fix is one way out: set Field of Step to Value, said as Say.
type Fix struct {
	Say   string `json:"say"`             // "add field=rssi"
	Step  string `json:"step"`            // where it applies
	Field string `json:"field,omitempty"` // "with.field"; "" when only said
	Value any    `json:"value,omitempty"` // the value it puts there
}

func (d Diagnostic) Error() string { return d.Message }

// List is several problems; as an error it is the first, and how many more.
type List []Diagnostic

func (l List) Error() string {
	if len(l) == 0 {
		return "no problems"
	}
	if len(l) == 1 {
		return l[0].Message
	}
	return fmt.Sprintf("%s (and %d more)", l[0].Message, len(l)-1)
}

// Errors are the ones that stop a run.
func (l List) Errors() List {
	var out List
	for _, d := range l {
		if d.Severity == Error {
			out = append(out, d)
		}
	}
	return out
}

// Near are the candidates close to word, closest first: for "did you mean".
func Near(word string, candidates []string) []string {
	type c struct {
		s string
		d int
	}
	var best []c
	for _, s := range candidates {
		d := distance(strings.ToLower(word), strings.ToLower(s))
		limit := max(1, len(word)/3)
		if len(word) >= 4 {
			limit = max(2, limit)
		}
		if d <= limit || strings.Contains(strings.ToLower(s), strings.ToLower(word)) && len(word) >= 3 {
			best = append(best, c{s, d})
		}
	}
	for i := 1; i < len(best); i++ {
		for j := i; j > 0 && best[j].d < best[j-1].d; j-- {
			best[j], best[j-1] = best[j-1], best[j]
		}
	}
	out := []string{}
	for _, b := range best {
		out = append(out, b.s)
	}
	return out
}

func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}
