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
// survives rescans, whether the setup guide has been seen, whether Mohtaat
// keeps running in the menu bar, and what it notifies about.
type state struct {
	mu          sync.Mutex
	path        string
	Ignored     []string `json:"ignored"`
	Onboarded   bool     `json:"onboarded"`
	KeepRunning bool     `json:"keepRunning"`
	// Notify is nil until changed, which means the defaults.
	Notify *NotifySettings `json:"notify,omitempty"`
	// HelperPlist is the digest of the helper's launchd plist when it was
	// last registered. launchd reads the plist only at registration, so a
	// different one in the bundle means registering again (helper_sync.go).
	HelperPlist string `json:"helperPlist,omitempty"`
	// UpdateCheck is "" to ask about checking for updates when Mohtaat
	// starts, or "always" to check without asking (update.go).
	UpdateCheck string `json:"updateCheck,omitempty"`
}

func openState() *state {
	dir, err := os.UserConfigDir()
	if err != nil {
		return &state{}
	}
	return loadState(filepath.Join(dir, "Mohtaat", "state.json"))
}

// loadState reads the state saved at path; a missing or unreadable file is
// a fresh state.
func loadState(path string) *state {
	s := &state{path: path}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, s)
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

func (s *state) notify() NotifySettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Notify == nil {
		return defaultNotify()
	}
	return *s.Notify
}

func (s *state) setNotify(n NotifySettings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Notify = &n
	s.saveLocked()
}

func (s *state) onboarded() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Onboarded
}

func (s *state) helperPlist() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.HelperPlist
}

func (s *state) setHelperPlist(digest string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if digest == "" || digest == s.HelperPlist {
		return
	}
	s.HelperPlist = digest
	s.saveLocked()
}

func (s *state) updateCheck() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.UpdateCheck
}

func (s *state) setUpdateCheck(v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.UpdateCheck = v
	s.saveLocked()
}
