package store

import (
	"path/filepath"
	"testing"
	"time"

	"mohtaat/internal/audit"
)

func sec(id string, findings ...audit.Finding) audit.Section {
	return audit.Section{ID: id, Title: id, Findings: findings}
}

func TestRecordPrevious(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checks.json")
	s := Open(path)
	now := time.Now()

	first, _, had, err := s.Record(sec("a", audit.Finding{ID: "x", Severity: audit.High}, audit.Finding{ID: "i", Severity: audit.Info}), false, now)
	if err != nil || had {
		t.Fatal(err, had)
	}
	// A first run has nothing to compare with, so nothing is new.
	if first.Previous != nil {
		t.Fatalf("first run previous = %v", first.Previous)
	}
	second, _, _, _ := s.Record(sec("a", audit.Finding{ID: "y", Severity: audit.Medium}), true, now)
	if len(second.Previous) != 1 || second.Previous[0] != "x" || !second.Admin {
		t.Fatalf("second run = %+v", second)
	}
	// The same findings again: "y" stays new rather than clearing.
	third, _, _, _ := s.Record(sec("a", audit.Finding{ID: "y", Severity: audit.Medium}), true, now)
	if len(third.Previous) != 1 || third.Previous[0] != "x" {
		t.Fatalf("unchanged run moved previous: %+v", third)
	}

	// Rescanning one check leaves the others alone, and it all reloads.
	s.Record(sec("b"), false, now)
	got := Open(path).Snapshot()
	if len(got) != 2 || got["a"].Section.Findings[0].ID != "y" {
		t.Fatalf("reloaded = %+v", got)
	}
}

func TestSkippedDoesNotReplaceResult(t *testing.T) {
	s := Open("")
	s.Record(sec("btm", audit.Finding{ID: "x", Severity: audit.Low}), true, time.Now())
	st, _, _, _ := s.Record(audit.Section{ID: "btm", Skipped: "needs admin"}, false, time.Now())
	if st.Section.Skipped != "" || !st.Admin {
		t.Fatalf("skipped run replaced the admin result: %+v", st)
	}
	// With nothing to keep, the skip itself is the state.
	st, _, _, _ = s.Record(audit.Section{ID: "profiles", Skipped: "needs admin"}, false, time.Now())
	if st.Section.Skipped == "" {
		t.Fatalf("skip not recorded: %+v", st)
	}
}

func TestPutKeepsNewer(t *testing.T) {
	s := Open("")
	later := CheckState{Section: sec("a", audit.Finding{ID: "new"}), ScannedAt: "2026-10-30T10:00:00Z"}
	earlier := CheckState{Section: sec("a", audit.Finding{ID: "old"}), ScannedAt: "2026-10-30T09:00:00Z"}
	s.Put(later)
	s.Put(earlier)
	if got, _ := s.Get("a"); got.Section.Findings[0].ID != "new" {
		t.Fatalf("an older copy replaced a newer one: %+v", got)
	}
}

func TestNewlyFlagged(t *testing.T) {
	before := sec("n", audit.Finding{ID: "a", Severity: audit.High}, audit.Finding{ID: "b", Severity: audit.Low})
	now := sec("n",
		audit.Finding{ID: "a", Severity: audit.High},   // already flagged
		audit.Finding{ID: "b", Severity: audit.High},   // was flagged low: not new
		audit.Finding{ID: "c", Severity: audit.High},   // new
		audit.Finding{ID: "d", Severity: audit.Medium}, // new, medium
		audit.Finding{ID: "e", Severity: audit.Low},    // new, low
		audit.Finding{ID: "f", Severity: audit.Info},   // context, never flagged
	)
	ids := func(fs []audit.Finding) (out []string) {
		for _, f := range fs {
			out = append(out, f.ID)
		}
		return out
	}
	if got := ids(NewlyFlagged(before, now, audit.High)); len(got) != 1 || got[0] != "c" {
		t.Fatalf("high = %v", got)
	}
	if got := ids(NewlyFlagged(before, now, audit.Medium)); len(got) != 2 || got[0] != "c" || got[1] != "d" {
		t.Fatalf("medium = %v", got)
	}
}
