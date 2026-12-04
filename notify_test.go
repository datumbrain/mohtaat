package main

import (
	"path/filepath"
	"testing"

	"mohtaat/internal/helper"
)

func checksAlert(items ...helper.AlertItem) helper.Alert {
	return helper.Alert{Source: helper.AlertChecks, Items: items}
}

var (
	highNet  = helper.AlertItem{ID: "net|nc", Check: "network", Where: "Network connections", Title: "nc", Why: "Runs from a temp, shared or hidden folder", Path: "/tmp/nc", Severity: "high"}
	medCron  = helper.AlertItem{ID: "cron|x", Check: "cron", Where: "Cron jobs", Title: "curl in a cron job", Severity: "medium"}
	medLive  = helper.Alert{Source: helper.AlertLive, Items: []helper.AlertItem{{ID: "live|/tmp/x", Check: "live", Where: "Live activity", Title: "x", Why: "Runs a script from a temp or shared folder", Path: "/usr/bin/python3", Severity: "medium"}}}
	highLive = helper.Alert{Source: helper.AlertLive, Items: []helper.AlertItem{{ID: "live|/tmp/y", Check: "live", Where: "Live activity", Title: "y", Why: "Not signed", Path: "/tmp/y", Severity: "high"}}}
)

func TestComposeDefaults(t *testing.T) {
	s := defaultNotify()
	if s.Level != notifyHigh || !s.Checks || !s.Live || !s.SkipReviewed {
		t.Fatalf("defaults = %+v", s)
	}
	// High only: a medium finding alone says nothing.
	if _, ok := compose(checksAlert(medCron), s, nil); ok {
		t.Fatal("medium notified at the high level")
	}
	n, ok := compose(checksAlert(medCron, highNet), s, nil)
	if !ok || n.Title != "High risk: nc" || n.Body != "Runs from a temp, shared or hidden folder. Found in Network connections.\n/tmp/nc" || n.Check != "network" {
		t.Fatalf("note = %+v, %v", n, ok)
	}
	if _, ok := compose(medLive, s, nil); ok {
		t.Fatal("medium live start notified at the high level")
	}
	if n, ok := compose(highLive, s, nil); !ok || n.Title != "Suspicious program started" || n.Check != "live" || n.Body != "y: not signed\n/tmp/y" {
		t.Fatalf("live note = %+v, %v", n, ok)
	}
}

func TestComposeMedium(t *testing.T) {
	s := defaultNotify()
	s.Level = notifyMedium
	n, ok := compose(checksAlert(medCron, highNet), s, nil)
	// The worst names it, and a click goes there.
	if !ok || n.Title != "2 new findings" || n.Body != "Most urgent: nc, runs from a temp, shared or hidden folder (Network connections)" || n.Check != "network" {
		t.Fatalf("note = %+v", n)
	}
	if n, ok := compose(medLive, s, nil); !ok || n.Title != "Unusual program started" {
		t.Fatalf("live note = %+v, %v", n, ok)
	}
	two := highNet
	two.ID, two.Title = "net|nc2", "nc2"
	if n, _ := compose(checksAlert(highNet, two), s, nil); n.Title != "2 new high-risk findings" {
		t.Fatalf("all-high title = %q", n.Title)
	}
}

func TestComposeSourcesAndOff(t *testing.T) {
	s := defaultNotify()
	s.Checks = false
	if _, ok := compose(checksAlert(highNet), s, nil); ok {
		t.Fatal("checks notified with checks off")
	}
	if _, ok := compose(highLive, s, nil); !ok {
		t.Fatal("live stayed quiet with live on")
	}
	s = defaultNotify()
	s.Live = false
	if _, ok := compose(highLive, s, nil); ok {
		t.Fatal("live notified with live off")
	}
	s = defaultNotify()
	s.Level = notifyOff
	if _, ok := compose(checksAlert(highNet), s, nil); ok {
		t.Fatal("notified with notifications off")
	}
}

func TestComposeReviewed(t *testing.T) {
	reviewed := map[string]bool{highNet.ID: true}
	s := defaultNotify()
	if _, ok := compose(checksAlert(highNet), s, reviewed); ok {
		t.Fatal("a reviewed finding notified")
	}
	// Reviewed ones drop out of a mixed alert, and the rest still count.
	s.Level = notifyMedium
	if n, ok := compose(checksAlert(highNet, medCron), s, reviewed); !ok || n.Body != "Flagged in Cron jobs." || n.Title != "Worth a look: curl in a cron job" {
		t.Fatalf("note = %+v, %v", n, ok)
	}
	s.SkipReviewed = false
	if _, ok := compose(checksAlert(highNet), s, reviewed); !ok {
		t.Fatal("reviewed finding left out with the option off")
	}
}

func TestNotifySettingsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := &state{path: path}
	if st.notify() != defaultNotify() {
		t.Fatal("no setting is not the defaults")
	}
	a := &App{st: st}
	if err := a.SetNotifySettings(NotifySettings{Level: "loud", Checks: true}); err == nil {
		t.Fatal("unknown level accepted")
	}
	if err := a.SetNotifySettings(NotifySettings{Level: notifyHigh}); err == nil {
		t.Fatal("no source accepted while notifications are on")
	}
	want := NotifySettings{Level: notifyMedium, Checks: false, Live: true, SkipReviewed: false}
	if err := a.SetNotifySettings(want); err != nil {
		t.Fatal(err)
	}
	if st2 := loadState(path); st2.notify() != want {
		t.Fatalf("reloaded = %+v", loadState(path).notify())
	}
	// Off needs no source.
	if err := a.SetNotifySettings(NotifySettings{Level: notifyOff}); err != nil {
		t.Fatal(err)
	}
}
