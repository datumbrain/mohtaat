package audit

import (
	"context"
	"sync"
	"time"
)

// All returns the checks in display order.
func All() []Check {
	return []Check{
		settingsCheck, networkCheck, unsignedCheck, locationCheck, launchCheck, btmCheck,
		cronCheck, profilesCheck, extensionsCheck, networkCfgCheck, sshCheck, shellCheck, tccCheck,
	}
}

// Pick returns the checks whose ids are listed, in display order; no ids
// means every check.
func Pick(ids []string) []Check {
	if len(ids) == 0 {
		return All()
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []Check
	for _, c := range All() {
		if want[c.ID] {
			out = append(out, c)
		}
	}
	return out
}

// Scan runs the given checks concurrently and calls onSection as each finishes.
func Scan(ctx context.Context, e *Env, checks []Check, onSection func(Section)) []Section {
	res := make([]Section, len(checks))
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i, c := range checks {
		wg.Add(1)
		go func(i int, c Check) {
			defer wg.Done()
			t := time.Now()
			s := safeRun(ctx, e, c)
			s.ID, s.Title, s.Description, s.NeedsAdmin = c.ID, c.Title, c.Description, c.NeedsAdmin
			if s.Partial && e.Admin {
				s.Partial = false
			}
			if s.Findings == nil {
				s.Findings = []Finding{}
			}
			s.DurationMs = time.Since(t).Milliseconds()
			res[i] = s
			if onSection != nil {
				mu.Lock()
				onSection(s)
				mu.Unlock()
			}
		}(i, c)
	}
	wg.Wait()
	return res
}

func safeRun(ctx context.Context, e *Env, c Check) (s Section) {
	defer func() {
		if r := recover(); r != nil {
			s = Section{Error: "check crashed"}
		}
	}()
	return c.Run(ctx, e)
}
