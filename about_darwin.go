//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

// showNativeAbout runs the "About Mohtaat" item of the app menu — the same item
// the menu bar offers — so the sidebar link and the menu bar open one and the
// same native dialog, with no second copy to keep in step. AppKit must be
// driven from the main thread.
static void showNativeAbout(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSMenu *appMenu = [[[NSApp mainMenu] itemAtIndex:0] submenu];
        for (NSInteger i = 0; i < [appMenu numberOfItems]; i++) {
            if ([[[appMenu itemAtIndex:i] title] hasPrefix:@"About"]) {
                [appMenu performActionForItemAtIndex:i];
                return;
            }
        }
    });
}
*/
import "C"

// ShowAbout opens the native macOS About dialog, the one the menu bar shows.
func (a *App) ShowAbout() {
	C.showNativeAbout()
}
