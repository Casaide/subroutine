package host

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/casaide/subroutine/parts"
)

// disks is a CLI plugin in a few lines of shell: a manifest, a read and an act.
const disks = `#!/bin/sh
if [ "$1" = manifest ]; then cat <<'M'
name: "disks", version: "0.1.0"
entities: volume: {label: "label", fields: percent: {kind: "percent", name: "full"}}
verbs: {
	"volume.list": {tier: "read", result: "volume", shape: "list", items: "volumes", params: {}}
	"volume.clean": {tier: "act", item: "id", params: id: string}
}
M
exit 0; fi
read job
case "$job" in
*volume.list*) echo '{"volumes":[{"id":"a","label":"Films","percent":94},{"id":"b","label":"System","percent":40}]}' ;;
*volume.clean*) echo "$job" >> "$(dirname "$0")/acts.log"; echo '{}' ;;
esac
`

const nearlyFull = `name: "nearly-full", title: "Nearly full", steps: [
	{call: "volume.list", as: "v"},
	{call: "list.where", with: {in: "$v.volumes", field: "percent", op: ">", value: 90}, as: "full"},
	{each: "$full.items", as: "vol", do: [{call: "volume.clean", with: {id: "$vol.id"}}]},
	{call: "list.count", with: {in: "$full.items"}, as: "n"},
	{give: "$n.count"},
]`

func setup(t *testing.T) (*Host, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "disks"), []byte(disks), 0o755); err != nil {
		t.Fatal(err)
	}
	h, err := New(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return h, dir
}

// A host loads the language's own parts and the plugins in a folder, and runs a routine
// over both.
func TestRun(t *testing.T) {
	h, dir := setup(t)
	r, err := h.Load([]byte(nearlyFull))
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Give(context.Background(), nil, h)
	if err != nil || fmt.Sprint(got) != "1" {
		t.Fatalf("gave %v, %v", got, err)
	}
	acts, _ := os.ReadFile(filepath.Join(dir, "acts.log"))
	if !strings.Contains(string(acts), `"id":"a"`) {
		t.Errorf("acts: %s", acts)
	}
}

// A try reads for real and only says what it would do.
func TestTry(t *testing.T) {
	h, dir := setup(t)
	r, _ := h.Load([]byte(nearlyFull))
	try := h.Try()
	got, err := r.Give(context.Background(), nil, try)
	if err != nil || fmt.Sprint(got) != "1" {
		t.Fatalf("gave %v, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "acts.log")); err == nil {
		t.Error("a try acted")
	}
	if len(try.Would) != 1 || !strings.Contains(try.Would[0], "volume.clean") {
		t.Errorf("would: %q", try.Would)
	}
}

// Time and chance come from the world the host is given: the real one by default.
func TestWorld(t *testing.T) {
	at := time.Date(2026, 12, 12, 16, 30, 0, 0, time.UTC)
	h, err := NewIn(context.Background(), "", parts.World{Now: func() time.Time { return at }, Int: func(lo, hi int) int { return lo }})
	if err != nil {
		t.Fatal(err)
	}
	r, err := h.Load([]byte(`name: "hour", title: "Hour", steps: [{call: "time.now", as: "t"}, {give: "$t.hour"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if v, err := r.Give(context.Background(), nil, h); err != nil || fmt.Sprint(v) != "16" {
		t.Errorf("hour = %v, %v", v, err)
	}
	if h, err := New(context.Background(), ""); err != nil {
		t.Fatal(err)
	} else if _, ok := h.Cat.Verb("rand.pick"); !ok {
		t.Error("the real world has no rand")
	}
}

// -plugins ./plugins works as well as an absolute path.
func TestRelativePluginDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugins", "disks"), []byte(disks), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	h, err := New(context.Background(), "plugins")
	if err != nil {
		t.Fatal(err)
	}
	r, err := h.Load([]byte(nearlyFull))
	if err != nil {
		t.Fatal(err)
	}
	if v, err := r.Give(context.Background(), nil, h); err != nil || fmt.Sprint(v) != "1" {
		t.Fatalf("give = %v, %v", v, err)
	}
}
