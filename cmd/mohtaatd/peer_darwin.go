//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Security -framework CoreFoundation -lbsm
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <bsm/libbsm.h>
#include <Security/Security.h>

// checkPeer identifies the process on the other end of a Unix socket by its
// audit token (not its pid, which can be reused) and checks its code signature
// against the requirement. It returns 0 when the caller passes, with its
// effective uid in *uid.
static int checkPeer(int fd, const char *req, uid_t *uid) {
    audit_token_t tok;
    socklen_t len = sizeof(tok);
    if (getsockopt(fd, SOL_LOCAL, LOCAL_PEERTOKEN, &tok, &len) != 0) return 1;
    *uid = audit_token_to_euid(tok);

    CFDataRef data = CFDataCreate(NULL, (const UInt8 *)&tok, sizeof(tok));
    const void *keys[] = { kSecGuestAttributeAudit };
    const void *vals[] = { data };
    CFDictionaryRef attrs = CFDictionaryCreate(NULL, keys, vals, 1,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    SecCodeRef code = NULL;
    OSStatus st = SecCodeCopyGuestWithAttributes(NULL, attrs, kSecCSDefaultFlags, &code);
    CFRelease(attrs);
    CFRelease(data);
    if (st != errSecSuccess) return 2;

    CFStringRef s = CFStringCreateWithCString(NULL, req, kCFStringEncodingUTF8);
    SecRequirementRef r = NULL;
    st = SecRequirementCreateWithString(s, kSecCSDefaultFlags, &r);
    CFRelease(s);
    if (st != errSecSuccess) { CFRelease(code); return 3; }
    st = SecCodeCheckValidity(code, kSecCSDefaultFlags, r);
    CFRelease(r);
    CFRelease(code);
    return st == errSecSuccess ? 0 : 4;
}

// selfTeamID returns this binary's signing team, or NULL when it has none
// (ad-hoc or unsigned). The caller frees the result.
static char *selfTeamID(void) {
    SecCodeRef self = NULL;
    if (SecCodeCopySelf(kSecCSDefaultFlags, &self) != errSecSuccess) return NULL;
    SecStaticCodeRef stat = NULL;
    OSStatus st = SecCodeCopyStaticCode(self, kSecCSDefaultFlags, &stat);
    CFRelease(self);
    if (st != errSecSuccess) return NULL;
    CFDictionaryRef info = NULL;
    st = SecCodeCopySigningInformation(stat, kSecCSSigningInformation, &info);
    CFRelease(stat);
    if (st != errSecSuccess) return NULL;
    char *out = NULL;
    CFStringRef team = CFDictionaryGetValue(info, kSecCodeInfoTeamIdentifier);
    if (team) {
        char buf[64];
        if (CFStringGetCString(team, buf, sizeof(buf), kCFStringEncodingUTF8)) out = strdup(buf);
    }
    CFRelease(info);
    return out;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

var peerErrors = map[C.int]string{
	1: "could not read the caller's audit token",
	2: "could not identify the caller's code",
	3: "invalid signing requirement",
	4: "caller is not Mohtaat signed by this team",
}

func checkPeer(fd int, requirement string) (uint32, error) {
	req := C.CString(requirement)
	defer C.free(unsafe.Pointer(req))
	var uid C.uid_t
	if rc := C.checkPeer(C.int(fd), req, &uid); rc != 0 {
		return 0, fmt.Errorf("%s", peerErrors[rc])
	}
	return uint32(uid), nil
}

func selfTeamID() string {
	p := C.selfTeamID()
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}
