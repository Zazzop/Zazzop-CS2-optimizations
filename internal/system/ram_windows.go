package system

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGlobalMemory = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// RAM is the state of the memory as Windows accounts for it, in bytes.
type RAM struct {
	Total, Available        uint64
	CommitLimit, CommitFree uint64 // RAM plus page file
}

// ReadRAM asks Windows (GlobalMemoryStatusEx).
func ReadRAM() (RAM, error) {
	var s struct {
		length, load                                                          uint32
		totalPhys, availPhys, totalPage, availPage, totalVirt, availVirt, ext uint64
	}
	s.length = uint32(unsafe.Sizeof(s))
	if r, _, err := procGlobalMemory.Call(uintptr(unsafe.Pointer(&s))); r == 0 {
		return RAM{}, err
	}
	return RAM{Total: s.totalPhys, Available: s.availPhys, CommitLimit: s.totalPage, CommitFree: s.availPage}, nil
}
