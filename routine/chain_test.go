package routine

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
)

// The presses Dominic makes on the phone: Recently added (one), then Play on the
// lounge TV with the first result. Saving keeps the device as a param.
var newest = []Press{
	{Verb: "media.latest", With: map[string]any{"limit": 1}, As: "new"},
	{Verb: "media.play", With: map[string]any{"id": "$new.media.0.id", "device": "lounge-tv"}},
}

func TestSaveChain(t *testing.T) {
	c := catalog(t)
	r, err := c.SaveChain("play-newest", "Play the newest", newest, map[string]string{"1.device": "device"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	golden, err := os.ReadFile("testdata/play-newest.cue")
	if os.Getenv("UPDATE") != "" {
		os.WriteFile("testdata/play-newest.cue", b, 0o644)
	} else if err != nil || string(b) != string(golden) {
		t.Fatalf("saved:\n%s\nwant (UPDATE=1 to write):\n%s", b, golden)
	}

	again, err := c.Load(b)
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{results: map[string]any{
		"media.latest": map[string]any{"kind": "media", "media": []any{map[string]any{"id": "f1"}}},
	}}
	if err := again.Run(context.Background(), nil, f); err != nil {
		t.Fatal(err)
	}
	want := []string{"media.latest map[limit:1]", "media.play map[device:lounge-tv id:f1]"}
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("calls %q", f.calls)
	}
	f.calls = nil
	if err := again.Run(context.Background(), map[string]any{"device": "kitchen"}, f); err == nil || len(f.calls) != 0 {
		t.Fatalf("ran on an unknown device: %v %q", err, f.calls)
	}
}

func TestSaveChainRefusesInvalid(t *testing.T) {
	bad := []Press{{Verb: "media.play", With: map[string]any{"id": "f1", "device": "kitchen"}}}
	if _, err := catalog(t).SaveChain("play", "Play", bad, nil); err == nil || !strings.Contains(err.Error(), "device") {
		t.Fatalf("error %v", err)
	}
	if _, err := catalog(t).SaveChain("play", "Play", newest, map[string]string{"1.colour": "c"}); err == nil {
		t.Fatal("promoted a param the press doesn't have")
	}
}
