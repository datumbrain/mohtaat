package monitor

import (
	"context"
	"sync"
	"testing"
	"time"

	"mohtaat/internal/audit"
	"mohtaat/internal/helper"
)

// fake swaps the real checks for a scripted run: each call returns the next
// set of network findings.
type fake struct {
	mu   sync.Mutex
	runs [][]audit.Finding
	keys [][]string
}

func newMonitor(t *testing.T, f *fake, console *User) *Monitor {
	return &Monitor{
		Dir: t.TempDir(),
		Console: func() (User, bool) {
			if console == nil {
				return User{}, false
			}
			return *console, true
		},
		Collect: func(_ context.Context, _ string, keys ...string) (map[string]string, error) {
			f.mu.Lock()
			f.keys = append(f.keys, keys)
			f.mu.Unlock()
			return map[string]string{}, nil
		},
		RunChecks: func(_ context.Context, _ *audit.Env, checks []audit.Check, on func(audit.Section)) []audit.Section {
			f.mu.Lock()
			fs := f.runs[0]
			f.runs = f.runs[1:]
			f.mu.Unlock()
			for _, c := range checks {
				s := audit.Section{ID: c.ID, Title: c.Title, Findings: []audit.Finding{}}
				if c.ID == "network" {
					s.Findings = fs
				}
				on(s)
			}
			return nil
		},
	}
}

func TestPollRecordsStreamsAndNotifies(t *testing.T) {
	me := User{UID: 501, Name: "someone", Home: "/Users/someone"}
	f := &fake{runs: [][]audit.Finding{
		{{ID: "a", Severity: audit.Low, Title: "rapportd"}},
		{{ID: "a", Severity: audit.Low}, {ID: "b", Severity: audit.High, Title: "nc listening on 4444"}, {ID: "c", Severity: audit.Medium, Title: "rapportd on a new port"}, {ID: "d", Severity: audit.Low, Title: "a low one"}},
	}}
	m := newMonitor(t, f, &me)
	events, cancel := m.Subscribe(helper.Peer{UID: 501})
	defer cancel()
	other, cancelOther := m.Subscribe(helper.Peer{UID: 502})
	defer cancelOther()

	checks := audit.Pick(FastChecks)
	m.poll(context.Background(), checks)
	m.poll(context.Background(), checks)

	// Only the network check reads a privileged output.
	if len(f.keys) != 2 || len(f.keys[0]) != 1 || f.keys[0][0] != "lsof" {
		t.Fatalf("collected keys = %v", f.keys)
	}
	st := m.State(helper.Peer{UID: 501})["network"]
	if len(st.Section.Findings) != 4 || len(st.Previous) != 1 || st.Previous[0] != "a" {
		t.Fatalf("network state = %+v", st)
	}

	var got []string
	var alerts []helper.Alert
	for len(events) > 0 {
		ev := <-events
		if ev.Type == helper.EventAlert {
			alerts = append(alerts, *ev.Alert)
			continue
		}
		got = append(got, ev.Type)
	}
	// begin, three checks, done; twice.
	if len(got) != 10 || got[0] != helper.EventBegin || got[4] != helper.EventDone {
		t.Fatalf("events = %v", got)
	}
	// The first look is the baseline. The second run's new medium and high
	// findings go to the app in one alert, which decides what to show; low
	// ones never do.
	if len(alerts) != 1 || alerts[0].Source != helper.AlertChecks || len(alerts[0].Items) != 2 {
		t.Fatalf("alerts = %+v", alerts)
	}
	if it := alerts[0].Items[0]; it.ID != "b" || it.Title != "nc listening on 4444" || it.Check != "network" || it.Where != "Network connections" || it.Severity != audit.High {
		t.Fatalf("item = %+v", it)
	}
	if it := alerts[0].Items[1]; it.ID != "c" || it.Severity != audit.Medium {
		t.Fatalf("item = %+v", it)
	}
	if len(other) != 0 {
		t.Fatal("another user's subscription saw these events")
	}
}

func TestNobodyAtTheScreen(t *testing.T) {
	f := &fake{}
	m := newMonitor(t, f, nil)
	m.poll(context.Background(), audit.All()) // must not run anything
	if err := m.Scan(helper.Peer{UID: 501}, nil); err == nil {
		t.Fatal("scan ran with nobody at the screen")
	}
}

func TestScanRequestOnlyForConsoleUser(t *testing.T) {
	me := User{UID: 501, Home: "/Users/someone"}
	f := &fake{runs: [][]audit.Finding{{}}}
	m := newMonitor(t, f, &me)
	if err := m.Scan(helper.Peer{UID: 502}, nil); err == nil {
		t.Fatal("another user could start a scan")
	}
	if err := m.Scan(helper.Peer{UID: 501}, []string{"nope"}); err == nil {
		t.Fatal("unknown check ids were accepted")
	}
	events, cancel := m.Subscribe(helper.Peer{UID: 501})
	defer cancel()
	if err := m.Scan(helper.Peer{UID: 501}, []string{"network"}); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-events:
		if ev.Type != helper.EventBegin || ev.Reason != helper.ReasonRequest {
			t.Fatalf("first event = %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("requested scan never started")
	}
	// Let the background scan finish writing before the temp dir goes.
	for ev := range events {
		if ev.Type == helper.EventDone {
			break
		}
	}
}
