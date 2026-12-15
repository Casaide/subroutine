// Package plugin is for writing Subroutine plugins in Go. A plugin is a CUE manifest
// (its name, verbs, their params and results) and an answer to one call at a time:
// {"verb", "params"} as JSON in, the result as JSON out. The same Func runs inside a host's
// own process or, through Run, as an executable in a plugins folder; the standard plugins
// (package std) are written this way too, so nothing a host ships with is special.
package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Func is a plugin. Given args ["manifest"] it gives its manifest; otherwise it answers the
// job on stdin with its result as JSON.
type Func = func(ctx context.Context, stdin []byte, args ...string) ([]byte, error)

// ErrAway is what a plugin says when the thing it talks to can't be reached right now.
// Hosts carry on without it; as an executable it is exit 75 (EX_TEMPFAIL).
var ErrAway = errors.New("away")

// Away is ErrAway with a reason a person can read.
func Away(reason string) error { return fmt.Errorf("%w: %s", ErrAway, reason) }

// Verb answers one verb, given its params as they came.
type Verb func(ctx context.Context, params json.RawMessage) (any, error)

// New is a plugin from its manifest and a handler per verb.
func New(manifest []byte, verbs map[string]Verb) Func {
	return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return manifest, nil
		}
		var job struct {
			Verb   string          `json:"verb"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(stdin, &job); err != nil {
			return nil, fmt.Errorf("job: %w", err)
		}
		do, ok := verbs[job.Verb]
		if !ok {
			return nil, fmt.Errorf("no verb %s", job.Verb)
		}
		if len(job.Params) == 0 {
			job.Params = json.RawMessage(`{}`)
		}
		v, err := do(ctx, job.Params)
		if err != nil {
			return nil, err
		}
		return json.Marshal(v)
	}
}

// Run is a plugin as an executable: call it from main with os.Args[1:], os.Stdin,
// os.Stdout and os.Stderr, and exit with what it returns.
//
//	func main() { os.Exit(plugin.Run(dice, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
func Run(f Func, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var in []byte
	if len(args) == 0 && stdin != nil {
		b, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		in = b
	}
	out, err := f(context.Background(), in, args...)
	if err != nil {
		fmt.Fprintln(stderr, err)
		if errors.Is(err, ErrAway) {
			return 75
		}
		return 1
	}
	fmt.Fprintf(stdout, "%s\n", out)
	return 0
}
