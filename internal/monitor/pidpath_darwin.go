//go:build darwin

package monitor

/*
#include <libproc.h>
#include <stdlib.h>
*/
import "C"

import "unsafe"

// pidPath is the executable a process runs, from the kernel. ps prints
// whatever the process put in argv[0], which is often a bare name and can
// be anything the process likes.
func pidPath(pid int) string {
	buf := make([]byte, C.PROC_PIDPATHINFO_MAXSIZE)
	n := C.proc_pidpath(C.int(pid), unsafe.Pointer(&buf[0]), C.uint32_t(len(buf)))
	if n <= 0 {
		return ""
	}
	return string(buf[:n])
}
