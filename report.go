package main

import (
	"fmt"
	"strings"
	"time"

	"mohtaat/internal/audit"
)

func buildReport(host, osv string, at time.Time, admin bool, secs []audit.Section, ignored map[string]bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Mohtaat security audit\n\n- Host: %s\n- macOS: %s\n- Scanned: %s\n- Admin rights: %v\n\n", host, osv, at.Format(time.RFC1123), admin)
	counts := map[string]int{}
	for _, s := range secs {
		for _, f := range s.Findings {
			if !ignored[f.ID] {
				counts[f.Severity]++
			}
		}
	}
	fmt.Fprintf(&b, "**%d high, %d medium, %d low** (plus %d informational)\n\n", counts[audit.High], counts[audit.Medium], counts[audit.Low], counts[audit.Info])
	for _, s := range secs {
		fmt.Fprintf(&b, "## %s\n\n", s.Title)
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
