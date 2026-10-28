// auditcli runs the audit engine headlessly (no admin) and prints a summary.
// Usage: go run ./scripts/auditcli
package main

import (
	"context"
	"fmt"
	"os"

	"mohtaat/internal/audit"
)

func main() {
	home, _ := os.UserHomeDir()
	secs := audit.Scan(context.Background(), audit.NewEnv(home), audit.All(), nil)
	for _, s := range secs {
		fmt.Printf("== %s (%dms) skipped=%q partial=%v err=%q\n", s.Title, s.DurationMs, s.Skipped, s.Partial, s.Error)
		for _, f := range s.Findings {
			if f.Severity == audit.Info {
				continue
			}
			fmt.Printf("  [%s] %s\n", f.Severity, f.Title)
		}
	}
}
