package live

import (
	"context"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

func init() {
	Register(Source{Name: "system", Run: runSystem})
}

var (
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemTimes   = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStat = kernel32.NewProc("GlobalMemoryStatusEx")
)

type memoryStatus struct {
	length                                                      uint32
	load                                                        uint32
	total, avail, totalPage, availPage, totalVirt, availVirt, x uint64
}

// cpuTimes returns the idle and total time of all logical processors.
func cpuTimes() (idle, total uint64, ok bool) {
	var i, k, u windows.Filetime
	r, _, _ := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
	v := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	return v(i), v(k) + v(u), r != 0 // kernel time includes idle time
}

func memory() (usedMB, totalMB float64, ok bool) {
	m := memoryStatus{}
	m.length = uint32(unsafe.Sizeof(m))
	r, _, _ := procGlobalMemoryStat.Call(uintptr(unsafe.Pointer(&m)))
	const mb = 1 << 20
	return float64(m.total-m.avail) / mb, float64(m.total) / mb, r != 0
}

// load is the busy share between two samples.
func load(idle0, total0, idle1, total1 uint64) (float64, bool) {
	if total1 <= total0 || idle1 < idle0 {
		return 0, false
	}
	busy := 100 * (1 - float64(idle1-idle0)/float64(total1-total0))
	return min(max(busy, 0), 100), true
}

func runSystem(ctx context.Context, _ *cli.Ctx, update func(func(*Snapshot))) {
	update(func(s *Snapshot) {
		s.Notes["cpu.tempC"] = "CPU temperature needs a kernel driver, which this tool does not ship"
	})
	idle, total, ok := cpuTimes()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		i, tot, ok2 := cpuTimes()
		pct, valid := load(idle, total, i, tot)
		used, all, memOK := memory()
		running := cs2Running()
		update(func(s *Snapshot) {
			s.CPU.LoadPct, s.RAM.UsedMB, s.RAM.TotalMB = nil, nil, nil
			if ok && ok2 && valid {
				s.CPU.LoadPct = F(pct)
			}
			if memOK {
				s.RAM.UsedMB, s.RAM.TotalMB = F(used), F(all)
			}
			s.Game.Running = running
		})
		idle, total, ok = i, tot, ok2
	}
}

func cs2Running() bool {
	ps, err := core.ListProcesses()
	if err != nil {
		return false
	}
	for _, p := range ps {
		if strings.EqualFold(p.Name, "cs2.exe") {
			return true
		}
	}
	return false
}
