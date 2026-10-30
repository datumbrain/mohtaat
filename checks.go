package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"mohtaat/internal/audit"
)

// CheckState is where one check stands: its latest result and when it ran.
// Previous holds the flagged finding IDs of the run before, so a finding that
// was not there last time can be marked new. It is null after a check's first
// run, when nothing counts as new.
type CheckState struct {
	Section   audit.Section `json:"section"`
	ScannedAt string        `json:"scannedAt"` // RFC3339
	Admin     bool          `json:"admin"`
	Previous  []string      `json:"previous"`
}

// checkStore keeps the current state of every check in checks.json: one
// entry per check, replaced each time that check runs. There is no history.
type checkStore struct {
	mu     sync.Mutex
	path   string
	checks map[string]CheckState
}

// dataDir is the per-user folder Mohtaat keeps everything in: plain JSON
// files, not a database.
func dataDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Mohtaat"), nil
}

// writeAtomic writes data through a temp file renamed into place.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// openChecks loads checks.json, migrating the old audit history into it the
// first time.
func openChecks() *checkStore {
	s := &checkStore{checks: map[string]CheckState{}}
	dir, err := dataDir()
	if err != nil {
		return s
	}
	s.path = filepath.Join(dir, "checks.json")
	data, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		_ = json.Unmarshal(data, &s.checks)
	case os.IsNotExist(err):
		if migrated := migrateHistory(dir); migrated != nil {
			s.checks = migrated
			if s.saveLocked() == nil {
				_ = os.Remove(filepath.Join(dir, "history.json"))
				_ = os.RemoveAll(filepath.Join(dir, "audits"))
			}
		}
	}
	if s.checks == nil {
		s.checks = map[string]CheckState{}
	}
	return s
}

func (s *checkStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.checks, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.path, data)
}

// snapshot returns a copy of every check's state.
func (s *checkStore) snapshot() map[string]CheckState {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]CheckState, len(s.checks))
	for k, v := range s.checks {
		out[k] = v
	}
	return out
}

// record stores a finished check and returns its new state. The flagged IDs
// of the result it replaces become Previous. A check skipped for lack of
// admin rights does not wipe out a result that had them: the older result
// stays, and its age shows it may be out of date.
func (s *checkStore) record(sec audit.Section, admin bool, at time.Time) (CheckState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, had := s.checks[sec.ID]
	if sec.Skipped != "" && had && old.Section.Skipped == "" {
		return old, nil
	}
	st := CheckState{Section: sec, ScannedAt: at.Format(time.RFC3339), Admin: admin}
	switch {
	case had && old.Section.Skipped == "":
		st.Previous = flaggedIDs([]audit.Section{old.Section})
		if st.Previous == nil {
			st.Previous = []string{}
		}
	case had:
		st.Previous = old.Previous
	}
	s.checks[sec.ID] = st
	return st, s.saveLocked()
}

// flaggedIDs lists the IDs of everything above informational.
func flaggedIDs(secs []audit.Section) []string {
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

// The shapes of the audit history this replaces, read once for migration.
type oldRecord struct {
	ID string `json:"id"`
}

type oldResult struct {
	StartedAt string          `json:"startedAt"`
	Admin     bool            `json:"admin"`
	Sections  []audit.Section `json:"sections"`
	Previous  []string        `json:"previous"`
}

// migrateHistory seeds each check from the newest saved audit that ran it
// without skipping it. It returns nil when there is no history to migrate.
func migrateHistory(dir string) map[string]CheckState {
	data, err := os.ReadFile(filepath.Join(dir, "history.json"))
	if err != nil {
		return nil
	}
	var records []oldRecord
	if json.Unmarshal(data, &records) != nil {
		return nil
	}
	out := map[string]CheckState{}
	for _, r := range records { // newest first
		if filepath.Base(r.ID) != r.ID || r.ID == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, "audits", r.ID+".json"))
		if err != nil {
			continue
		}
		var res oldResult
		if json.Unmarshal(raw, &res) != nil {
			continue
		}
		for _, sec := range res.Sections {
			if _, done := out[sec.ID]; done || sec.Skipped != "" {
				continue
			}
			out[sec.ID] = CheckState{Section: sec, ScannedAt: res.StartedAt, Admin: res.Admin, Previous: res.Previous}
		}
	}
	return out
}
