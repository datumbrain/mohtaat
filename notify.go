package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"mohtaat/internal/audit"
	"mohtaat/internal/helper"
)

// Notification levels.
const (
	notifyHigh   = "high"   // high findings only
	notifyMedium = "medium" // medium and high
	notifyOff    = "off"
)

// NotifySettings is what the user wants to be notified about. The helper
// sends every new medium and high finding; these decide which become a
// notification.
type NotifySettings struct {
	Level string `json:"level"`
	// Checks and Live turn each source on: the scheduled checks, and
	// programs starting (the Live page).
	Checks bool `json:"checks"`
	Live   bool `json:"live"`
	// SkipReviewed leaves out findings marked "I know this one".
	SkipReviewed bool `json:"skipReviewed"`
}

func defaultNotify() NotifySettings {
	return NotifySettings{Level: notifyHigh, Checks: true, Live: true, SkipReviewed: true}
}

func (s NotifySettings) valid() error {
	switch s.Level {
	case notifyHigh, notifyMedium, notifyOff:
		return nil
	}
	return fmt.Errorf("unknown notification level %q", s.Level)
}

// note is one notification, and the page a click on it opens.
type note struct {
	Title, Body, Check string
}

// compose turns an alert into at most one notification under s, leaving
// out reviewed findings when asked to. ok is false when nothing is left.
func compose(a helper.Alert, s NotifySettings, reviewed map[string]bool) (note, bool) {
	if s.Level == notifyOff || (a.Source == helper.AlertChecks && !s.Checks) || (a.Source == helper.AlertLive && !s.Live) {
		return note{}, false
	}
	min := audit.High
	if s.Level == notifyMedium {
		min = audit.Medium
	}
	var items []helper.AlertItem
	for _, it := range a.Items {
		if !audit.AtLeast(it.Severity, min) || (s.SkipReviewed && reviewed[it.ID]) {
			continue
		}
		items = append(items, it)
	}
	if len(items) == 0 {
		return note{}, false
	}
	// The worst first; it names the notification and is where a click goes.
	sort.SliceStable(items, func(i, j int) bool {
		return audit.AtLeast(items[i].Severity, audit.High) && !audit.AtLeast(items[j].Severity, audit.High)
	})
	first := items[0]
	high := audit.AtLeast(first.Severity, audit.High)

	if a.Source == helper.AlertLive {
		title := "Unusual program started"
		if high {
			title = "Suspicious program started"
		}
		return note{Title: title, Body: withPath(first.Title+reasonAfter(first.Why, ": "), first.Path), Check: first.Check}, true
	}
	if len(items) == 1 {
		lead := "Worth a look: "
		if high {
			lead = "High risk: "
		}
		return note{Title: lead + first.Title, Body: withPath(why(first), first.Path), Check: first.Check}, true
	}
	allHigh := true
	for _, it := range items {
		allHigh = allHigh && audit.AtLeast(it.Severity, audit.High)
	}
	title := fmt.Sprintf("%d new findings", len(items))
	if allHigh {
		title = fmt.Sprintf("%d new high-risk findings", len(items))
	}
	return note{Title: title, Body: "Most urgent: " + first.Title + reasonAfter(first.Why, ", ") + " (" + first.Where + ")", Check: first.Check}, true
}

// reasonAfter is why with a separator in front, or nothing when there is none.
func reasonAfter(why, sep string) string {
	if why == "" {
		return ""
	}
	return sep + strings.ToLower(why[:1]) + why[1:]
}

// why says in a sentence why an item was flagged and where it was found.
func why(it helper.AlertItem) string {
	if it.Why == "" {
		return "Flagged in " + it.Where + "."
	}
	return strings.TrimRight(it.Why, ".") + ". Found in " + it.Where + "."
}

func withPath(body, path string) string {
	if path == "" {
		return body
	}
	return body + "\n" + path
}

// notifyAlert shows an alert from the helper, if the settings want it.
func (a *App) notifyAlert(al helper.Alert) {
	reviewed := map[string]bool{}
	for _, id := range a.st.ignored() {
		reviewed[id] = true
	}
	if n, ok := compose(al, a.st.notify(), reviewed); ok {
		postNotification(n.Title, n.Body, n.Check)
	}
}

// NotifySettings returns what the user is notified about.
func (a *App) NotifySettings() NotifySettings { return a.st.notify() }

// SetNotifySettings changes what the user is notified about.
func (a *App) SetNotifySettings(s NotifySettings) error {
	if err := s.valid(); err != nil {
		return err
	}
	if !s.Checks && !s.Live && s.Level != notifyOff {
		return errors.New("choose at least one source, or turn notifications off")
	}
	a.st.setNotify(s)
	return nil
}
