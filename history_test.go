package main

import (
	"testing"

	"mohtaat/internal/audit"
)

func TestRecordAuditRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")

	res := &AuditResult{ID: "audit-1", StartedAt: "2026-10-29T01:00:00Z", Sections: []audit.Section{
		{ID: "a", Findings: []audit.Finding{{ID: "x", Severity: audit.High}, {ID: "y", Severity: audit.Info}}},
		{ID: "b", Skipped: "needs admin"},
	}}
	rec, err := recordAudit(res)
	if err != nil {
		t.Fatal(err)
	}
	if rec.High != 1 || rec.Info != 1 || rec.Skipped != 1 || rec.Checks != 2 {
		t.Fatalf("summary = %+v", rec)
	}
	if _, err := recordAudit(&AuditResult{ID: "audit-2"}); err != nil {
		t.Fatal(err)
	}
	hist, err := loadHistory()
	if err != nil || len(hist) != 2 || hist[0].ID != "audit-2" {
		t.Fatalf("history = %+v, %v", hist, err)
	}
	got, err := loadResult("audit-1")
	if err != nil || got == nil || len(got.Sections) != 2 {
		t.Fatalf("loadResult = %+v, %v", got, err)
	}
	if got := flaggedIDs(got.Sections); len(got) != 1 || got[0] != "x" {
		t.Fatalf("flaggedIDs = %v", got)
	}
}

func TestResultPathRejectsNonIDs(t *testing.T) {
	for _, id := range []string{"../state", "audit-", "audit-1/../x", ""} {
		if _, err := resultPath(id); err == nil {
			t.Errorf("resultPath(%q) accepted", id)
		}
	}
}
