package main

import (
	"context"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/casaide/subroutine/compose"
	"github.com/casaide/subroutine/diag"
	"github.com/casaide/subroutine/host"
	"github.com/casaide/subroutine/routine"
	"github.com/casaide/subroutine/syntax"
)

// diagnose finds what stops the draft running. When something does, the steps before the
// first problem are rehearsed (reads for real, acts only said), so the diagnostics can name
// what really came: the fields the items have, the names an answer holds.
func diagnose(ctx context.Context, h *host.Host, d compose.Draft) diag.List {
	ds := d.Diagnose(h.Cat, nil)
	if len(ds.Errors()) == 0 {
		return ds
	}
	first := len(d.Steps)
	for _, x := range ds.Errors() {
		top, _, _ := strings.Cut(x.Step, ".")
		if n, err := strconv.Atoi(top); err == nil && n < first {
			first = n
		}
	}
	if first == 0 {
		return ds
	}
	before := d
	before.Steps = d.Steps[:first]
	r, err := h.Load(before.Source())
	if err != nil {
		return ds
	}
	values := map[string]any{}
	run := routine.WithWatch(ctx, func(x routine.Seen) {
		if x.Err == nil {
			values[strings.TrimPrefix(x.Path, "steps.")] = x.Value
		}
	})
	r.Run(run, nil, h.Try())
	return d.Diagnose(h.Cat, d.Seen(values))
}

var failedRE = regexp.MustCompile(`(?:^|: )steps\.([0-9]+(?:\.[a-z]+\.[0-9]+)*): (.*)$`)

// failedAt is a run's failure as a diagnostic at its step, when it names one.
func failedAt(err error) (diag.Diagnostic, bool) {
	m := failedRE.FindStringSubmatch(err.Error())
	if m == nil {
		return diag.Diagnostic{}, false
	}
	return diag.Diagnostic{Severity: diag.Error, Code: "failed", Step: m[1], Field: "call",
		Message: m[2], Label: "failed here"}, true
}

// styleFor colours what goes to a terminal (or anywhere, with FORCE_COLOR=1), unless
// NO_COLOR says not to.
func styleFor(w io.Writer) diag.Style {
	if isTerminal(w) && os.Getenv("NO_COLOR") == "" {
		return diag.ANSI
	}
	return diag.Plain
}

func isTerminal(w io.Writer) bool {
	if f := os.Getenv("FORCE_COLOR"); f != "" && f != "0" {
		return true
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// coloursFor colours the one-line syntax where styleFor would colour diagnostics.
func coloursFor(w io.Writer) syntax.Colours {
	if styleFor(w) == diag.Plain {
		return syntax.Colours{}
	}
	return syntax.Colours{Verb: "\x1b[1;36m", Own: "\x1b[1;35m", Flow: "\x1b[1;33m", Name: "\x1b[1m",
		Ref: "\x1b[34m", Label: "\x1b[2m", Str: "\x1b[32m", Lit: "\x1b[35m", Punct: "\x1b[2m", Reset: "\x1b[0m"}
}
