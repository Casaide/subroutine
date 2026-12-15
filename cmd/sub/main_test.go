package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, src string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func sub(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := cli(context.Background(), args, &out, &errb)
	return code, out.String(), errb.String()
}

// The CLI checks, shows and runs a script that calls a routine of its own.
func TestCLI(t *testing.T) {
	dir := t.TempDir()
	fact := write(t, dir, "fact.cue", `name: "fact", title: "Factorial", params: n: number, steps: [
	{if: {value: "$n", op: "<=", than: 1}, then: [{give: 1}]},
	{call: "num.sub", with: {a: "$n", b: 1}, as: "m"},
	{run: "fact", with: {n: "$m.value"}, as: "f"},
	{call: "num.mul", with: {a: "$n", b: "$f"}, as: "r"},
	{give: "$r.value"},
]`)
	if code, _, errs := sub(t, "check", fact); code != 1 || !strings.Contains(errs, "not formatted") {
		t.Errorf("check unformatted = %d %q", code, errs)
	}
	if code, _, errs := sub(t, "fmt", "-w", fact); code != 0 {
		t.Errorf("fmt = %d %q", code, errs)
	}
	if code, out, errs := sub(t, "check", fact); code != 0 || out != "ok fact\n" {
		t.Errorf("check = %d %q %q", code, out, errs)
	}
	if code, out, _ := sub(t, "say", fact); code != 0 || out != "title \"Factorial\" › takes n › flow.if $n <= 1 { flow.give 1 } › m = num.sub a: $n b: 1 › f = my.fact n: $m.value › r = num.mul a: $n b: $f › flow.give $r.value\n" {
		t.Errorf("say = %d %q", code, out)
	}
	if code, out, errs := sub(t, "run", "-arg", "n=6", fact); code != 0 || out != "720\n" {
		t.Errorf("run = %d %q %q", code, out, errs)
	}
	unread := write(t, dir, "unread.cue", "name:  \"unread\"\ntitle: \"U\"\nsteps: [{call: \"num.add\", with: {a: 1, b: 2}, as: \"x\"}, {give: 3}]\n")
	if code, out, errs := sub(t, "check", unread); code != 0 || out != "warn unread steps.0: $x is never read\nok unread\n" {
		t.Errorf("check unread = %d %q %q", code, out, errs)
	}
	bad := write(t, dir, "bad.cue", `name: "bad", title: "Bad", steps: [{call: "num.add", with: {a: "two", b: 1}}]`)
	if code, _, errs := sub(t, "check", bad); code != 1 || errs == "" {
		t.Errorf("check bad = %d %q", code, errs)
	}
}

// sub test rehearses a routine against its test file and fails when a rule breaks.
func TestCLITest(t *testing.T) {
	dir := t.TempDir()
	good, _ := os.ReadFile("../../suite/testdata/tidy.cue")
	routineFile := write(t, dir, "tidy.cue", string(good))
	testSrc, _ := os.ReadFile("../../suite/testdata/tidy.test.cue")
	testFile := write(t, dir, "tidy.test.cue", string(testSrc))
	code, out, errs := sub(t, "test", "-seeds", "3", testFile, routineFile)
	if code != 0 || !strings.Contains(out, "pass leaves-room: Never cleans a disk that has room") || !strings.HasSuffix(out, "9 runs, 3 rules\n") {
		t.Errorf("test = %d\n%s%s", code, out, errs)
	}
	bad := write(t, dir, "tidy.cue", strings.Replace(string(good), `than: "$over"`, `than: 30`, 1))
	code, out, _ = sub(t, "test", "-seeds", "3", testFile, bad)
	if code != 1 || !strings.Contains(out, "fail leaves-room") || !strings.Contains(out, "all-fine seed 1: never volume.cleaned {id: system}: matching event") {
		t.Errorf("test bad = %d\n%s", code, out)
	}
}

// A program can be written inline, as presses: each verb goes in as its key would in the
// composer (fed what came before), name=value fills a blank, and what the last gives is
// printed. Plugins come from $SUBROUTINE_PLUGINS by default.
func TestInline(t *testing.T) {
	t.Setenv("SUBROUTINE_PLUGINS", t.TempDir())
	if code, out, errs := sub(t, "run", "num.add a: 2 b: 3"); code != 0 || out != `{"value":5}`+"\n" {
		t.Errorf("one verb = %d %q %q", code, out, errs)
	}
	if code, out, errs := sub(t, "run", "list.count [1, 2, 3]"); code != 0 || out != `{"count":3}`+"\n" {
		t.Errorf("a list = %d %q %q", code, out, errs)
	}
	if code, out, errs := sub(t, "run", "p = rand.pick in: [7] › num.add a: $p.value b: 1"); code != 0 || !strings.Contains(out, `8`) {
		t.Errorf("a chain = %d %q %q", code, out, errs)
	}
	if code, _, errs := sub(t, "run", "nothing.here"); code == 0 || !strings.Contains(errs, "nothing.here") {
		t.Errorf("an unknown verb = %d %q", code, errs)
	}
}

// A fake wifi plugin, for the diagnostics to read real items from.
const fakeWifi = `#!/bin/sh
if [ "$1" = manifest ]; then cat <<'END'
name: "wifi"
version: "0.1.0"
verbs: "wifi.scan": {tier: "read", shape: "list", result: "wifi", items: "networks", params: {}}
entities: wifi: {label: "ssid"}
END
exit 0; fi
cat >/dev/null
echo '{"networks":[{"ssid":"Casa","rssi":-50,"channel":"36"},{"ssid":"Next door","rssi":-70,"channel":"6"}]}'
`

// What stops a program running is said like a compiler says it: where (under the line as
// written), what it takes, what the items really have, and how to fix it.
func TestDiagnostics(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "wifi"), []byte(fakeWifi), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUBROUTINE_PLUGINS", dir)
	code, _, errs := sub(t, "run", "around = wifi.scan > list.sort in: $around")
	if code != 1 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	for _, want := range []string{
		"error[missing-param]: list.sort needs param `field` (text)",
		"1 | around = wifi.scan > list.sort in: $around",
		"  |                      ^^^^^^^^^",
		"list.sort takes: in (a list), field (text), desc? (true or false)",
		"the items of $around.networks have: rssi, channel, ssid",
		"help: add field: rssi",
		"error[wrong-type]: `in` takes a list, and `$around` is the whole answer of wifi.scan",
		"help: write in: $around.networks",
	} {
		if !strings.Contains(errs, want) {
			t.Errorf("missing %q in\n%s", want, errs)
		}
	}
	// A misspelt param says which it meant.
	_, _, errs = sub(t, "run", "wifi.scan > list.sort feild: rssi")
	if !strings.Contains(errs, "error[unknown-param]: list.sort has no param `feild`") || !strings.Contains(errs, "help: did you mean `field`? write field: rssi") {
		t.Errorf("misspelt param:\n%s", errs)
	}
	// A name nothing gave says which step to name.
	_, _, errs = sub(t, "run", "wifi.scan > list.count in: $networks")
	if !strings.Contains(errs, "there is no `$networks` here") || !strings.Contains(errs, "name the step that gives it, then read its networks: around = wifi.scan") {
		t.Errorf("unnamed:\n%s", errs)
	}
	// What can't be read says where.
	_, _, errs = sub(t, "run", "wifi.scan > flow.if $x {")
	if !strings.Contains(errs, "error[syntax]") || !strings.Contains(errs, "1 | wifi.scan > flow.if $x {") {
		t.Errorf("syntax:\n%s", errs)
	}
	// A misspelt verb too.
	_, _, errs = sub(t, "run", "wifi.scna")
	if !strings.Contains(errs, "help: use wifi.scan") {
		t.Errorf("misspelt verb:\n%s", errs)
	}
	// Fixed, it runs; piped, the answer is JSON.
	if code, out, errs := sub(t, "run", "wifi.scan > list.sort field: rssi desc: true > list.first"); code != 0 || !strings.Contains(out, `"Casa"`) {
		t.Errorf("fixed = %d %q %q", code, out, errs)
	}
}

// The one-liner Dominic runs: name=value args, the list fed from the step before.
func TestOneLinerNameEqualsValue(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "wifi"), []byte(fakeWifi), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUBROUTINE_PLUGINS", dir)
	code, out, errs := sub(t, "run", "-raw", "wifi.scan > list.sort field=rssi desc=true > list.first n=1")
	if code != 0 || !strings.Contains(out, `"Casa"`) || strings.Contains(out, "Next door") {
		t.Fatalf("exit %d: %q %s", code, out, errs)
	}
}

// Dominic's Strongest Wi-Fi as one line: op=> needs no quotes, and > after = isn't a chain.
func TestOneLinerWhereOp(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "wifi"), []byte(fakeWifi), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUBROUTINE_PLUGINS", dir)
	for _, line := range []string{
		"wifi.scan > list.where field=rssi op=> value=-60 > list.sort field=rssi desc=true",
		`wifi.scan > list.where field=rssi op=">" value=-60 > list.sort field=rssi desc=true`,
		`wifi.scan › list.where field: rssi op: ">" value: -60 › list.sort field: rssi desc: true`,
	} {
		code, out, errs := sub(t, "run", "-raw", line)
		if code != 0 || !strings.Contains(out, `"Casa"`) || strings.Contains(out, "Next door") {
			t.Errorf("%s\nexit %d: %q %s", line, code, out, errs)
		}
	}
}

// Dominic's chain ending in a map step: map.get is fed list.first's answer.
func TestOneLinerFeedsMap(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "wifi"), []byte(fakeWifi), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUBROUTINE_PLUGINS", dir)
	code, out, errs := sub(t, "run", "-raw", "wifi.scan > list.where field=rssi op=> value=-70 > list.sort field=rssi desc=true > list.first > map.get key=items")
	if code != 0 || !strings.Contains(out, `"Casa"`) || strings.Contains(out, "Next door") {
		t.Fatalf("exit %d: %q %s", code, out, errs)
	}
	t.Log(out)
	code, out, errs = sub(t, "run", "-raw", "wifi.scan > list.sort field=rssi desc=true > list.get at=0 > map.get key=ssid")
	if code != 0 || !strings.Contains(out, `"Casa"`) {
		t.Fatalf("exit %d: %q %s", code, out, errs)
	}
	t.Log(out)
}

// FORCE_COLOR=1 prints as a terminal would, for recording demos and CI logs.
func TestForceColor(t *testing.T) {
	if _, out, _ := sub(t, "run", "list.count in: [1, 2]"); strings.Contains(out, "\x1b[") {
		t.Fatalf("piped output is coloured: %q", out)
	}
	t.Setenv("FORCE_COLOR", "1")
	if _, out, _ := sub(t, "run", "list.count in: [1, 2]"); !strings.Contains(out, "\x1b[") || !strings.Contains(out, "\n  ") {
		t.Fatalf("FORCE_COLOR output = %q", out)
	}
	t.Setenv("FORCE_COLOR", "0")
	if _, out, _ := sub(t, "run", "list.count in: [1, 2]"); strings.Contains(out, "\x1b[") {
		t.Fatalf("FORCE_COLOR=0 output is coloured: %q", out)
	}
}

// A bare $ after an unnamed step is answered with a fix that reads the whole result.
func TestBareDollarFix(t *testing.T) {
	_, _, errs := sub(t, "run", "rand.int from: 1 to: 6 > num.mul a: 10 b: $")
	if !strings.Contains(errs, "name the step that gives it, then read it: int = rand.int › … b: $int") {
		t.Fatalf("errs = %q", errs)
	}
}

// The README's examples keep working: the routines check, tidy's rehearsal is green, and
// the broken tidy is caught.
func TestExamples(t *testing.T) {
	ex := filepath.Join("..", "..", "examples")
	plugins := filepath.Join(ex, "plugins")
	at := func(f string) string { return filepath.Join(ex, f) }
	if code, out, errs := sub(t, "check", "-plugins", plugins, at("nearly-full.cue"), at("tidy.cue")); code != 0 {
		t.Fatalf("check = %d %q %q", code, out, errs)
	}
	if code, out, errs := sub(t, "test", at("tidy.test.cue"), at("tidy.cue"), at("nearly-full.cue")); code != 0 {
		t.Fatalf("test = %d %q %q", code, out, errs)
	}
	if code, out, _ := sub(t, "test", at("tidy.test.cue"), at("bugs/tidy.cue")); code != 1 || !strings.Contains(out, "fail leaves-room") {
		t.Fatalf("the broken tidy passed: %q", out)
	}
}

// The Go example plugin builds, joins a plugins folder like any executable, and says it's
// away on a machine with no battery.
func TestGoExamplePlugin(t *testing.T) {
	plugins := t.TempDir()
	build := exec.Command("go", "build", "-o", filepath.Join(plugins, "battery"), "../../examples/go/battery")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	sys := t.TempDir()
	t.Setenv("BATTERY_ROOT", sys)
	if code, _, errs := sub(t, "run", "-plugins", plugins, "battery.list"); code == 0 || !strings.Contains(errs, "no battery here") {
		t.Fatalf("no battery = %d %q", code, errs)
	}
	os.MkdirAll(filepath.Join(sys, "BAT0"), 0o755)
	os.WriteFile(filepath.Join(sys, "BAT0", "capacity"), []byte("81\n"), 0o644)
	os.WriteFile(filepath.Join(sys, "BAT0", "status"), []byte("Charging\n"), 0o644)
	if code, out, errs := sub(t, "run", "-raw", "-plugins", plugins, "battery.list > list.count"); code != 0 || !strings.Contains(out, `"count":1`) {
		t.Fatalf("one battery = %d %q %q", code, out, errs)
	}
}
