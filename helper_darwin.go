//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework ServiceManagement
#import <Foundation/Foundation.h>
#import <ServiceManagement/ServiceManagement.h>

// The helper daemon's plist, inside the app bundle at
// Contents/Library/LaunchDaemons (see build/darwin).
static NSString *const helperPlist = @"com.datumbrain.mohtaat.helper.plist";

// helperStatus mirrors SMAppServiceStatus, with -1 when SMAppService does not
// exist (before macOS 13).
static int helperStatus(void) {
    if (@available(macOS 13.0, *)) {
        return (int)[SMAppService daemonServiceWithPlistName:helperPlist].status;
    }
    return -1;
}

// registerHelper asks launchd to take the daemon on. A fresh registration
// needs the user's approval in Login Items, so that pane is opened whenever
// the daemon is not yet enabled. Returns an error message, or NULL; the
// caller frees it.
static char *registerHelper(void) {
    if (@available(macOS 13.0, *)) {
        SMAppService *svc = [SMAppService daemonServiceWithPlistName:helperPlist];
        NSError *err = nil;
        BOOL ok = [svc registerAndReturnError:&err];
        if (svc.status == SMAppServiceStatusRequiresApproval) {
            [SMAppService openSystemSettingsLoginItems];
            return NULL;
        }
        if (!ok && err) return strdup(err.localizedDescription.UTF8String);
        return NULL;
    }
    return strdup("The admin helper needs macOS 13 or later.");
}

static char *unregisterHelper(void) {
    if (@available(macOS 13.0, *)) {
        NSError *err = nil;
        if (![[SMAppService daemonServiceWithPlistName:helperPlist] unregisterAndReturnError:&err] && err) {
            return strdup(err.localizedDescription.UTF8String);
        }
        return NULL;
    }
    return NULL;
}

static void openLoginItems(void) {
    if (@available(macOS 13.0, *)) {
        [SMAppService openSystemSettingsLoginItems];
    }
}
*/
import "C"

import (
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	"mohtaat/internal/helper"
)

// Helper states, as the frontend sees them.
const (
	helperNotRegistered    = "notRegistered"
	helperRequiresApproval = "requiresApproval"
	helperEnabled          = "enabled"
	// No bundle to register from (wails dev) or macOS older than 13.
	helperUnavailable = "unavailable"
)

func helperStatus() string {
	switch C.helperStatus() {
	case 0:
		return helperNotRegistered
	case 1:
		return helperEnabled
	case 2:
		return helperRequiresApproval
	case 3:
		// SMAppServiceStatusNotFound. Recent macOS reports a service that was
		// never registered (or was removed) this way too, not only one
		// missing from the bundle, so the bundle decides which it is.
		if app := bundlePath(); app != "" {
			if _, err := os.Stat(filepath.Join(app, "Contents", "Library", "LaunchDaemons", helper.PlistName)); err == nil {
				return helperNotRegistered
			}
		}
	}
	return helperUnavailable
}

func cErr(p *C.char) error {
	if p == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(p))
	return errors.New(C.GoString(p))
}

// HelperStatus reports whether the admin helper is installed and approved.
func (a *App) HelperStatus() string { return helperStatus() }

// InstallHelper registers the admin helper and, until the user approves it,
// opens System Settings → Login Items. Returns the status afterwards.
func (a *App) InstallHelper() (string, error) {
	if helperStatus() == helperUnavailable {
		return helperUnavailable, errors.New("the admin helper can only be installed from the built app on macOS 13 or later")
	}
	err := cErr(C.registerHelper())
	return helperStatus(), err
}

// RemoveHelper unregisters the admin helper; admin checks go back to asking
// for a password.
func (a *App) RemoveHelper() error { return removeHelper() }

func removeHelper() error { return cErr(C.unregisterHelper()) }

// OpenLoginItems opens System Settings → Login Items, where the helper is
// approved or switched off.
func (a *App) OpenLoginItems() { C.openLoginItems() }
