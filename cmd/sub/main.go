// Command sub checks, shows and runs routines outside Helm.
//
//	sub check [-plugins DIR] FILE.cue...       check routines against the adapters, warn
//	                                            on likely mistakes, fail on unformatted files
//	sub fmt [-w] FILE.cue...                   print each file formatted; -w rewrites it
//	sub say FILE.cue...                        print each routine in Subroutine's text form
//	sub run [-plugins DIR] [-arg k=v] FILE.cue [MORE.cue...]
//	                                            run the first routine; print what it gives
//	sub run 'wifi.scan › list.count'           a program in Subroutine's text form (package
//	                                            syntax): steps joined by › or >, label: value
//	                                            fills a param; prints what the last gives
//	sub try [-plugins DIR] [-arg k=v] FILE.cue [MORE.cue...]
//	                                            the same, but acts are only described
//	sub test [-plugins DIR] [-seeds N] TEST.cue ROUTINE.cue [MORE.cue...]
//	                                            rehearse against the test's twins in every
//	                                            situation and seed; judge its rules
//
// MORE files are routines the first may run. Adapters are the language's own parts and
// every executable in -plugins (see package host for the plugin contract); without it,
// $SUBROUTINE_PLUGINS, else ~/.local/share/subroutine/plugins.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/casaide/subroutine/compose"
	"github.com/casaide/subroutine/diag"
	"github.com/casaide/subroutine/host"
	"github.com/casaide/subroutine/parts"
	"github.com/casaide/subroutine/routine"
	"github.com/casaide/subroutine/suite"
	"github.com/casaide/subroutine/syntax"
)

func main() { os.Exit(cli(context.Background(), os.Args[1:], os.Stdout, os.Stderr)) }

type args map[string]any

func (a args) String() string { return fmt.Sprint(map[string]any(a)) }

func (a args) Set(s string) error {
	k, v, ok := strings.Cut(s, "=")
	if !ok {
		return fmt.Errorf("want name=value, got %q", s)
	}
	var x any
	if err := json.Unmarshal([]byte(v), &x); err != nil {
		x = v // a bare word is text
	}
	a[k] = x
	return nil
}

func cli(ctx context.Context, argv []string, stdout, stderr io.Writer) int {
	if len(argv) == 0 {
		fmt.Fprintln(stderr, "usage: sub check|fmt|say|run|try|test [flags] FILE.cue...")
		return 2
	}
	cmd := argv[0]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	plugins := fs.String("plugins", "", "folder of plugin executables")
	write := fs.Bool("w", false, "fmt: rewrite the files")
	raw := fs.Bool("raw", false, "run, try: print the result as compact JSON, one line (as when piped)")
	table := fs.Bool("table", false, "run, try: print lists of things as tables")
	seeds := fs.Int("seeds", 0, "test: seeds per situation (default: the file's, else 20)")
	a := args{}
	fs.Var(a, "arg", "a param, name=value (JSON, or a bare word as text); repeatable")
	if err := fs.Parse(argv[1:]); err != nil {
		return 2
	}
	files := fs.Args()
	if len(files) == 0 {
		fmt.Fprintln(stderr, "sub: no routine files")
		return 2
	}
	if cmd == "fmt" {
		return fmtFiles(files, *write, stdout, stderr)
	}
	if *plugins == "" {
		*plugins = defaultPlugins()
	}
	if cmd == "test" {
		return testFiles(ctx, files, *plugins, *seeds, stdout, stderr)
	}
	h, err := host.New(ctx, *plugins)
	if err != nil {
		fmt.Fprintln(stderr, "sub:", err)
		return 1
	}
	srcs := map[string][]byte{}
	var draft *compose.Draft // the first routine as a draft, for diagnostics; nil if it can't be one
	var line diag.Source
	var problems diag.List
	for i, f := range files {
		if i == 0 && isInline(f) && cmd != "check" {
			d, src, probs := syntax.Parse(h.Cat, f)
			src.Name = "inline"
			if len(probs) == 0 {
				d = givesLast(d)
			}
			draft, line, problems = &d, src, probs
			files[0] = "inline.cue"
			srcs["inline.cue"] = d.Source()
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(stderr, "sub:", err)
			return 1
		}
		srcs[filepath.Base(f)] = b
		if i == 0 {
			if d, err := compose.FromSource(b); err == nil {
				draft, line = &d, syntax.Print(h.Cat, d)
				line.Name = f
			}
		}
	}
	if len(problems) > 0 { // it can't be read: say where, before anything else
		diag.Render(stderr, line, problems, styleFor(stderr))
		return 1
	}
	if draft != nil && (cmd == "run" || cmd == "try") {
		problems = append(problems, diagnose(ctx, h, *draft)...)
		if len(problems.Errors()) > 0 {
			diag.Render(stderr, line, problems, styleFor(stderr))
			return 1
		}
	}
	set, err := h.LoadSet(srcs)
	if err != nil {
		fmt.Fprintln(stderr, "sub:", err)
		return 1
	}
	name, _ := routine.NameOf(srcs[filepath.Base(files[0])])
	first := set.Get(name)
	switch cmd {
	case "check":
		code := 0
		for _, f := range files {
			if b, err := routine.Format(srcs[filepath.Base(f)]); err == nil && string(b) != string(srcs[filepath.Base(f)]) {
				fmt.Fprintf(stderr, "sub: %s is not formatted (sub fmt -w %s)\n", f, f)
				code = 1
			}
		}
		for _, r := range set.All() {
			for _, w := range r.Lint() {
				fmt.Fprintf(stdout, "warn %s %s\n", r.Name, w)
			}
			fmt.Fprintf(stdout, "ok %s\n", r.Name)
		}
		return code
	case "say":
		for _, f := range files {
			d, err := compose.FromSource(srcs[filepath.Base(f)])
			if err != nil {
				fmt.Fprintf(stderr, "sub: %s: %v\n", f, err)
				return 1
			}
			fmt.Fprintln(stdout, syntax.Highlight(syntax.String(h.Cat, d), coloursFor(stdout)))
		}
		return 0
	case "run", "try":
		var caller routine.Caller = h
		var try *host.Try
		if cmd == "try" {
			try = h.Try()
			caller = try
		}
		v, err := first.Give(ctx, a, caller)
		if try != nil {
			for _, w := range try.Would {
				st := styleFor(stdout)
				verb, rest, _ := strings.Cut(w, " ")
				fmt.Fprintf(stdout, "%swould%s %s %s\n", st.Dim, st.Reset, syntax.Highlight(verb, coloursFor(stdout)), rest)
			}
		}
		if err != nil {
			if d, ok := failedAt(err); ok && draft != nil {
				diag.Render(stderr, line, diag.List{d}, styleFor(stderr))
				return 1
			}
			fmt.Fprintln(stderr, "sub:", err)
			return 1
		}
		if v != nil {
			show(stdout, v, *raw, *table)
		}
		return 0
	}
	fmt.Fprintf(stderr, "sub: no command %q\n", cmd)
	return 2
}

// fmtFiles prints each file formatted, or rewrites the ones that change.
func fmtFiles(files []string, write bool, stdout, stderr io.Writer) int {
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(stderr, "sub:", err)
			return 1
		}
		out, err := routine.Format(src)
		if err != nil {
			fmt.Fprintf(stderr, "sub: %s: %v\n", f, err)
			return 1
		}
		if !write {
			stdout.Write(out)
			continue
		}
		if string(out) != string(src) {
			if err := os.WriteFile(f, out, 0o644); err != nil {
				fmt.Fprintln(stderr, "sub:", err)
				return 1
			}
		}
	}
	return 0
}

// testFiles rehearses the routine a test file names and prints each rule's verdict, with
// the situation and seed of each failure so it can be replayed.
func testFiles(ctx context.Context, files []string, plugins string, seeds int, stdout, stderr io.Writer) int {
	if len(files) < 2 {
		fmt.Fprintln(stderr, "sub test: want TEST.cue ROUTINE.cue [MORE.cue...]")
		return 2
	}
	src, err := os.ReadFile(files[0])
	if err != nil {
		fmt.Fprintln(stderr, "sub:", err)
		return 1
	}
	s, err := suite.Parse(src)
	if err != nil {
		fmt.Fprintf(stderr, "sub: %s: %v\n", files[0], err)
		return 1
	}
	if seeds > 0 {
		s.Seeds = seeds
	}
	h, err := host.NewIn(ctx, plugins, parts.Real(), s.Manifests()...)
	if err != nil {
		fmt.Fprintln(stderr, "sub:", err)
		return 1
	}
	srcs := map[string][]byte{}
	for _, f := range files[1:] {
		b, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(stderr, "sub:", err)
			return 1
		}
		srcs[filepath.Base(f)] = b
	}
	set, err := h.LoadSet(srcs)
	if err != nil {
		fmt.Fprintln(stderr, "sub:", err)
		return 1
	}
	rep, err := s.Run(ctx, h.Cat, set)
	if err != nil {
		fmt.Fprintln(stderr, "sub:", err)
		return 1
	}
	st := styleFor(stdout)
	for _, v := range rep.Verdicts {
		col := st.Warn
		switch v.Status {
		case "pass":
			col = st.Green
		case "fail":
			col = st.Err
		}
		fmt.Fprintf(stdout, "%s%s%s %s%s%s: %s\n", col, v.Status, st.Reset, st.Bold, v.ID, st.Reset, v.Title)
		if v.Reason != "" {
			fmt.Fprintf(stdout, "  %s\n", v.Reason)
		}
		for i, f := range v.Failures {
			if i == 3 {
				fmt.Fprintf(stdout, "  %sand %d more%s\n", st.Dim, len(v.Failures)-3, st.Reset)
				break
			}
			fmt.Fprintf(stdout, "  %s%s seed %d%s: %s: %s\n", st.Blue, f.Scenario, f.Seed, st.Reset, f.Clause, f.Reason)
		}
	}
	fmt.Fprintf(stdout, "%s%d runs, %d rules%s\n", st.Dim, len(rep.Runs), len(rep.Verdicts), st.Reset)
	if !rep.Green() {
		return 1
	}
	return 0
}
