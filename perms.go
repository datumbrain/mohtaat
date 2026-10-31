package main

import (
	"context"
	"os"
	"strings"
	"time"

	"mohtaat/internal/helper"
)

// Service states, as the frontend sees them, for the admin helper and the
// login agent alike.
const (
	serviceNotRegistered    = "notRegistered"
	serviceRequiresApproval = "requiresApproval"
	serviceEnabled          = "enabled"
	// Nothing to register from (wails dev has no plists in its bundle) or
	// macOS older than 13.
	serviceUnavailable = "unavailable"
)

// The helper's states are the service states.
const (
	helperNotRegistered    = serviceNotRegistered
	helperRequiresApproval = serviceRequiresApproval
	helperEnabled          = serviceEnabled
	helperUnavailable      = serviceUnavailable
)

// serviceState reads an SMAppServiceStatus (-1 before macOS 13). Recent
// macOS reports a service that was never registered, or was removed, as
// "not found" (3), the same as one whose plist is missing from the bundle,
// so whether the plist is there decides which it is.
func serviceState(code int, plistInBundle bool) string {
	switch code {
	case 0:
		return serviceNotRegistered
	case 1:
		return serviceEnabled
	case 2:
		return serviceRequiresApproval
	case 3:
		if plistInBundle {
			return serviceNotRegistered
		}
	}
	return serviceUnavailable
}

// fileExists reports whether path exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Notification permission, as the frontend sees it.
const (
	notesNotAsked    = "notDetermined"
	notesDenied      = "denied"
	notesAllowed     = "authorized"
	notesProvisional = "provisional"
	notesUnavailable = "unavailable"
)

// notesState reads a UNAuthorizationStatus, or -1 when notifications are
// not available (no app bundle).
func notesState(code int) string {
	switch code {
	case 0:
		return notesNotAsked
	case 1:
		return notesDenied
	case 2:
		return notesAllowed
	case 3, 4: // provisional, ephemeral
		return notesProvisional
	}
	return notesUnavailable
}

// Why an approved helper is not answering.
const (
	// Not running: it has not started yet, or it stopped. A build not signed
	// with a Developer ID stops at once.
	problemNotRunning = "notRunning"
	// It answered, but only administrators may use it.
	problemNotAdmin = "notAdmin"
	// It answered, but not to this copy of Mohtaat (not signed by the team).
	problemRefused = "refused"
	// It answers, but it is an older build than this copy of Mohtaat, or runs
	// from another copy, and restarting and registering again did not help.
	problemOutdated = "outdated"
)

// helperProbe is what asking the helper turned up.
type helperProbe struct {
	Running bool
	// FullDiskAccess is the helper's own grant; nil when it did not answer.
	FullDiskAccess *bool
	Problem        string
	Error          string
}

// probeHelper asks the helper at socket what it can read, and says why when
// it does not answer.
func probeHelper(ctx context.Context, socket string) helperProbe {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	acc, err := helper.AccessOf(ctx, socket)
	if err != nil {
		return helperProbe{Problem: problemOf(err), Error: err.Error()}
	}
	return helperProbe{Running: true, FullDiskAccess: &acc.FullDiskAccess}
}

// problemOf sorts a failed call to the helper. A refusal arrives as an
// answer starting "not allowed:" (helper.Server); anything else means it is
// not there to answer.
func problemOf(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "not allowed") && strings.Contains(msg, "not an administrator"):
		return problemNotAdmin
	case strings.Contains(msg, "not allowed"):
		return problemRefused
	}
	return problemNotRunning
}
