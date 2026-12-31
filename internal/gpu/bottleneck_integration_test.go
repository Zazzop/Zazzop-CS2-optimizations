//go:build integration

package gpu

import (
	"runtime"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

func processCPU() time.Duration {
	var c, e, k, u windows.Filetime
	_ = windows.GetProcessTimes(windows.CurrentProcess(), &c, &e, &k, &u)
	f := func(t windows.Filetime) time.Duration {
		return time.Duration(uint64(t.HighDateTime)<<32|uint64(t.LowDateTime)) * 100
	}
	return f(k) + f(u)
}

// Read-only. No game runs in a test, so this process plays the game: one
// thread that is always busy must read as about 100 %, a sleeping one as 0.
func TestIntegrationBottleneckCounters(t *testing.T) {
	q, err := hw.OpenCounters([]string{gpuEngineCounter, coreCounter})
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	m := &threadMeter{pid: windows.GetCurrentProcessId()}
	const n = 5
	run := func(name string) (thread float64) {
		m.busiest(time.Now())
		for range n {
			time.Sleep(time.Second)
			v, err := q.Sample()
			if err != nil {
				t.Fatal(err)
			}
			s := loadSample(v, m.pid)
			s.BusiestThread = m.busiest(time.Now())
			if s.BusiestCore == nil || s.AllCores == nil || s.BusiestThread == nil {
				t.Fatalf("missing: %+v", s)
			}
			t.Logf("%s: thread %.1f core %.1f all %.1f", name, *s.BusiestThread, *s.BusiestCore, *s.AllCores)
			thread += *s.BusiestThread / n
		}
		return thread
	}
	before := processCPU()
	idle := run("idle")
	t.Logf("CPU time per sample: %v", (processCPU()-before)/n)
	stop := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		for {
			select {
			case <-stop:
				return
			default:
			}
		}
	}()
	busy := run("busy")
	close(stop)
	if idle > 20 || busy < 75 {
		t.Errorf("idle %.1f, busy %.1f", idle, busy)
	}
}
