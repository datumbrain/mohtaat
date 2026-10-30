package main

import (
	"fmt"
	"strings"
	"time"

	"mohtaat/internal/audit"
)

// buildReport writes the current state of each check as Markdown. Checks are
// scanned at different times, so each carries its own date.
func buildReport(host, osv string, at time.Time, states []CheckState, ignored map[string]bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Mohtaat security report\n\n- Host: %s\n- macOS: %s\n- Exported: %s\n\n", host, osv, at.Format(time.RFC1123))
	secs := make([]audit.Section, len(states))
	for i, st := range states {
		secs[i] = st.Section
	}
	counts := map[string]int{}
	for _, s := range secs {
		for _, f := range s.Findings {
			if !ignored[f.ID] {
				counts[f.Severity]++
			}
		}
	}
	fmt.Fprintf(&b, "**%d high, %d medium, %d low** (plus %d informational)\n\n", counts[audit.High], counts[audit.Medium], counts[audit.Low], counts[audit.Info])
	for i, s := range secs {
		fmt.Fprintf(&b, "## %s\n\n", s.Title)
		admin := "as you"
		if states[i].Admin {
			admin = "with admin rights"
		}
		if t, err := time.Parse(time.RFC3339, states[i].ScannedAt); err == nil {
			fmt.Fprintf(&b, "_Scanned %s, %s._\n\n", t.Format(time.RFC1123), admin)
		}
		if s.Skipped != "" {
			fmt.Fprintf(&b, "_Skipped: %s_\n\n", s.Skipped)
			continue
		}
		if s.Error != "" {
			fmt.Fprintf(&b, "_Error: %s_\n\n", s.Error)
		}
		if s.Partial {
			b.WriteString("_Partial: run with admin rights for full coverage._\n\n")
		}
		n := 0
		for _, f := range s.Findings {
			if ignored[f.ID] {
				continue
			}
			n++
			fmt.Fprintf(&b, "- **[%s] %s**", strings.ToUpper(f.Severity), f.Title)
			if f.Detail != "" {
				b.WriteString("\n  " + strings.ReplaceAll(strings.TrimSpace(f.Detail), "\n", "\n  "))
			}
			b.WriteString("\n")
		}
		if n == 0 && s.Error == "" {
			b.WriteString("Nothing found.\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}
