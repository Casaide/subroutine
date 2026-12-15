// Package trace records and reads event traces in proof's trace v1 format
// (github.com/Drache93/proof, docs/spec.md section 1): one JSON object per line,
// each naming the actor it happened on, its order on that actor and what caused
// it. A trace Helm writes can be checked by proof, and a trace proof's tools write
// can be checked here.
package trace

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// Version is the trace format version this package reads and writes.
const Version = 1

// Ref names one event: its actor and its order on that actor.
type Ref struct {
	Actor string
	Lseq  int
}

// MarshalJSON writes a ref as proof does: ["actor", lseq].
func (r Ref) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{r.Actor, r.Lseq})
}

// UnmarshalJSON reads ["actor", lseq].
func (r *Ref) UnmarshalJSON(b []byte) error {
	var pair []json.RawMessage
	if err := json.Unmarshal(b, &pair); err != nil || len(pair) != 2 {
		return fmt.Errorf("a cause is [actor, lseq]")
	}
	if err := json.Unmarshal(pair[0], &r.Actor); err != nil {
		return fmt.Errorf("a cause is [actor, lseq]")
	}
	if err := json.Unmarshal(pair[1], &r.Lseq); err != nil {
		return fmt.Errorf("a cause is [actor, lseq]")
	}
	return nil
}

// Event is one line of a trace. Data holds plain JSON values: maps, slices,
// strings, float64, bool and nil.
type Event struct {
	V     int    `json:"v"`
	Seq   int    `json:"seq"`
	Actor string `json:"actor"`
	Lseq  int    `json:"lseq"`
	Type  string `json:"type"`
	Data  any    `json:"data"`
	Cause []Ref  `json:"cause,omitempty"`
	At    int64  `json:"at,omitempty"`
}

// Ref returns the ref other events use to name this one as a cause.
func (e Event) Ref() Ref { return Ref{e.Actor, e.Lseq} }

// Recorder collects events in the order they happen. It is safe to use from
// several goroutines; seq is the order Emit was called in.
type Recorder struct {
	mu     sync.Mutex
	clock  func() int64
	events []Event
	lseqs  map[string]int
}

// NewRecorder returns a recorder whose events take their time from clock, in
// milliseconds: virtual in a simulation, wall clock otherwise. A nil clock
// leaves time out.
func NewRecorder(clock func() int64) *Recorder {
	return &Recorder{clock: clock, lseqs: map[string]int{}}
}

// Emit records one event and returns its ref, to pass as a cause of a later one.
// data is any value that encodes as JSON; it is stored in JSON's shapes, so a
// check reads it exactly as it would read the written trace.
func (r *Recorder) Emit(actor, typ string, data any, cause ...Ref) Ref {
	norm := Normalize(data)
	if norm == nil {
		norm = map[string]any{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	lseq, seen := r.lseqs[actor]
	if seen {
		lseq++
	}
	r.lseqs[actor] = lseq
	e := Event{V: Version, Seq: len(r.events), Actor: actor, Lseq: lseq, Type: typ, Data: norm}
	if len(cause) > 0 {
		e.Cause = slices.Clone(cause)
	}
	if r.clock != nil {
		e.At = r.clock()
	}
	r.events = append(r.events, e)
	return e.Ref()
}

// Events returns a copy of every event recorded so far, in seq order.
func (r *Recorder) Events() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.events)
}

// Normalize turns any value that encodes as JSON into JSON's shapes: maps,
// slices, strings, float64, bool and nil. A value that can't be encoded is kept
// as proof keeps it: {"__unencodable": reason}.
func Normalize(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{"__unencodable": err.Error()}
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return map[string]any{"__unencodable": err.Error()}
	}
	return out
}

// Write writes events as NDJSON, one line each.
func Write(w io.Writer, events []Event) error {
	var buf bytes.Buffer
	for _, e := range events {
		line, err := encode(e)
		if err != nil {
			return err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	_, err := w.Write(buf.Bytes())
	return err
}

func encode(e Event) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(e); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// Error is a trace that can't be read.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

type wire struct {
	V     *json.Number    `json:"v"`
	Seq   *json.Number    `json:"seq"`
	Actor *string         `json:"actor"`
	Lseq  *json.Number    `json:"lseq"`
	Type  *string         `json:"type"`
	Data  json.RawMessage `json:"data"`
	Cause []Ref           `json:"cause"`
	At    *json.Number    `json:"at"`
}

// Parse reads a trace as proof does: blank lines are skipped, a cut-off last
// line is ignored (the trace may still be being written), seq defaults to the
// event's position, data to {}, and events come back sorted by seq. file names
// the trace in errors.
func Parse(src []byte, file string) ([]Event, error) {
	lines := strings.Split(string(src), "\n")
	var events []Event
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		var w wire
		dec := json.NewDecoder(strings.NewReader(line))
		dec.UseNumber()
		if err := dec.Decode(&w); err != nil || dec.More() {
			if restBlank(lines[i+1:]) {
				continue
			}
			return nil, &Error{fmt.Sprintf("%s:%d: not JSON", file, i+1)}
		}
		if v, ok := whole(w.V); !ok || v != Version {
			got := "undefined"
			if w.V != nil {
				got = w.V.String()
			}
			return nil, &Error{fmt.Sprintf("%s:%d: unsupported trace version %s", file, i+1, got)}
		}
		lseq, ok := whole(w.Lseq)
		if w.Type == nil || w.Actor == nil || !ok {
			return nil, &Error{fmt.Sprintf("%s:%d: an event needs type, actor and lseq", file, i+1)}
		}
		e := Event{V: Version, Actor: *w.Actor, Lseq: lseq, Type: *w.Type, Cause: w.Cause}
		e.Data = map[string]any{}
		if len(w.Data) > 0 {
			if err := json.Unmarshal(w.Data, &e.Data); err != nil {
				return nil, &Error{fmt.Sprintf("%s:%d: not JSON", file, i+1)}
			}
		}
		if seq, ok := whole(w.Seq); ok {
			e.Seq = seq
		} else {
			e.Seq = len(events)
		}
		if w.At != nil {
			if f, err := w.At.Float64(); err == nil {
				e.At = int64(f)
			}
		}
		events = append(events, e)
	}
	sort.SliceStable(events, func(a, b int) bool { return events[a].Seq < events[b].Seq })
	seen := map[Ref]bool{}
	for _, e := range events {
		if seen[e.Ref()] {
			return nil, &Error{fmt.Sprintf("%s: %s has two events numbered %d", file, e.Actor, e.Lseq)}
		}
		seen[e.Ref()] = true
	}
	return events, nil
}

func restBlank(lines []string) bool {
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			return false
		}
	}
	return true
}

func whole(n *json.Number) (int, bool) {
	if n == nil {
		return 0, false
	}
	f, err := n.Float64()
	if err != nil || f != math.Trunc(f) || math.Abs(f) > 1<<53 {
		return 0, false
	}
	return int(f), true
}

// StrictHash is SHA-256 over every event in seq order, leaving out seq, time and
// cause links. Same seed, same strict hash: it only means something for
// simulated runs.
func StrictHash(events []Event) string {
	h := sha256.New()
	for _, e := range events {
		h.Write([]byte(hashed(e, e.Lseq) + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// CausalHash is a SHA-256 per actor over its events in lseq order, then a SHA-256
// over those, sorted by actor. Interleaving across actors doesn't change it, so a
// real run can be compared with a simulated one.
func CausalHash(events []Event) string {
	by := map[string][]Event{}
	for _, e := range events {
		by[e.Actor] = append(by[e.Actor], e)
	}
	actors := make([]string, 0, len(by))
	for a := range by {
		actors = append(actors, a)
	}
	sort.Strings(actors)
	per := make([]string, len(actors))
	for i, a := range actors {
		list := by[a]
		sort.SliceStable(list, func(x, y int) bool { return list[x].Lseq < list[y].Lseq })
		h := sha256.New()
		for n, e := range list {
			h.Write([]byte(hashed(e, n) + "\n"))
		}
		per[i] = a + ":" + hex.EncodeToString(h.Sum(nil))
	}
	sum := sha256.Sum256([]byte(strings.Join(per, "\n")))
	return hex.EncodeToString(sum[:])
}

func hashed(e Event, lseq int) string {
	return Canonical(map[string]any{"v": float64(e.V), "actor": e.Actor, "lseq": float64(lseq), "type": e.Type, "data": e.Data})
}

// Canonical encodes a JSON value as proof's canonical form does (JavaScript's
// JSON.stringify with keys sorted): equal values always give the same string.
func Canonical(v any) string {
	var b strings.Builder
	canonical(&b, v)
	return b.String()
}

func canonical(b *strings.Builder, v any) {
	switch v := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case string:
		b.WriteString(Quote(v))
	case float64:
		b.WriteString(JSNumber(v))
	case int:
		b.WriteString(JSNumber(float64(v)))
	case int64:
		b.WriteString(JSNumber(float64(v)))
	case json.Number:
		f, _ := v.Float64()
		b.WriteString(JSNumber(f))
	case []any:
		b.WriteByte('[')
		for i, x := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			canonical(b, x)
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys) // JavaScript sorts by UTF-16 code units; same order for the BMP
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(Quote(k))
			b.WriteByte(':')
			canonical(b, v[k])
		}
		b.WriteByte('}')
	default:
		canonical(b, Normalize(v))
	}
}

// Quote writes a string as JavaScript's JSON.stringify does.
func Quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// JSNumber formats a number as JavaScript's String(n) does.
func JSNumber(f float64) string {
	switch {
	case math.IsNaN(f) || math.IsInf(f, 0):
		return "null"
	case f == 0:
		return "0"
	}
	abs := math.Abs(f)
	if abs >= 1e21 || abs < 1e-6 {
		s := strconv.FormatFloat(f, 'e', -1, 64) // 1e+21, 1e-07
		mant, exp, _ := strings.Cut(s, "e")
		sign := exp[0]
		exp = strings.TrimLeft(exp[1:], "0")
		return mant + "e" + string(sign) + exp
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}
