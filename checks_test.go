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

	got := openChecks().Snapshot()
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
