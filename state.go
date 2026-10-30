package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// state is what the user decided, kept apart from what the checks found
// (checks.json): findings marked as reviewed, keyed by finding ID so the mark
// survives rescans, whether the setup guide has been seen, and whether
// Mohtaat keeps running in the menu bar.
type state struct {
	mu          sync.Mutex
	path        string
	Ignored     []string `json:"ignored"`
	Onboarded   bool     `json:"onboarded"`
	KeepRunning bool     `json:"keepRunning"`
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

func (s *state) ignored() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.Ignored...)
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

func (s *state) setOnboarded() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Onboarded = true
	s.saveLocked()
}

func (s *state) setKeepRunning(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.KeepRunning = on
	s.saveLocked()
}

func (s *state) keepRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.KeepRunning
}

func (s *state) onboarded() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Onboarded
}
