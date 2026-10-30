package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"mohtaat/internal/audit"
	"mohtaat/internal/store"
)

// CheckState is where one check stands; see internal/store.
type CheckState = store.CheckState

// dataDir is the per-user folder Mohtaat keeps everything in: plain JSON
// files, not a database.
func dataDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Mohtaat"), nil
}

// openChecks loads checks.json, the current state of every check, migrating
// the old audit history into it the first time.
func openChecks() *store.Store {
	dir, err := dataDir()
	if err != nil {
		return store.Open("")
	}
	path := filepath.Join(dir, "checks.json")
	_, statErr := os.Stat(path)
	s := store.Open(path)
	if os.IsNotExist(statErr) {
		if migrated := migrateHistory(dir); migrated != nil && s.Replace(migrated) == nil {
			_ = os.Remove(filepath.Join(dir, "history.json"))
			_ = os.RemoveAll(filepath.Join(dir, "audits"))
		}
	}
	return s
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
