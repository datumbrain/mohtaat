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
// needs the user's approval in Login Items, so with openSettings that pane is
// opened whenever the daemon is not yet enabled. Returns an error message,
// or NULL; the caller frees it.
static char *registerHelper(int openSettings) {
    if (@available(macOS 13.0, *)) {
        SMAppService *svc = [SMAppService daemonServiceWithPlistName:helperPlist];
        NSError *err = nil;
        BOOL ok = [svc registerAndReturnError:&err];
        if (svc.status == SMAppServiceStatusRequiresApproval) {
            if (openSettings) [SMAppService openSystemSettingsLoginItems];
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
	"context"
	"errors"
	"path/filepath"
	"time"
	"unsafe"

	"mohtaat/internal/helper"
)

func helperStatus() string {
	app := bundlePath()
	plist := app != "" && fileExists(filepath.Join(app, "Contents", "Library", "LaunchDaemons", helper.PlistName))
	return serviceState(int(C.helperStatus()), plist)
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
	err := cErr(C.registerHelper(1))
	if err == nil {
		a.st.setHelperPlist(bundleHelperPlistDigest())
	}
	return helperStatus(), err
}

// reregisterHelper removes the helper's registration and makes it again from
// this bundle, without opening System Settings: launchd then runs this copy's
// daemon with this copy's plist. If macOS wants the user's approval again the
// status says so and the setup guide asks for it.
func reregisterHelper() error {
	_ = removeHelper()
	return cErr(C.registerHelper(0))
}

// RemoveHelper unregisters the admin helper; admin checks go back to asking
// for a password.
func (a *App) RemoveHelper() error { return removeHelper() }

// RestartHelper asks the helper to exit; launchd starts it again at once.
// macOS applies a Full Disk Access grant to a program when it starts, so a
// helper that was running when it was granted does not see it until then.
func (a *App) RestartHelper() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return helper.Restart(ctx, helper.SocketPath)
}

func removeHelper() error { return cErr(C.unregisterHelper()) }

// OpenLoginItems opens System Settings → Login Items, where the helper is
// approved or switched off.
func (a *App) OpenLoginItems() { C.openLoginItems() }
