// Package host runs the language outside Helm: the language's own parts, and adapters as
// CLI plugins in a folder (an executable that prints its CUE manifest for `<plugin>
// manifest`, and otherwise reads {"verb", "params"} as JSON on stdin and writes its result
// as JSON). Any Go program can host routines this way, and the CLI is one such program.
package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/casaide/subroutine/plugin"
	"github.com/casaide/subroutine/routine"
	"github.com/casaide/subroutine/std"
)

// ErrAway is an adapter that can't be reached now (a plugin that exits 75, or a Func
// that returns plugin.ErrAway).
var ErrAway = plugin.ErrAway

// Host is a catalog over the parts and a folder of plugins, and the Caller that runs them.
type Host struct {
	Cat     *routine.Catalog
	Timeout time.Duration // per call; 30 s when zero

	funcs   map[string]std.Func
	plugins map[string]string // name -> executable
}

// New loads the language's parts, time and chance from the real world, and every
// executable in dir ("" for none) as a plugin.
func New(ctx context.Context, dir string) (*Host, error) { return NewIn(ctx, dir, std.Real()) }

// NewIn is New with time and chance from w: a fixed clock, a seeded source. Extra
// manifests join the catalog for checking; calls to their verbs need With.
func NewIn(ctx context.Context, dir string, w std.World, extra ...[]byte) (*Host, error) {
	h := &Host{funcs: std.Plugins(), plugins: map[string]string{}}
	maps.Copy(h.funcs, std.Effects(w))
	var manifests [][]byte
	for _, name := range sortedKeys(h.funcs) {
		m, err := h.funcs[name](ctx, nil, "manifest")
		if err != nil {
			return nil, err
		}
		manifests = append(manifests, m)
	}
	if dir != "" {
		// plugins run in their own folder, so a relative one is made absolute first
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		dir = abs
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			info, err := e.Info()
			if err != nil || e.IsDir() || info.Mode()&0o111 == 0 {
				continue
			}
			path := filepath.Join(dir, e.Name())
			m, err := h.exec(ctx, path, nil, "manifest")
			if err != nil {
				return nil, fmt.Errorf("plugin %s manifest: %w", e.Name(), err)
			}
			h.plugins[e.Name()] = path
			manifests = append(manifests, m)
		}
	}
	manifests = append(manifests, extra...)
	cat, err := routine.NewCatalog(routine.Facts{}, manifests...)
	if err != nil {
		return nil, err
	}
	h.Cat = cat
	return h, nil
}

// With is the host with funcs answering for the adapters they name, in place of its own:
// the same catalog, other hands. It is cheap, for a host per rehearsal.
func (h *Host) With(funcs map[string]std.Func) *Host {
	c := *h
	c.funcs = maps.Clone(h.funcs)
	maps.Copy(c.funcs, funcs)
	return &c
}

// Load checks a routine against the host's catalog.
func (h *Host) Load(src []byte) (*routine.Routine, error) { return h.Cat.Load(src) }

// LoadSet checks routines that may run each other, by file name.
func (h *Host) LoadSet(srcs map[string][]byte) (*routine.Set, error) { return h.Cat.LoadSet(srcs) }

// Call runs one verb on whichever adapter offers it. It is a routine.Caller.
func (h *Host) Call(ctx context.Context, verb string, params map[string]any) (any, error) {
	owner, ok := h.Cat.Owner(verb)
	if !ok {
		return nil, fmt.Errorf("no adapter offers %s", verb)
	}
	if params == nil {
		params = map[string]any{}
	}
	job, err := json.Marshal(map[string]any{"verb": verb, "params": params})
	if err != nil {
		return nil, err
	}
	var out []byte
	if fn, ok := h.funcs[owner.Adapter]; ok {
		out, err = fn(ctx, job)
	} else if path, ok := h.plugins[owner.Adapter]; ok {
		out, err = h.exec(ctx, path, job)
	} else {
		return nil, fmt.Errorf("adapter %s is not here", owner.Adapter)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", verb, err)
	}
	var v any
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, fmt.Errorf("%s: answer is not JSON: %w", verb, err)
	}
	return v, nil
}

func (h *Host) exec(ctx context.Context, path string, stdin []byte, args ...string) ([]byte, error) {
	timeout := h.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = filepath.Dir(path)
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return nil, fmt.Errorf("timed out after %s", timeout)
	case errors.As(err, &exit) && exit.ExitCode() == 75:
		return nil, fmt.Errorf("%w: %s", ErrAway, strings.TrimSpace(stderr.String()))
	case err != nil:
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// Try is the host as a rehearsal: reads run for real, acts are only described in Would.
func (h *Host) Try() *Try { return &Try{h: h} }

// Try runs reads and describes acts.
type Try struct {
	h     *Host
	Would []string // each act it would have done, in order
}

func (t *Try) Call(ctx context.Context, verb string, params map[string]any) (any, error) {
	if vb, ok := t.h.Cat.Verb(verb); ok && vb.Tier == "act" {
		b, _ := json.Marshal(params)
		t.Would = append(t.Would, verb+" "+string(b))
		return map[string]any{}, nil
	}
	return t.h.Call(ctx, verb, params)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return slices.Clip(out)
}
