package sim

import (
	"context"
	"errors"
	"fmt"

	"github.com/casaide/subroutine/sim/check"
	"github.com/casaide/subroutine/sim/trace"
)

// Caller runs one verb: the world in a rehearsal, the real registry in use.
type Caller interface {
	Call(ctx context.Context, verb string, params map[string]any) (any, error)
}

// Program is anything a person can rehearse: a press chain, a routine, a plugin,
// an AI-written fix. It acts on the world only through caller, and records what
// it does to the recorder in ctx (trace.RecorderFrom), if there is one.
type Program interface {
	Run(ctx context.Context, caller Caller) error
}

// ProgramFunc is a Program written as a function.
type ProgramFunc func(ctx context.Context, caller Caller) error

// Run runs the function.
func (f ProgramFunc) Run(ctx context.Context, caller Caller) error { return f(ctx, caller) }

// Situation is a named scenario: which twins, in what starting state, and which
// faults when. Setup makes every choice through w.Rand, so a seed is one
// replayable run of it.
type Situation struct {
	Name  string // the scenario name traces and rules use: "tv-offline"
	Title string // what a person reads: "The TV goes offline mid-play"
	Setup func(w *World) error
}

// Options tune a rehearsal.
type Options struct {
	// Seeds to run every situation with. Default Seeds(20).
	Seeds []int
	// Mode orders events: check.Strict (the default, right for a simulation).
	Mode string
	// MaxCalls stops a run that has made this many calls as stuck. Default 10000.
	MaxCalls int
}

// Seeds returns the seeds 1 to n.
func Seeds(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

// Lane is the lane rehearsal runs are recorded on.
const Lane = "rehearse"

// Report is a rehearsal's outcome: every run with its trace, and every rule's
// verdict over all of them.
type Report struct {
	Runs     []check.Run
	Verdicts []check.Verdict
}

// Green is true when every rule was met. A gap, a rule that can't run or one
// left unproven is not green.
func (r Report) Green() bool {
	for _, v := range r.Verdicts {
		if v.Status != check.Met {
			return false
		}
	}
	return true
}

var errStuck = errors.New("stuck")

type limited struct {
	*World
	max   int
	stuck bool
}

func (l *limited) Call(ctx context.Context, verb string, params map[string]any) (any, error) {
	if l.Calls() >= l.max {
		l.stuck = true
		return nil, errStuck
	}
	return l.World.Call(ctx, verb, params)
}

// Rehearse runs p in every situation with every seed, each in a fresh world, and
// judges every rule over all the runs. An error means a situation couldn't be set
// up or a rule couldn't be judged at all; a program that fails, panics or never
// stops is a result, recorded in its run.
func Rehearse(ctx context.Context, p Program, situations []Situation, rules []check.Rule, opt Options) (Report, error) {
	if opt.Seeds == nil {
		opt.Seeds = Seeds(20)
	}
	if opt.Mode == "" {
		opt.Mode = check.Strict
	}
	if opt.MaxCalls == 0 {
		opt.MaxCalls = 10000
	}
	var rep Report
	for _, s := range situations {
		for _, seed := range opt.Seeds {
			run, err := rehearseOne(ctx, p, s, seed, opt.MaxCalls)
			if err != nil {
				return Report{}, err
			}
			rep.Runs = append(rep.Runs, run)
		}
	}
	for _, r := range rules {
		v, err := check.Judge(r, rep.Runs, opt.Mode)
		if err != nil {
			return Report{}, err
		}
		rep.Verdicts = append(rep.Verdicts, v)
	}
	return rep, nil
}

func rehearseOne(ctx context.Context, p Program, s Situation, seed, max int) (run check.Run, err error) {
	w := NewWorld(seed)
	if s.Setup != nil {
		if err := s.Setup(w); err != nil {
			return check.Run{}, fmt.Errorf("situation %s, seed %d: %w", s.Name, seed, err)
		}
	}
	run = check.Run{Scenario: s.Name, Seed: seed, Lane: Lane}
	l := &limited{World: w, max: max}
	func() {
		defer func() {
			if r := recover(); r != nil {
				run.Crashed = fmt.Sprintf("panic: %v", r)
			}
		}()
		p.Run(trace.WithRecorder(ctx, w.Recorder()), l)
	}()
	if l.stuck && run.Crashed == "" {
		run.Crashed = fmt.Sprintf("stuck: more than %d calls", max)
	}
	run.Events = w.Recorder().Events()
	return run, nil
}
