package gpu

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// threadInfo mirrors SYSTEM_THREAD_INFORMATION of winternl.h (64-bit).
type threadInfo struct {
	KernelTime, UserTime, CreateTime int64
	WaitTime                         uint32
	StartAddress                     uintptr
	PID, TID                         uintptr
	Priority, BasePriority           int32
	ContextSwitches, State, Reason   uint32
}

var _ = [1]struct{}{}[unsafe.Sizeof(threadInfo{})-80]

// threadTimes returns the CPU time of every thread of one process since it
// started, in units of 100 ns. One system call answers for the whole PC, so the
// game process is not opened. The performance counter \Thread(*) would be the
// other way: it cost 0.7 s of CPU time per reading on the test PC.
func threadTimes(pid uint32) (map[uintptr]int64, error) {
	size := uint32(1 << 20)
	for range 6 {
		buf := make([]uint64, size/8) // 8-byte alignment
		var need uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&buf[0]), size, &need)
		if errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) {
			size = need + 1<<18 // new threads can appear in between
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("NtQuerySystemInformation: %w", err)
		}
		base, end := unsafe.Pointer(&buf[0]), uintptr(min(need, size))
		for off := uintptr(0); off+unsafe.Sizeof(windows.SYSTEM_PROCESS_INFORMATION{}) <= end; {
			pi := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Add(base, off))
			if pi.UniqueProcessID == uintptr(pid) {
				out := map[uintptr]int64{}
				at := off + unsafe.Sizeof(*pi)
				for range pi.NumberOfThreads {
					if at+unsafe.Sizeof(threadInfo{}) > end {
						break
					}
					t := (*threadInfo)(unsafe.Add(base, at))
					out[t.TID] = t.KernelTime + t.UserTime
					at += unsafe.Sizeof(*t)
				}
				return out, nil
			}
			if pi.NextEntryOffset == 0 {
				break
			}
			off += uintptr(pi.NextEntryOffset)
		}
		return nil, errors.New("the process has ended")
	}
	return nil, errors.New("NtQuerySystemInformation: the process list keeps growing")
}

// readThreads is swapped in tests.
var readThreads = threadTimes

// threadMeter turns CPU times into the load of the busiest thread.
type threadMeter struct {
	pid  uint32
	last map[uintptr]int64
	at   time.Time
}

// busiest returns the load since the last call, 100 = one full CPU thread. The
// first call only starts the measurement.
func (m *threadMeter) busiest(now time.Time) *float64 {
	cur, err := readThreads(m.pid)
	last, span := m.last, now.Sub(m.at)
	m.last, m.at = cur, now
	if err != nil || last == nil || span <= 0 {
		return nil
	}
	best := 0.0
	for id, t := range cur {
		if old, ok := last[id]; ok && t > old {
			best = max(best, 100*float64(time.Duration(t-old)*100)/float64(span))
		}
	}
	return p(min(best, 100))
}
