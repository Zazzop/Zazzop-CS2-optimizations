package live

import (
	"context"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/gpu"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

func init() {
	Register(Source{Name: "gpu", Run: runGPU})
	Register(Source{Name: "cpu clock", Run: runCPUClock})
}

// gpuRetry is the pause after a failed read: a driver update or reset takes
// the GPU away for some seconds.
var gpuRetry = 10 * time.Second

// Swapped in tests.
var (
	renderGPU  = gpu.RenderGPU
	openReader = gpu.OpenReader
	every      = time.Second
)

// gpuFields are the names in Snapshot.Notes.
var gpuFields = []string{"loadPct", "tempC", "clockMhz", "powerW", "vramUsedMb", "vramTotalMb"}

func runGPU(ctx context.Context, c *cli.Ctx, update func(func(*Snapshot))) {
	for ctx.Err() == nil {
		err := sampleGPU(ctx, c, update)
		if ctx.Err() != nil {
			return
		}
		update(func(s *Snapshot) {
			s.GPU = GPU{Name: s.GPU.Name}
			for _, f := range gpuFields {
				s.Notes["gpu."+f] = err.Error()
			}
		})
		wait(ctx, gpuRetry)
	}
}

// sampleGPU reads until ctx ends or a read fails.
func sampleGPU(ctx context.Context, c *cli.Ctx, update func(func(*Snapshot))) error {
	g, err := renderGPU(c)
	if err != nil {
		return err
	}
	// The reader must stop with ctx, not with the command that opened the window.
	cc := *c
	cc.Context = ctx
	r, err := openReader(&cc, g)
	if err != nil {
		return err
	}
	defer r.Close()
	for {
		v, err := r.Read()
		if err != nil {
			return err
		}
		update(func(s *Snapshot) {
			s.GPU = GPU{Name: g.Name, LoadPct: v.LoadPct, TempC: v.TempC, ClockMHz: v.ClockMHz, PowerW: v.PowerW,
				VRAMUsedMB: v.VRAMUsedMB, VRAMTotalMB: v.VRAMTotalMB, Limits: v.Limits, Source: r.Source()}
			for _, f := range gpuFields {
				if why, missing := v.Missing[f]; missing {
					s.Notes["gpu."+f] = why
				} else {
					delete(s.Notes, "gpu."+f)
				}
			}
		})
		if !wait(ctx, every) {
			return ctx.Err()
		}
	}
}

func wait(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// English counter names: PDH translates them, so they work in every language.
const (
	ctrPerf = `\Processor Information(_Total)\% Processor Performance`
	ctrFreq = `\Processor Information(_Total)\Processor Frequency`
)

// cpuMHz is the average real clock: the nominal clock times the performance
// Windows measured in the last interval (above 100 % with boost).
func cpuMHz(v map[string]float64) (float64, bool) {
	p, ok1 := v[ctrPerf]
	f, ok2 := v[ctrFreq]
	return f * p / 100, ok1 && ok2 && p > 0 && f > 0
}

func runCPUClock(ctx context.Context, _ *cli.Ctx, update func(func(*Snapshot))) {
	miss := func(why string) {
		update(func(s *Snapshot) { s.CPU.MHz, s.Notes["cpu.mhz"] = nil, why })
	}
	q, err := hw.OpenCounters([]string{ctrPerf, ctrFreq})
	if err != nil {
		miss("Windows' performance counters are not available: " + err.Error())
		return
	}
	defer q.Close()
	for {
		v, err := q.Sample()
		if mhz, ok := cpuMHz(v); err == nil && ok {
			update(func(s *Snapshot) { s.CPU.MHz = F(mhz); delete(s.Notes, "cpu.mhz") })
		} else {
			miss("Windows' performance counters gave no value")
		}
		if !wait(ctx, every) {
			return
		}
	}
}
