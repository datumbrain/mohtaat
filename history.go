package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"mohtaat/internal/audit"
)

// maxHistory bounds how many past audits are remembered.
const maxHistory = 50

// AuditRecord summarizes one past audit for the sidebar: when it ran, how,
// and what it found. Counts are as recorded, before anything was marked
// reviewed.
type AuditRecord struct {
	ID        string `json:"id"`
	StartedAt string `json:"startedAt"` // RFC3339
	Admin     bool   `json:"admin"`
	Checks    int    `json:"checks"`
	High      int    `json:"high"`
	Medium    int    `json:"medium"`
	Low       int    `json:"low"`
	Info      int    `json:"info"`
	Skipped   int    `json:"skipped"`
}

// AuditResult is a finished audit's full report, kept next to its history
// entry so a past audit reopens as it was. Previous holds the flagged finding
// IDs of the audit before it, so "new" badges still mean "new in this audit".
type AuditResult struct {
	ID        string          `json:"id"`
	StartedAt string          `json:"startedAt"`
	Admin     bool            `json:"admin"`
	Sections  []audit.Section `json:"sections"`
	Previous  []string        `json:"previous"`
}

var auditIDPattern = regexp.MustCompile(`^audit-\d+$`)

func newAuditID(t time.Time) string { return fmt.Sprintf("audit-%d", t.UnixNano()) }

// dataDir is the per-user folder Mohtaat keeps everything in: plain JSON
// files, not a database.
func dataDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Mohtaat"), nil
}

func historyPath() (string, error) {
	dir, err := dataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "history.json"), nil
}

// resultPath is where an audit's report lives. The ID comes from the
// frontend, so anything that is not an audit ID is refused rather than joined
// into a path.
func resultPath(id string) (string, error) {
	if !auditIDPattern.MatchString(id) {
		return "", fmt.Errorf("invalid audit id %q", id)
	}
	dir, err := dataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "audits", id+".json"), nil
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

// loadHistory reads past audits, newest first. A missing file just means no
// audit has run yet.
func loadHistory() ([]AuditRecord, error) {
	path, err := historyPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var records []AuditRecord
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, err
	}
	return records, nil
}

func loadResult(id string) (*AuditResult, error) {
	path, err := resultPath(id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var res AuditResult
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// summarize counts an audit's findings by severity for its history entry.
func summarize(res *AuditResult) AuditRecord {
	rec := AuditRecord{ID: res.ID, StartedAt: res.StartedAt, Admin: res.Admin, Checks: len(res.Sections)}
	for _, s := range res.Sections {
		if s.Skipped != "" {
			rec.Skipped++
		}
		for _, f := range s.Findings {
			switch f.Severity {
			case audit.High:
				rec.High++
			case audit.Medium:
				rec.Medium++
			case audit.Low:
				rec.Low++
			default:
				rec.Info++
			}
		}
	}
	return rec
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

// recordAudit saves res and prepends its summary to history, trimming both
// to maxHistory.
func recordAudit(res *AuditResult) (AuditRecord, error) {
	path, err := resultPath(res.ID)
	if err != nil {
		return AuditRecord{}, err
	}
	data, err := json.Marshal(res)
	if err != nil {
		return AuditRecord{}, err
	}
	if err := writeAtomic(path, data); err != nil {
		return AuditRecord{}, err
	}

	records, err := loadHistory()
	if err != nil {
		return AuditRecord{}, err
	}
	rec := summarize(res)
	records = append([]AuditRecord{rec}, records...)
	if len(records) > maxHistory {
		records = records[:maxHistory]
	}
	hp, err := historyPath()
	if err != nil {
		return AuditRecord{}, err
	}
	data, err = json.MarshalIndent(records, "", "  ")
	if err != nil {
		return AuditRecord{}, err
	}
	if err := writeAtomic(hp, data); err != nil {
		return AuditRecord{}, err
	}
	pruneResults(records)
	return rec, nil
}

// pruneResults deletes saved reports whose audit has dropped out of history,
// so the folder never outgrows the list the sidebar shows.
func pruneResults(keep []AuditRecord) {
	dir, err := dataDir()
	if err != nil {
		return
	}
	dir = filepath.Join(dir, "audits")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	live := make(map[string]bool, len(keep))
	for _, r := range keep {
		live[r.ID+".json"] = true
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") && !live[e.Name()] {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
