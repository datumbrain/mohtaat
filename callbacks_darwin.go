//go:build darwin

package main

// Calls from Objective-C into Go. A file with //export may only declare in
// its preamble, so the callbacks live here, apart from the code that calls
// them.

import "C"

//export goNotificationOpened
func goNotificationOpened(check *C.char) {
	theApp.openFromNotification(C.GoString(check))
}
