// Package audit implements read-only macOS security checks. Every command it
// runs is a fixed argument list; nothing is modified and nothing is sent over
// the network.
package audit

import "context"

// Severity levels, lowest to highest.
const (
	Info   = "info"
	Low    = "low"
	Medium = "medium"
	High   = "high"
)

// Finding is one thing worth showing the user.
type Finding struct {
	// ID is stable across scans so findings can be ignored / diffed.
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Path     string `json:"path,omitempty"` // revealable in Finder
}

// Section is the result of one check.
type Section struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	NeedsAdmin  bool      `json:"needsAdmin"` // full coverage needs admin rights
	Findings    []Finding `json:"findings"`
	Raw         string    `json:"raw"`
	Skipped     string    `json:"skipped,omitempty"` // why nothing was checked
	Partial     bool      `json:"partial"`           // ran without admin, results incomplete
	Error       string    `json:"error,omitempty"`
	DurationMs  int64     `json:"durationMs"`
}

// Check is a single audit section.
type Check struct {
	ID          string
	Title       string
	Description string
	NeedsAdmin  bool
	Run         func(ctx context.Context, e *Env) Section
}

func rank(s string) int {
	switch s {
	case High:
		return 3
	case Medium:
		return 2
	case Low:
		return 1
	}
	return 0
}

// AtLeast reports whether severity s is min or above.
func AtLeast(s, min string) bool { return rank(s) >= rank(min) }

// Worst returns the highest severity among findings.
func Worst(fs []Finding) string {
	w := Info
	for _, f := range fs {
		if rank(f.Severity) > rank(w) {
			w = f.Severity
		}
	}
	return w
}
