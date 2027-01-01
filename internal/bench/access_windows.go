package bench

import (
	"math"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// isPerfLogUser reports membership in BUILTIN\Performance Log Users
// (S-1-5-32-559) via the well-known SID — locale independent.
func isPerfLogUser() bool {
	sid, err := windows.CreateWellKnownSid(windows.WinBuiltinPerfLoggingUsersSid)
	if err != nil {
		return false
	}
	// A zero token means "the effective token of the calling thread".
	ok, err := windows.Token(0).IsMember(sid)
	return err == nil && ok
}

// durationSinceBoot is the time since the last real start of Windows (a fast
// startup or sleep does not reset it).
func durationSinceBoot() time.Duration { return windows.DurationSinceBoot() }

var procGlobalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// physicalMemoryMB is the RAM Windows can use, NaN when it cannot be read.
func physicalMemoryMB() float64 {
	var m struct {
		length, load                                          uint32
		totalPhys, availPhys, totalPage, availPage, totalVirt uint64
		availVirt, availExtendedVirt                          uint64
	}
	m.length = uint32(unsafe.Sizeof(m))
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return math.NaN()
	}
	return float64(m.totalPhys) / (1 << 20)
}
