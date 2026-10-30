package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mohtaat/internal/audit"
)

func tempData(t *testing.T) string {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	dir, err := dataDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func sec(id string, findings ...audit.Finding) audit.Section {
	return audit.Section{ID: id, Title: id, Findings: findings}
}

func TestRecordKeepsPreviousFlagged(t *testing.T) {
	tempData(t)
	s := openChecks()
	now := time.Now()

	first, err := s.record(sec("a", audit.Finding{ID: "x", Severity: audit.High}, audit.Finding{ID: "i", Severity: audit.Info}), false, now)
	if err != nil {
		t.Fatal(err)
	}
	// A first run has nothing to compare with, so nothing is new.
	if first.Previous != nil {
		t.Fatalf("first run previous = %v", first.Previous)
	}
	second, _ := s.record(sec("a", audit.Finding{ID: "y", Severity: audit.Medium}), true, now)
	if len(second.Previous) != 1 || second.Previous[0] != "x" || !second.Admin {
		t.Fatalf("second run = %+v", second)
	}

	// Rescanning one check leaves the others alone, and it all reloads.
	s.record(sec("b"), false, now)
	got := openChecks().snapshot()
	if len(got) != 2 || got["a"].Section.Findings[0].ID != "y" {
		t.Fatalf("reloaded = %+v", got)
	}
}

func TestSkippedDoesNotReplaceResult(t *testing.T) {
	tempData(t)
	s := openChecks()
	s.record(sec("btm", audit.Finding{ID: "x", Severity: audit.Low}), true, time.Now())
	st, _ := s.record(audit.Section{ID: "btm", Skipped: "needs admin"}, false, time.Now())
	if st.Section.Skipped != "" || !st.Admin {
		t.Fatalf("skipped run replaced the admin result: %+v", st)
	}
	// With nothing to keep, the skip itself is the state.
	st, _ = s.record(audit.Section{ID: "profiles", Skipped: "needs admin"}, false, time.Now())
	if st.Section.Skipped == "" {
		t.Fatalf("skip not recorded: %+v", st)
	}
}

func TestMigrateHistory(t *testing.T) {
	dir := tempData(t)
	write := func(name string, v any) {
		data, _ := json.Marshal(v)
		os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("history.json", []oldRecord{{ID: "audit-2"}, {ID: "audit-1"}})
	write("audits/audit-2.json", oldResult{StartedAt: "2026-10-29T02:00:00Z", Previous: []string{"old"}, Sections: []audit.Section{
		sec("a"), {ID: "btm", Skipped: "needs admin"},
	}})
	write("audits/audit-1.json", oldResult{StartedAt: "2026-10-28T02:00:00Z", Admin: true, Sections: []audit.Section{
		sec("a", audit.Finding{ID: "gone"}), sec("btm", audit.Finding{ID: "b"}),
	}})

	got := openChecks().snapshot()
	if got["a"].ScannedAt != "2026-10-29T02:00:00Z" || len(got["a"].Previous) != 1 {
		t.Fatalf("a should come from the newest audit: %+v", got["a"])
	}
	// The newest audit skipped btm, so it is seeded from the one that ran it.
	if !got["btm"].Admin || got["btm"].Section.Findings[0].ID != "b" {
		t.Fatalf("btm = %+v", got["btm"])
	}
	for _, old := range []string{"history.json", "audits"} {
		if _, err := os.Stat(filepath.Join(dir, old)); !os.IsNotExist(err) {
			t.Errorf("%s was not removed", old)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "checks.json")); err != nil {
		t.Fatal(err)
	}
}

func TestBuildReport(t *testing.T) {
	states := []CheckState{
		{Section: sec("a", audit.Finding{ID: "x", Severity: audit.High, Title: "Bad thing"}, audit.Finding{ID: "r", Severity: audit.Low, Title: "Reviewed"}), ScannedAt: "2026-10-29T02:00:00Z", Admin: true},
		{Section: audit.Section{ID: "b", Title: "b", Skipped: "needs admin"}, ScannedAt: "2026-10-29T02:00:00Z"},
	}
	out := buildReport("mac", "15.0", time.Now(), states, map[string]bool{"r": true})
	for _, want := range []string{"**1 high, 0 medium, 0 low**", "[HIGH] Bad thing", "with admin rights", "_Skipped: needs admin_"} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Reviewed") {
		t.Error("reviewed finding was exported")
	}
}
