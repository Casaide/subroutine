// Command demo records the README's terminal pictures: it builds sub, runs each scene's
// commands in examples/ with FORCE_COLOR=1, and draws what they printed as an SVG
// terminal in docs/. Run from the repo root: go run ./scripts/demo
package main

import (
	"bytes"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type scene struct {
	name, title string
	cmds        []string
}

var scenes = []scene{
	{"demo-oneliners", "sub run", []string{
		`sub run 'roll = rand.int from: 1 to: 6 > num.mul a: 10 b: $roll.value'`,
		`sub run -plugins plugins 'w = weather.now city: "Lisbon" > text.has a: $w.sky b: "clear"'`,
	}},
	{"demo-plugin", "a plugin in shell", []string{
		`tail -n 8 plugins/weather`,
		`sub run -plugins plugins 'weather.now city: "Lisbon"'`,
	}},
	{"demo-routines", "routines on routines", []string{
		`sub say -plugins plugins nearly-full.cue tidy.cue`,
		`sub run -plugins plugins -table -arg over=60 nearly-full.cue`,
		`sub try -plugins plugins -arg over=60 tidy.cue nearly-full.cue`,
	}},
	{"demo-diagnostics", "sub check", []string{
		`sub run -plugins plugins 'weather.now town: "Lisbon"'`,
	}},
	{"demo-rehearse", "sub test", []string{
		`sub test tidy.test.cue tidy.cue nearly-full.cue`,
		`sub test tidy.test.cue bugs/tidy.cue`,
	}},
}

// Boldly's palette, on its warm black.
const (
	void  = "#120D0B"
	bar   = "#1B1412"
	rule  = "#33261F"
	prose = "#EFE6DA"
	dim   = "#8A7A6C"
	terra = "#E8785A"
	amber = "#F2B33D"
	teal  = "#5CC8C0"
)

var ansi = []string{"#5A4C42", "#FF5C8A", "#8CC9A0", amber, "#9DB2D9", "#D9A0A6", teal, prose}

func main() {
	bin, err := os.MkdirTemp("", "sub-demo")
	must(err)
	defer os.RemoveAll(bin)
	build := exec.Command("go", "build", "-o", filepath.Join(bin, "sub"), "./cmd/sub")
	build.Stderr = os.Stderr
	must(build.Run())
	for _, s := range scenes {
		var lines []string
		for i, c := range s.cmds {
			if i > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, "\x1b[2m$ \x1b[0m\x1b[1m"+c+"\x1b[0m")
			cmd := exec.Command("sh", "-c", c)
			cmd.Dir = "examples"
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "FORCE_COLOR=1", "NO_COLOR=")
			out, _ := cmd.CombinedOutput()
			for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
				lines = append(lines, wrap(l)...)
			}
		}
		svg := draw(s.title, lines)
		must(os.WriteFile(filepath.Join("docs", s.name+".svg"), []byte(svg), 0o644))
		fmt.Println("docs/" + s.name + ".svg")
	}
}

// wrap breaks a long pseudo-code line at its › joins, so a picture stays readable.
func wrap(l string) []string {
	const width = 96
	visible := func(s string) int { return len([]rune(sgr.ReplaceAllString(s, ""))) }
	if visible(l) <= width {
		return []string{l}
	}
	seps := joinRE.FindAllStringIndex(l, -1)
	if len(seps) == 0 {
		return []string{l}
	}
	var out []string
	start, cut := 0, -1 // cut: the end of the last join that still fit
	for _, m := range seps {
		if visible(l[start:m[0]]) > width && cut > start {
			out = append(out, strings.TrimRight(l[start:cut], " "))
			l = l[:cut] + "    " + l[cut:]
			start = cut
			// indices after the insert shift by 4
			for i := range seps {
				if seps[i][0] >= cut {
					seps[i][0] += 4
					seps[i][1] += 4
				}
			}
			m = []int{m[0] + 4, m[1] + 4}
		}
		cut = m[1]
	}
	if visible(l[start:]) > width && cut > start {
		out = append(out, strings.TrimRight(l[start:cut], " "))
		start = cut
		l = l[:cut] + "    " + l[cut:]
	}
	return append(out, l[start:])
}

// joinRE is one › join, with whatever colour codes surround it.
var joinRE = regexp.MustCompile(`(?:\x1b\[[0-9;]*m)*›(?:\x1b\[[0-9;]*m)* `)

type run struct {
	text, fg    string
	bold, faint bool
}

var sgr = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

func parse(line string) []run {
	var out []run
	st := run{}
	last := 0
	for _, m := range sgr.FindAllStringSubmatchIndex(line, -1) {
		if m[0] > last {
			r := st
			r.text = line[last:m[0]]
			out = append(out, r)
		}
		last = m[1]
		codes := strings.Split(line[m[2]:m[3]], ";")
		for i := 0; i < len(codes); i++ {
			n, _ := strconv.Atoi(codes[i])
			switch {
			case n == 0:
				st = run{}
			case n == 1:
				st.bold = true
			case n == 2:
				st.faint = true
			case n == 22:
				st.bold, st.faint = false, false
			case n == 39:
				st.fg = ""
			case n >= 30 && n <= 37:
				st.fg = ansi[n-30]
			case n >= 90 && n <= 97:
				st.fg = ansi[n-90]
			case n == 38 && i+2 < len(codes) && codes[i+1] == "5":
				i += 2
			}
		}
	}
	if last < len(line) {
		r := st
		r.text = line[last:]
		out = append(out, r)
	}
	return out
}

const (
	charW = 8.43
	lineH = 19.0
	pad   = 18.0
	top   = 34.0
)

func draw(title string, lines []string) string {
	cols := 60
	for _, l := range lines {
		if n := len([]rune(sgr.ReplaceAllString(l, ""))); n > cols {
			cols = n
		}
	}
	w := float64(cols)*charW + 2*pad
	h := top + pad + float64(len(lines))*lineH
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s">`+"\n", w, h, w, h, html.EscapeString(title))
	fmt.Fprintf(&b, "<style>text{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,'DejaVu Sans Mono',monospace;font-size:14px;white-space:pre}.l{opacity:0;animation:in .25s ease-out forwards}@keyframes in{to{opacity:1}}@media (prefers-reduced-motion:reduce){.l{animation:none;opacity:1}}</style>\n")
	fmt.Fprintf(&b, `<rect width="%.0f" height="%.0f" rx="10" fill="%s" stroke="%s"/>`+"\n", w, h, void, rule)
	// title bar: a forward-cut bank, Boldly's 45° ends
	fmt.Fprintf(&b, `<path d="M0 10 A10 10 0 0 1 10 0 H%.0f A10 10 0 0 1 %.0f 10 V24 H0 Z" fill="%s"/>`+"\n", w-10, w, bar)
	for i, c := range []string{terra, amber, teal} {
		x := 16 + float64(i)*30
		fmt.Fprintf(&b, `<path d="M%.0f 8 H%.0f L%.0f 16 H%.0f Z" fill="%s"/>`+"\n", x, x+22, x+16, x-6, c)
	}
	fmt.Fprintf(&b, `<text x="%.0f" y="16.5" fill="%s" text-anchor="middle" style="font-size:12px">%s</text>`+"\n", w/2, dim, html.EscapeString(title))
	delay := 0.0
	for i, l := range lines {
		y := top + pad + float64(i)*lineH - 5
		if strings.HasPrefix(l, "\x1b[2m$ ") {
			delay += 0.6
		} else {
			delay += 0.05
		}
		fmt.Fprintf(&b, `<text class="l" style="animation-delay:%.2fs" x="%.0f" y="%.1f" xml:space="preserve">`, delay, pad, y)
		for _, r := range parse(l) {
			fg := prose
			if r.fg != "" {
				fg = r.fg
			}
			attrs := fmt.Sprintf(` fill="%s"`, fg)
			if r.bold {
				attrs += ` font-weight="700"`
			}
			if r.faint {
				attrs += ` fill-opacity="0.6"`
			}
			fmt.Fprintf(&b, `<tspan%s>%s</tspan>`, attrs, html.EscapeString(r.text))
		}
		b.WriteString("</text>\n")
	}
	b.WriteString("</svg>\n")
	return b.String()
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
