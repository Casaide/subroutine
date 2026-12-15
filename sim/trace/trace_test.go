package trace

import (
	"bytes"
	"strings"
	"testing"
)

func TestRecorderNumbersEventsPerActor(t *testing.T) {
	var now int64 = 100
	r := NewRecorder(func() int64 { return now })
	a0 := r.Emit("phone", "msg.sent", map[string]any{"id": "m0"})
	r.Emit("mac", "msg.applied", map[string]any{"id": "m0"}, a0)
	now = 150
	a1 := r.Emit("phone", "msg.sent", map[string]any{"id": "m1"})

	if a1 != (Ref{"phone", 1}) {
		t.Fatalf("second phone event ref = %v", a1)
	}
	ev := r.Events()
	if len(ev) != 3 {
		t.Fatalf("got %d events", len(ev))
	}
	if ev[1].Seq != 1 || ev[1].Actor != "mac" || ev[1].Lseq != 0 || len(ev[1].Cause) != 1 || ev[1].Cause[0] != a0 {
		t.Fatalf("mac event = %+v", ev[1])
	}
	if ev[2].At != 150 {
		t.Fatalf("at = %d", ev[2].At)
	}
}

func TestRecorderNormalizesDataToJSONShapes(t *testing.T) {
	type vol struct {
		Label   string `json:"label"`
		Percent int    `json:"percent"`
	}
	r := NewRecorder(nil)
	r.Emit("sim", "volume.seen", map[string]any{"vol": vol{"Films", 94}})
	r.Emit("sim", "nothing", nil)
	ev := r.Events()
	got := ev[0].Data.(map[string]any)["vol"].(map[string]any)
	if got["label"] != "Films" || got["percent"] != float64(94) {
		t.Fatalf("data = %#v", got)
	}
	if m, ok := ev[1].Data.(map[string]any); !ok || len(m) != 0 {
		t.Fatalf("nil data should be {}, got %#v", ev[1].Data)
	}
}

func TestWriteThenParseRoundTrips(t *testing.T) {
	r := NewRecorder(func() int64 { return 7 })
	c := r.Emit("phone", "msg.sent", map[string]any{"id": "m0", "n": 1.5})
	r.Emit("mac", "msg.applied", map[string]any{"id": "m0"}, c)
	var buf bytes.Buffer
	if err := Write(&buf, r.Events()); err != nil {
		t.Fatal(err)
	}
	want := `{"v":1,"seq":0,"actor":"phone","lseq":0,"type":"msg.sent","data":{"id":"m0","n":1.5},"at":7}
{"v":1,"seq":1,"actor":"mac","lseq":0,"type":"msg.applied","data":{"id":"m0"},"cause":[["phone",0]],"at":7}
`
	if buf.String() != want {
		t.Fatalf("written\n%s\nwant\n%s", buf.String(), want)
	}
	back, err := Parse(buf.Bytes(), "t")
	if err != nil {
		t.Fatal(err)
	}
	if StrictHash(back) != StrictHash(r.Events()) {
		t.Fatal("hash changed over a round trip")
	}
}

func TestParseFollowsProofRules(t *testing.T) {
	// seq defaults to line order, data to {}, a cut-off last line is ignored, and
	// events are sorted by seq
	src := `{"v":1,"seq":1,"actor":"a","lseq":1,"type":"x.b"}
{"v":1,"seq":0,"actor":"a","lseq":0,"type":"x.a","data":{"k":1}}
{"v":1,"actor":"a","lseq":2,"type":"x.c"}
{"v":1,"actor":"a","ls`
	ev, err := Parse([]byte(src), "t")
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 3 || ev[0].Type != "x.a" || ev[1].Type != "x.b" || ev[2].Seq != 2 {
		t.Fatalf("events = %+v", ev)
	}
	if m := ev[1].Data.(map[string]any); len(m) != 0 {
		t.Fatalf("data = %v", m)
	}

	bad := map[string]string{
		`{"v":2,"actor":"a","lseq":0,"type":"x"}`:   "unsupported trace version 2",
		`{"v":1,"lseq":0,"type":"x"}`:               "needs type, actor and lseq",
		`{"v":1,"actor":"a","lseq":0.5,"type":"x"}`: "needs type, actor and lseq",
		"{\"v\":1,\"actor\":\"a\",\"lseq\":0,\"type\":\"x\"}\n{\"v\":1,\"actor\":\"a\",\"lseq\":0,\"type\":\"y\"}": "two events numbered 0",
		"nope\n{\"v\":1,\"actor\":\"a\",\"lseq\":0,\"type\":\"x\"}":                                                "t:1: not JSON",
	}
	for src, want := range bad {
		if _, err := Parse([]byte(src), "t"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err %v, want %q", src, err, want)
		}
	}
}

func TestCanonicalMatchesJavaScript(t *testing.T) {
	tenth := 0.1 // a variable, so Go doesn't add the constants exactly
	cases := []struct {
		in   any
		want string
	}{
		{map[string]any{"b": 1.0, "a": []any{true, nil, "x"}}, `{"a":[true,null,"x"],"b":1}`},
		{"<tag> &   \x01 \"q\" \\", `"<tag> & ` + " " + ` \u0001 \"q\" \\"`},
		{tenth + 2*tenth, "0.30000000000000004"},
		{1e21, "1e+21"},
		{1e-7, "1e-7"},
		{123456789012.0, "123456789012"},
		{-0.0, "0"},
	}
	for _, c := range cases {
		if got := Canonical(c.in); got != c.want {
			t.Errorf("Canonical(%#v) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestHashesMatchProof(t *testing.T) {
	// Values computed by proof's lib/traces.js on the same events.
	ev := mustParse(t, `{"v":1,"seq":0,"actor":"phone","lseq":0,"type":"msg.sent","data":{"id":"m0"}}
{"v":1,"seq":1,"actor":"mac","lseq":0,"type":"msg.applied","data":{"id":"m0"},"cause":[["phone",0]]}
{"v":1,"seq":2,"actor":"phone","lseq":1,"type":"msg.sent","data":{"id":"m1"}}`)
	if got := StrictHash(ev); got != goldenStrict {
		t.Errorf("strict hash %s, want %s", got, goldenStrict)
	}
	if got := CausalHash(ev); got != goldenCausal {
		t.Errorf("causal hash %s, want %s", got, goldenCausal)
	}
	// Interleaving across actors changes the strict hash only
	swapped := []Event{ev[0], ev[2], ev[1]}
	if CausalHash(swapped) != goldenCausal || StrictHash(swapped) == goldenStrict {
		t.Error("interleaving should change only the strict hash")
	}
}

func mustParse(t *testing.T, src string) []Event {
	t.Helper()
	ev, err := Parse([]byte(src), "t")
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

const (
	goldenStrict = "7e58210eb71e4cc51b6fc8f7b213ee22572b45d1441da2a15c09b95592e2de69"
	goldenCausal = "9b9ca003c867a26a9f9138ded7500eabce5f6d0d5c3c6ecee785650203dff44b"
)
