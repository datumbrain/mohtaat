package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// state is the only thing Mohtaat persists: findings the user chose to ignore
// and the IDs seen in the previous scan (to flag what is new).
type state struct {
	mu        sync.Mutex
	path      string
	Ignored   []string `json:"ignored"`
	Previous  []string `json:"previous"`
	LastScan  int64    `json:"lastScan"`
	Onboarded bool     `json:"onboarded"`
}

func openState() *state {
	s := &state{}
	if dir, err := os.UserConfigDir(); err == nil {
		s.path = filepath.Join(dir, "Mohtaat", "state.json")
		if b, err := os.ReadFile(s.path); err == nil {
			_ = json.Unmarshal(b, s)
		}
	}
	return s
}

func (s *state) saveLocked() {
	if s.path == "" {
		return
	}
	sort.Strings(s.Ignored)
	if b, err := json.MarshalIndent(s, "", "  "); err == nil {
		if os.MkdirAll(filepath.Dir(s.path), 0o700) == nil {
			_ = os.WriteFile(s.path, b, 0o600)
		}
	}
}

func (s *state) snapshot() (ignored, previous []string, last int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.Ignored...), append([]string{}, s.Previous...), s.LastScan
}

func (s *state) setIgnored(id string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, x := range s.Ignored {
		if x != id {
			out = append(out, x)
		}
	}
	if on {
		out = append(out, id)
	}
	s.Ignored = out
	s.saveLocked()
}

func (s *state) recordScan(ids []string, at int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Previous, s.LastScan = ids, at
	s.saveLocked()
}

func (s *state) setOnboarded() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Onboarded = true
	s.saveLocked()
}

func (s *state) onboarded() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Onboarded
}
