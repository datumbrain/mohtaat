//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework ServiceManagement
#import <AppKit/AppKit.h>
#import <ServiceManagement/ServiceManagement.h>

// Running in the background: closing the window hides it instead of
// quitting, Mohtaat leaves the Dock for a menu bar icon, and a launch agent
// starts it hidden at login. Quitting (⌘Q, the menu bar icon, logging out)
// still quits.

// The launch agent's plist, inside the app bundle at
// Contents/Library/LaunchAgents (see build/darwin). It starts Mohtaat with
// --background.
static NSString *const agentPlist = @"com.datumbrain.mohtaat.agent.plist";

static BOOL keepRunning;
static NSWindow *mainWin;
static NSStatusItem *statusItem;

// Sits in front of Wails' window delegate: hides the window on close while
// keepRunning is on and hands everything else, close included otherwise, to
// Wails.
@interface MohtaatWindowProxy : NSObject <NSWindowDelegate>
@property (nonatomic, strong) id<NSWindowDelegate> inner;
@end

@implementation MohtaatWindowProxy
- (BOOL)windowShouldClose:(NSWindow *)w {
    if (keepRunning) {
        [w orderOut:nil];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        return NO;
    }
    return [self.inner windowShouldClose:w];
}
- (BOOL)respondsToSelector:(SEL)sel {
    return [super respondsToSelector:sel] || [self.inner respondsToSelector:sel];
}
- (id)forwardingTargetForSelector:(SEL)sel {
    return [self.inner respondsToSelector:sel] ? self.inner : [super forwardingTargetForSelector:sel];
}
@end

static MohtaatWindowProxy *proxy;

static void showWindowNow(void) {
    [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
    [mainWin makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
}

@interface MohtaatStatusTarget : NSObject
@end

@implementation MohtaatStatusTarget
- (void)open:(id)sender { showWindowNow(); }
- (void)quit:(id)sender { [NSApp terminate:nil]; }
@end

static MohtaatStatusTarget *statusTarget;

// addCloseItem puts Close (⌘W) at the top of Wails' Window menu, which only
// offers Minimize, Zoom and Full Screen. performClose: goes through the
// proxy's windowShouldClose:, so with keepRunning on ⌘W only hides the
// window and Mohtaat keeps running in the menu bar; ⌘Q still quits.
static void addCloseItem(void) {
    NSMenu *windowMenu = nil;
    for (NSMenuItem *item in NSApp.mainMenu.itemArray) {
        if ([item.submenu.title isEqualToString:@"Window"]) windowMenu = item.submenu;
    }
    if (!windowMenu || [windowMenu itemWithTitle:@"Close"]) return;
    NSMenuItem *close = [[NSMenuItem alloc] initWithTitle:@"Close" action:@selector(performClose:) keyEquivalent:@"w"];
    [windowMenu insertItem:close atIndex:0];
    [windowMenu insertItem:NSMenuItem.separatorItem atIndex:1];
}

// statusIcon is the Mohtaat mark (frontend/src/lib/Monogram.svelte) for the
// menu bar: the ink disc with the padlock cut out of it, drawn as a template
// image so macOS tints it for light and dark menu bars. The faint outer ring
// is left out; at menu bar size it would only blur the edge. Coordinates are
// the artwork's 1176-unit viewBox, scaled so the disc spans 16 of 18 points.
static NSImage *statusIcon(void) {
    NSImage *img = [NSImage imageWithSize:NSMakeSize(18, 18) flipped:YES drawingHandler:^BOOL(NSRect rect) {
        const CGFloat s = 16.0 / (2 * 402.965);
        CGFloat (^X)(CGFloat) = ^CGFloat(CGFloat v) { return 9 + (v - 588) * s; };

        [[NSColor blackColor] setFill];
        [[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(1, 1, 16, 16)] fill];

        // The padlock is a hole in the disc.
        [[NSGraphicsContext currentContext] setCompositingOperation:NSCompositingOperationClear];
        NSRect body = NSMakeRect(X(442.027), X(495.962), (733.971 - 442.027) * s, (755.468 - 495.962) * s);
        [[NSBezierPath bezierPathWithRoundedRect:body xRadius:48.657 * s yRadius:48.657 * s] fill];

        // The shackle, as a stroke along the middle of the artwork's band.
        CGFloat w = 32.438 * s;
        CGFloat left = X(485.233) + w / 2, right = X(686.95) - w / 2;
        CGFloat top = X(398.648) + w / 2, bottom = NSMidY(body);
        CGFloat r = 48.657 * s - w / 2;
        NSBezierPath *shackle = [NSBezierPath bezierPath];
        [shackle moveToPoint:NSMakePoint(left, bottom)];
        [shackle appendBezierPathWithArcFromPoint:NSMakePoint(left, top) toPoint:NSMakePoint(left + r, top) radius:r];
        [shackle appendBezierPathWithArcFromPoint:NSMakePoint(right, top) toPoint:NSMakePoint(right, top + r) radius:r];
        [shackle lineToPoint:NSMakePoint(right, bottom)];
        shackle.lineWidth = w;
        [shackle stroke];
        return YES;
    }];
    img.template = YES;
    img.accessibilityDescription = @"Mohtaat";
    return img;
}

static void setStatusItemNow(BOOL on) {
    if (!on) {
        if (statusItem) [NSStatusBar.systemStatusBar removeStatusItem:statusItem];
        statusItem = nil;
        return;
    }
    if (statusItem) return;
    statusTarget = statusTarget ?: [MohtaatStatusTarget new];
    statusItem = [NSStatusBar.systemStatusBar statusItemWithLength:NSSquareStatusItemLength];
    statusItem.button.image = statusIcon();

    NSMenu *menu = [NSMenu new];
    NSMenuItem *info = [[NSMenuItem alloc] initWithTitle:@"Mohtaat is running" action:nil keyEquivalent:@""];
    info.enabled = NO;
    [menu addItem:info];
    [menu addItem:NSMenuItem.separatorItem];
    NSMenuItem *open = [[NSMenuItem alloc] initWithTitle:@"Open Mohtaat" action:@selector(open:) keyEquivalent:@""];
    open.target = statusTarget;
    [menu addItem:open];
    [menu addItem:NSMenuItem.separatorItem];
    NSMenuItem *quit = [[NSMenuItem alloc] initWithTitle:@"Quit Mohtaat" action:@selector(quit:) keyEquivalent:@"q"];
    quit.target = statusTarget;
    [menu addItem:quit];
    statusItem.menu = menu;
}

// installBackground finds Wails' window, puts the proxy in front of its
// delegate, and applies keepRunning. hidden is true when launched at login:
// the window stays out of sight and Mohtaat out of the Dock.
static void installBackground(int on, int hidden) {
    dispatch_async(dispatch_get_main_queue(), ^{
        keepRunning = on;
        for (NSWindow *w in NSApp.windows) {
            if ([NSStringFromClass(w.class) isEqualToString:@"WailsWindow"]) mainWin = w;
        }
        if (mainWin && !proxy) {
            proxy = [MohtaatWindowProxy new];
            proxy.inner = mainWin.delegate;
            mainWin.delegate = proxy;
        }
        addCloseItem();
        setStatusItemNow(on);
        if (hidden) [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];

        // Opening Mohtaat again from Finder or Spotlight while it runs
        // hidden only activates it; bring the window back then. Wails
        // activates the app itself while launching, so start listening a
        // moment later.
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
            [NSNotificationCenter.defaultCenter addObserverForName:NSApplicationDidBecomeActiveNotification
                                                            object:nil queue:nil usingBlock:^(NSNotification *n) {
                if (mainWin && !mainWin.visible && !mainWin.miniaturized) showWindowNow();
            }];
        });
    });
}

static void setKeepRunning(int on) {
    dispatch_async(dispatch_get_main_queue(), ^{
        keepRunning = on;
        setStatusItemNow(on);
    });
}

static void showWindow(void) {
    dispatch_async(dispatch_get_main_queue(), ^{ showWindowNow(); });
}

// agentStatus mirrors SMAppServiceStatus, with -1 before macOS 13.
static int agentStatus(void) {
    if (@available(macOS 13.0, *)) {
        return (int)[SMAppService agentServiceWithPlistName:agentPlist].status;
    }
    return -1;
}

// setAgent registers or removes the launch agent. Returns an error message,
// or NULL; the caller frees it.
static char *setAgent(int on) {
    if (@available(macOS 13.0, *)) {
        SMAppService *svc = [SMAppService agentServiceWithPlistName:agentPlist];
        // Switched off in Login Items: that was the user's call, and
        // registering again would only nag them with another notice.
        if (on && (svc.status == SMAppServiceStatusEnabled || svc.status == SMAppServiceStatusRequiresApproval)) return NULL;
        NSError *err = nil;
        BOOL ok = on ? [svc registerAndReturnError:&err] : [svc unregisterAndReturnError:&err];
        if (!ok && err) return strdup(err.localizedDescription.UTF8String);
        return NULL;
    }
    return strdup("Starting at login needs macOS 13 or later.");
}
*/
import "C"

import (
	"errors"
	"path/filepath"
	"slices"
)

// agentPlistName is the login agent's plist in Contents/Library/LaunchAgents.
const agentPlistName = "com.datumbrain.mohtaat.agent.plist"

// loginItemStatus says whether the login agent is registered and allowed.
func loginItemStatus() string {
	app := bundlePath()
	plist := app != "" && fileExists(filepath.Join(app, "Contents", "Library", "LaunchAgents", agentPlistName))
	return serviceState(int(C.agentStatus()), plist)
}

// backgroundArg is what the launch agent starts Mohtaat with.
const backgroundArg = "--background"

// uninstallArg makes Mohtaat unregister its helper and login agent and exit
// without opening a window (`make flush`). Only the app that registered them
// with SMAppService can take them back.
const uninstallArg = "--uninstall"

// launchedHidden is true when the launch agent started Mohtaat at login.
func launchedHidden(args []string) bool { return slices.Contains(args, backgroundArg) }

// uninstall unregisters the login agent and the admin helper. launchd stops
// the helper on the way.
func uninstall() error {
	return errors.Join(unregisterAgent(), removeHelper())
}

// unregisterAgent removes the login agent. Removing one that is not
// registered is not an error worth showing.
func unregisterAgent() error {
	switch loginItemStatus() {
	case serviceNotRegistered, serviceUnavailable:
		return nil
	}
	return cErr(C.setAgent(0))
}

func installBackground(on, hidden bool) { C.installBackground(cBool(on), cBool(hidden)) }

func showWindow() { C.showWindow() }

func cBool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// applyKeepRunning turns running in the background on or off: the menu bar
// icon, hiding on close, and starting at login.
func applyKeepRunning(on bool) error {
	C.setKeepRunning(cBool(on))
	if !on {
		return unregisterAgent()
	}
	return cErr(C.setAgent(1))
}
