package cli

import (
	"syscall"
	"time"
	"unsafe"
)

// GetSystemTimePreciseAsFileTime (Windows 8 and later) reads the system time to 0.1 µs. Go's
// time.Now on Windows reads the time Windows updates once per timer tick (0.5 to 15.6 ms), so
// hooks run one after another could get the same time, and the spool, which keeps events in
// the order of their time, would then put them in random order (seen: a reply saved before the
// edit that preceded it).
var preciseTime = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemTimePreciseAsFileTime")

// eventNow is the time a hook event is recorded with.
func eventNow() time.Time {
	if preciseTime.Find() != nil {
		return time.Now()
	}
	var ft syscall.Filetime
	preciseTime.Call(uintptr(unsafe.Pointer(&ft)))
	return time.Unix(0, ft.Nanoseconds())
}
