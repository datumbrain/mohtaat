//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework UserNotifications
#import <Foundation/Foundation.h>
#import <UserNotifications/UserNotifications.h>
#include <stdlib.h>

extern void goNotificationOpened(char *check);

// Shows banners while Mohtaat is in front too (macOS hides them by default),
// and reports which notification was clicked.
@interface MohtaatNotes : NSObject <UNUserNotificationCenterDelegate>
@end

@implementation MohtaatNotes
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)note
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions))done {
    done(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList | UNNotificationPresentationOptionSound);
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
didReceiveNotificationResponse:(UNNotificationResponse *)response
         withCompletionHandler:(void (^)(void))done {
    NSString *check = response.notification.request.content.userInfo[@"check"];
    goNotificationOpened((char *)(check ?: @"").UTF8String);
    done();
}
@end

static MohtaatNotes *notes;

// UNUserNotificationCenter throws outside an app bundle, as in a bare
// `go run` or a test binary.
static BOOL canNotify(void) {
    return NSBundle.mainBundle.bundleIdentifier != nil && [NSBundle.mainBundle.bundlePath hasSuffix:@".app"];
}

// setupNotifications installs the delegate. It runs before the app finishes
// launching, so a click that launched the app is not missed.
static void setupNotifications(void) {
    if (!canNotify()) return;
    notes = [MohtaatNotes new];
    UNUserNotificationCenter.currentNotificationCenter.delegate = notes;
}

// notificationStatus mirrors UNAuthorizationStatus, or -1 when notifications
// are not available here.
static int notificationStatus(void) {
    if (!canNotify()) return -1;
    __block int status = 0;
    dispatch_semaphore_t sem = dispatch_semaphore_create(0);
    [UNUserNotificationCenter.currentNotificationCenter getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *s) {
        status = (int)s.authorizationStatus;
        dispatch_semaphore_signal(sem);
    }];
    dispatch_semaphore_wait(sem, dispatch_time(DISPATCH_TIME_NOW, 3 * NSEC_PER_SEC));
    return status;
}

// requestNotifications shows the system prompt the first time and waits for
// the answer; afterwards macOS answers at once without asking again.
static void requestNotifications(void) {
    if (!canNotify()) return;
    dispatch_semaphore_t sem = dispatch_semaphore_create(0);
    UNAuthorizationOptions opts = UNAuthorizationOptionAlert | UNAuthorizationOptionSound | UNAuthorizationOptionBadge;
    [UNUserNotificationCenter.currentNotificationCenter requestAuthorizationWithOptions:opts completionHandler:^(BOOL granted, NSError *err) {
        dispatch_semaphore_signal(sem);
    }];
    dispatch_semaphore_wait(sem, dispatch_time(DISPATCH_TIME_NOW, 120 * NSEC_PER_SEC));
}

static void postNotification(const char *ident, const char *title, const char *body, const char *check) {
    if (!canNotify()) return;
    UNMutableNotificationContent *c = [UNMutableNotificationContent new];
    c.title = @(title);
    c.body = @(body);
    c.sound = UNNotificationSound.defaultSound;
    c.userInfo = @{@"check": @(check)};
    UNNotificationRequest *req = [UNNotificationRequest requestWithIdentifier:@(ident) content:c trigger:nil];
    [UNUserNotificationCenter.currentNotificationCenter addNotificationRequest:req withCompletionHandler:nil];
}
*/
import "C"

import (
	"strconv"
	"sync/atomic"
	"time"
	"unsafe"
)

// Notification permission, as the frontend sees it.
const (
	notesNotAsked    = "notDetermined"
	notesDenied      = "denied"
	notesAllowed     = "authorized"
	notesUnavailable = "unavailable"
	notesProvisional = "provisional"
)

func notificationStatus() string {
	switch C.notificationStatus() {
	case 0:
		return notesNotAsked
	case 1:
		return notesDenied
	case 2:
		return notesAllowed
	case 3, 4:
		return notesProvisional
	}
	return notesUnavailable
}

func setupNotifications() { C.setupNotifications() }

var noteSeq atomic.Int64

// postNotification shows a notification. check is the check it is about, or
// "live", so a click opens that page. Without permission macOS drops it.
func postNotification(title, body, check string) {
	ident := "mohtaat-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + strconv.FormatInt(noteSeq.Add(1), 10)
	cs := []*C.char{C.CString(ident), C.CString(title), C.CString(body), C.CString(check)}
	defer func() {
		for _, s := range cs {
			C.free(unsafe.Pointer(s))
		}
	}()
	C.postNotification(cs[0], cs[1], cs[2], cs[3])
}

// NotificationStatus reports whether Mohtaat may show notifications.
func (a *App) NotificationStatus() string { return notificationStatus() }

// RequestNotifications asks macOS for permission to notify, showing the
// system prompt if it has not been answered, and returns the result.
func (a *App) RequestNotifications() string {
	C.requestNotifications()
	return notificationStatus()
}

// OpenNotificationSettings opens Mohtaat's page in System Settings →
// Notifications, where a refusal is undone.
func (a *App) OpenNotificationSettings() error {
	return openURL("x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=" + bundleID)
}
