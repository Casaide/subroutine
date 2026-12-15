package routine

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// Memory is what a routine that runs by itself remembers between runs: which once keys
// held last time, so a branch is taken when its condition turns true and not again until
// it has cleared. A run without one (a try, a press) treats once as a plain if.
type Memory struct {
	mu      sync.Mutex
	held    map[string]bool
	streaks map[string]int // for: runs in a row each if has held, as of the last finished run
}

func NewMemory() *Memory { return &Memory{held: map[string]bool{}, streaks: map[string]int{}} }

// streak is how many finished runs in a row key has held.
func (m *Memory) streak(key string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.streaks[key]
}

// turned says whether key, holding now, has just turned true: it didn't hold on the last
// finished run. seen collects the keys that hold on this run.
func (m *Memory) turned(key string, seen map[string]bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen[key] = true
	return !m.held[key]
}

// settle ends a finished run of routine: its keys that hold are those seen, and any other
// (an outer check failed, the item has gone) has cleared.
func (m *Memory) settle(routine string, seen map[string]bool, streaks map[string]int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.streaks == nil {
		m.streaks = map[string]int{}
	}
	for k := range m.streaks {
		if strings.HasPrefix(k, routine+"/") {
			delete(m.streaks, k) // held on no run since: counts from nothing
		}
	}
	for k, n := range streaks {
		m.streaks[k] = n
	}
	for k := range m.held {
		if strings.HasPrefix(k, routine+"/") && !seen[k] {
			delete(m.held, k)
		}
	}
	for k := range seen {
		m.held[k] = true
	}
}

// Held is the keys that hold now, for keeping memory across restarts.
func (m *Memory) Held() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.held))
	for k := range m.held {
		out = append(out, k)
	}
	return out
}

// Hold marks keys as holding, as a kept memory read back after a restart.
func (m *Memory) Hold(keys ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range keys {
		m.held[k] = true
	}
}

type memoryKey struct{}

// WithMemory gives runs under ctx a memory for once.
func WithMemory(ctx context.Context, m *Memory) context.Context {
	return context.WithValue(ctx, memoryKey{}, m)
}

func memoryOf(ctx context.Context) *Memory {
	m, _ := ctx.Value(memoryKey{}).(*Memory)
	return m
}

// onceKey names one once branch for one key value within a routine.
func (r *Routine) onceKey(s step, env map[string]any) (string, error) {
	v, err := resolve(s.once, env)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%s/%v", r.Name, s.path, v), nil
}
