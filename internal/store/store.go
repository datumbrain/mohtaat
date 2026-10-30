// Package store keeps where each check stands: its latest result, when it
// ran and what it flagged before. The app keeps one in checks.json; the
// background monitor (cmd/mohtaatd) keeps one per user it watches.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"mohtaat/internal/audit"
)

// CheckState is where one check stands: its latest result and when it ran.
// Previous holds the flagged finding IDs from before the last change, so a
// finding that was not there can be marked new. It is null after a check's
// first run, when nothing counts as new.
type CheckState struct {
	Section   audit.Section `json:"section"`
	ScannedAt string        `json:"scannedAt"` // RFC3339
	Admin     bool          `json:"admin"`
	Previous  []string      `json:"previous"`
}

// Store is a set of CheckStates kept in one JSON file. A zero path keeps it
// in memory only.
type Store struct {
	mu     sync.Mutex
	path   string
	checks map[string]CheckState
}

// Open loads the store at path; a missing or unreadable file is an empty
// store.
func Open(path string) *Store {
	s := &Store{path: path, checks: map[string]CheckState{}}
	if path == "" {
		return s
	}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &s.checks)
	}
	if s.checks == nil {
		s.checks = map[string]CheckState{}
	}
	return s
}

// Replace sets every entry at once and saves (used to migrate older data).
func (s *Store) Replace(checks map[string]CheckState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checks = checks
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.checks, "", "  ")
	if err != nil {
		return err
	}
	return WriteAtomic(s.path, data)
}

// WriteAtomic writes data through a temp file renamed into place.
func WriteAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Snapshot returns a copy of every check's state.
func (s *Store) Snapshot() map[string]CheckState {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]CheckState, len(s.checks))
	for k, v := range s.checks {
		out[k] = v
	}
	return out
}

// Get returns one check's state.
func (s *Store) Get(id string) (CheckState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.checks[id]
	return st, ok
}

// Record stores a finished check and returns its new state, plus the state
// it replaced (ok false when there was none).
//
// Previous moves only when what the check flags changes: a rescan that
// finds the same things keeps the same "new" marks instead of clearing them
// a minute later. A check skipped for lack of admin rights does not wipe out
// a result that had them; the older result stays, and its age shows it may
// be out of date.
func (s *Store) Record(sec audit.Section, admin bool, at time.Time) (st, old CheckState, had bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, had = s.checks[sec.ID]
	if sec.Skipped != "" && had && old.Section.Skipped == "" {
		return old, old, had, nil
	}
	st = CheckState{Section: sec, ScannedAt: at.Format(time.RFC3339), Admin: admin}
	switch {
	case had && old.Section.Skipped == "":
		before := FlaggedIDs([]audit.Section{old.Section})
		if sameSet(before, FlaggedIDs([]audit.Section{sec})) {
			st.Previous = old.Previous
		} else {
			st.Previous = before
			if st.Previous == nil {
				st.Previous = []string{}
			}
		}
	case had:
		st.Previous = old.Previous
	}
	s.checks[sec.ID] = st
	return st, old, had, s.saveLocked()
}

// Put stores states as they are, for a copy that mirrors another store (the
// app following the monitor). An entry older than the one held is ignored.
func (s *Store) Put(states ...CheckState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range states {
		if cur, ok := s.checks[st.Section.ID]; ok && newer(cur.ScannedAt, st.ScannedAt) {
			continue
		}
		s.checks[st.Section.ID] = st
	}
	return s.saveLocked()
}

// newer reports whether a is strictly later than b.
func newer(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, a)
	tb, errB := time.Parse(time.RFC3339, b)
	return errA == nil && errB == nil && ta.After(tb)
}

// FlaggedIDs lists the IDs of everything above informational.
func FlaggedIDs(secs []audit.Section) []string {
	var ids []string
	for _, s := range secs {
		for _, f := range s.Findings {
			if f.Severity != audit.Info {
				ids = append(ids, f.ID)
			}
		}
	}
	return ids
}

// NewlyFlagged lists the findings in now, of severity min or above, that
// were not flagged in before: what may be worth interrupting someone for.
// A finding that was flagged at a lower severity is not new.
func NewlyFlagged(before, now audit.Section, min string) []audit.Finding {
	seen := map[string]bool{}
	for _, id := range FlaggedIDs([]audit.Section{before}) {
		seen[id] = true
	}
	var out []audit.Finding
	for _, f := range now.Findings {
		if audit.AtLeast(f.Severity, min) && !seen[f.ID] {
			out = append(out, f)
		}
	}
	return out
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	a, b = append([]string{}, a...), append([]string{}, b...)
	sort.Strings(a)
	sort.Strings(b)
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
