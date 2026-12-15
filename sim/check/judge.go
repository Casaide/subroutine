package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/casaide/subroutine/sim/trace"
)

// Statuses a rule can come back with, as proof's manifest names them.
const (
	Met     = "pass"     // every clause held on every run
	NotMet  = "fail"     // a run broke it
	Doubted = "unproven" // real-run order couldn't be established
	CantRun = "cant-run" // no runs, or the runs gave it nothing to check
	Gap     = "gap"      // the rule has no check: not met until one is written
)

// GapReason is what a rule with no check says.
const GapReason = "no check: write one (a ```ruby check``` over trace events, a `check: cmd`, or a check on screenshots/e2e evidence)"

// Rule is one rule of a contract: an ID, a claim, and the check that proves it.
type Rule struct {
	ID    string
	Title string
	// Check is nil for a gap: a rule nothing checks yet.
	Check *Check
	// Scenarios names the scenarios it is judged on; nil means every one given.
	Scenarios []string
	// Problem, when set, is why the rule can't be judged (a bad check, say).
	Problem string
}

// Run is one seeded run of one scenario and the trace it wrote.
type Run struct {
	Scenario string
	Seed     int
	Lane     string
	File     string
	Events   []trace.Event
	// Crashed is the run's last error when it failed to finish; every rule on it fails.
	Crashed string
	// Skipped says why the run couldn't happen here (proof's exit 77): not evidence.
	Skipped string
}

// Where names the run a result came from.
type Where struct {
	Scenario string `json:"scenario"`
	Seed     int    `json:"seed"`
	Lane     string `json:"lane,omitempty"`
}

// RunFailure is a failure with the run it happened in.
type RunFailure struct {
	Where
	File string `json:"file,omitempty"`
	Failure
}

// RunDoubt is an unproven clause with the run it happened in.
type RunDoubt struct {
	Where
	File string `json:"file,omitempty"`
	Doubt
}

// Verdict is a rule's status over every run, with the evidence for it.
type Verdict struct {
	ID       string       `json:"id"`
	Title    string       `json:"title"`
	Status   string       `json:"status"`
	Runs     int          `json:"runs,omitempty"`
	Reason   string       `json:"reason,omitempty"`
	Skipped  bool         `json:"skipped,omitempty"`
	Seeds    []Where      `json:"seeds,omitempty"`
	Failures []RunFailure `json:"failures,omitempty"`
	Unproven []RunDoubt   `json:"unproven,omitempty"`
}

func baseOf(scenario string) string {
	s, _, _ := strings.Cut(scenario, "~")
	return s
}

func whereOf(r Run) Where {
	w := Where{Scenario: r.Scenario, Seed: r.Seed}
	if r.Lane != "after" {
		w.Lane = r.Lane
	}
	return w
}

// Judge decides a rule's status over runs, as proof does. A rule never passes
// vacuously: when a type it checks the absence of was never emitted in any run,
// or a top-level forall never matched, it can't run. A failure is evidence
// whatever else is missing.
func Judge(rule Rule, runs []Run, mode string) (Verdict, error) {
	v := Verdict{ID: rule.ID, Title: rule.Title}
	if rule.Problem != "" {
		v.Status, v.Reason = CantRun, rule.Problem
		return v, nil
	}
	if rule.Check == nil {
		v.Status, v.Reason = Gap, GapReason
		return v, nil
	}

	wanted := rule.Scenarios
	if wanted == nil {
		for _, r := range runs {
			if b := baseOf(r.Scenario); !slices.Contains(wanted, b) {
				wanted = append(wanted, b)
			}
		}
	}
	var all, mine []Run
	for _, r := range runs {
		if slices.Contains(wanted, baseOf(r.Scenario)) {
			all = append(all, r)
			if r.Skipped == "" {
				mine = append(mine, r)
			}
		}
	}
	if len(mine) == 0 {
		v.Status = CantRun
		var missing []string
		for _, s := range wanted {
			if !slices.ContainsFunc(all, func(r Run) bool { return baseOf(r.Scenario) == s }) {
				missing = append(missing, s)
			}
		}
		switch {
		case len(all) > 0:
			v.Skipped, v.Reason = true, "can't run here (exit 77): "+all[0].Skipped
		case len(missing) > 0:
			v.Reason = "scenario not run: " + strings.Join(missing, ", ")
		case rule.Scenarios == nil:
			v.Reason = "no scenarios written yet"
		default:
			v.Reason = "no scenario named"
		}
		return v, nil
	}

	var crashed []Run
	for _, r := range mine {
		if r.Crashed != "" {
			crashed = append(crashed, r)
		}
	}
	if len(crashed) > 0 {
		v.Status = NotMet
		for i, r := range crashed {
			v.Seeds = append(v.Seeds, whereOf(r))
			if i < maxFailures {
				v.Failures = append(v.Failures, RunFailure{Where: whereOf(r), Failure: Failure{Reason: r.Crashed}})
			}
		}
		return v, nil
	}

	seen := map[string]bool{}
	for _, r := range mine {
		for _, e := range r.Events {
			seen[e.Type] = true
		}
	}
	var anchorOrder []string
	anchorTotals := map[string]int{}
	for _, r := range mine {
		out, err := Evaluate(rule.Check, r.Events, mode)
		if err != nil {
			return Verdict{}, fmt.Errorf("%s on %s seed %d: %w", rule.ID, r.Scenario, r.Seed, err)
		}
		for _, a := range out.Anchors {
			if _, ok := anchorTotals[a.Clause]; !ok {
				anchorOrder = append(anchorOrder, a.Clause)
			}
			anchorTotals[a.Clause] += a.Count
		}
		switch out.Result {
		case Fail:
			v.Seeds = append(v.Seeds, whereOf(r))
			for _, f := range out.Failures {
				if len(v.Failures) < maxFailures {
					v.Failures = append(v.Failures, RunFailure{Where: whereOf(r), File: r.File, Failure: f})
				}
			}
		case Unproven:
			for _, u := range out.Unproven {
				if len(v.Unproven) < maxFailures {
					v.Unproven = append(v.Unproven, RunDoubt{Where: whereOf(r), File: r.File, Doubt: u})
				}
			}
		}
	}

	if len(v.Failures) > 0 {
		v.Status, v.Runs, v.Unproven = NotMet, len(mine), nil
		return v, nil
	}
	v.Seeds = nil
	var silent []string
	for _, t := range rule.Check.Types().Vacuous {
		if t != "*" && !seen[t] {
			silent = append(silent, t)
		}
	}
	if len(silent) > 0 {
		v.Status, v.Unproven = CantRun, nil
		v.Reason = fmt.Sprintf(`never emitted in any run, so "never" and "at most" checks on it prove nothing: %s. If a correct build never emits it, add a positive control: a step in the scenario where it must happen, so its absence elsewhere counts`, strings.Join(silent, ", "))
		return v, nil
	}
	var unmatched []string
	for _, clause := range anchorOrder {
		if anchorTotals[clause] == 0 {
			unmatched = append(unmatched, clause)
		}
	}
	if len(unmatched) > 0 {
		v.Status, v.Unproven = CantRun, nil
		v.Reason = "never matched in any run: " + strings.Join(unmatched, "; ")
		return v, nil
	}
	v.Runs = len(mine)
	if len(v.Unproven) > 0 {
		v.Status = Doubted
		return v, nil
	}
	v.Status = Met
	return v, nil
}
