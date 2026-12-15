package routine

import (
	"context"
	"strings"
	"testing"
)

func TestBytesRoundTrip(t *testing.T) {
	src := driveCheck(t)
	b, err := load(t, string(src)).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != string(src) {
		t.Fatalf("round trip changed the file:\n%s", b)
	}
}

func TestSetDefaultKeepsComments(t *testing.T) {
	r := load(t, string(driveCheck(t)))
	if err := r.SetDefault("threshold", 95); err != nil {
		t.Fatal(err)
	}
	b, _ := r.Bytes()
	for _, want := range []string{"// Drive check:", "// Percent full", "threshold: int & >=50 & <=99 | *95"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("no %q in\n%s", want, b)
		}
	}
	f := volumes()
	if err := r.Run(context.Background(), nil, f); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 {
		t.Fatalf("calls %q", f.calls)
	}
}

func TestSetDefaultRefusesInvalid(t *testing.T) {
	r := load(t, string(driveCheck(t)))
	if err := r.SetDefault("threshold", 120); err == nil || !strings.Contains(err.Error(), "threshold") {
		t.Fatalf("error %v", err)
	}
	b, _ := r.Bytes()
	if string(b) != string(driveCheck(t)) {
		t.Fatalf("a refused edit changed the routine:\n%s", b)
	}
}

func TestSetStepValue(t *testing.T) {
	r := load(t, string(driveCheck(t)))
	if err := r.Set("steps.1.do.0.then.0.with.list", "Tech"); err != nil {
		t.Fatal(err)
	}
	if err := r.Set("steps.1.do.0.then.0.with.due", "2026-12-24"); err != nil {
		t.Fatal(err)
	}
	b, _ := r.Bytes()
	if !strings.Contains(string(b), `list: "Tech"`) || !strings.Contains(string(b), `due: "2026-12-24"`) {
		t.Fatalf("not set:\n%s", b)
	}
	if err := r.Set("steps.1.do.0.then.0.with.due", "Christmas"); err == nil || !strings.Contains(err.Error(), "due") {
		t.Fatalf("error %v", err)
	}
	if err := r.Set("steps.1.do.0.then.0.with.device", "bedroom"); err == nil {
		t.Fatal("set a param task.create does not have")
	}
}
