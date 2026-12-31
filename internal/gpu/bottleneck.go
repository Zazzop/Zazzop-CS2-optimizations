package gpu

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/steam"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/vdf"
)

// What limits the frame rate while CS2 runs. Only Windows' own counters are
// read; the game process is never opened. bench measures the same thing
// more exactly from the frames themselves, but needs PresentMon and
// administrator rights; this needs neither.

const (
	coreCounter = `\Processor Information(*)\% Processor Time`

	minBottleneckTime = 20 * time.Second
	maxBottleneckTime = 10 * time.Minute
)

// Swapped in tests.
var (
	listProcs       core.ProcessLister = core.ListProcesses
	bottleneckEvery                    = time.Second
	bottleneckMin                      = minBottleneckTime
)

// LoadSample is one reading. nil = the counter gave no value.
type LoadSample struct {
	GPUPct        *float64 `json:"gpuPct"`        // 3D load of cs2.exe
	BusiestThread *float64 `json:"busiestThread"` // of cs2.exe, 100 = one full CPU thread
	BusiestCore   *float64 `json:"busiestCore"`
	AllCores      *float64 `json:"allCores"`
	ElapsedSec    int      `json:"elapsedSec"`
	TotalSec      int      `json:"totalSec"`
}

// Bottleneck is the result of gpu bottleneck.
type Bottleneck struct {
	Running bool `json:"running"`
	// Verdict is GPU-bound, CPU-bound, frame-capped or unclear.
	Verdict       string   `json:"verdict"`
	Reason        string   `json:"reason"`
	Advice        string   `json:"advice,omitempty"`
	Samples       int      `json:"samples"` // usable ones
	GPUPct        *float64 `json:"gpuPct"`  // medians
	BusiestThread *float64 `json:"busiestThread"`
	BusiestCore   *float64 `json:"busiestCore"`
	AllCores      *float64 `json:"allCores"`
	// Limits are the frame limits found in CS2 and in NVIDIA's driver.
	Limits []string `json:"limits"`
	Hints  []string `json:"hints"`
	Method string   `json:"method"`
}

func p(v float64) *float64 { return &v }

func val(v *float64) float64 {
	if v == nil {
		return math.NaN()
	}
	return *v
}

// loadSample reads one set of counters for a process (pure).
func loadSample(s map[string]float64, pid uint32) LoadSample {
	engines := map[string]float64{}
	core, all := math.NaN(), math.NaN()
	prefix := fmt.Sprintf("pid_%d_", pid)
	for k, v := range s {
		path, inst, _ := strings.Cut(k, "|")
		switch path {
		case gpuEngineCounter:
			if strings.HasPrefix(inst, prefix) {
				engines[inst] += v
			}
		case coreCounter:
			switch {
			case strings.EqualFold(inst, "_Total"):
				all = v
			case !strings.HasSuffix(strings.ToLower(inst), "_total"): // "0,_Total" is a CPU group
				core = maxNum(core, v)
			}
		}
	}
	out := LoadSample{}
	if len(engines) > 0 { // several engines or adapters: the busiest one limits
		g := 0.0
		for _, v := range engines {
			g = math.Max(g, v)
		}
		out.GPUPct = p(math.Min(g, 100))
	}
	for _, x := range []struct {
		dst **float64
		v   float64
	}{{&out.BusiestCore, core}, {&out.AllCores, all}} {
		if !math.IsNaN(x.v) {
			*x.dst = p(math.Min(x.v, 100))
		}
	}
	return out
}

func maxNum(a, b float64) float64 {
	if math.IsNaN(a) || b > a {
		return b
	}
	return a
}

func medianOf(ss []LoadSample, f func(LoadSample) *float64) *float64 {
	var v []float64
	for _, s := range ss {
		if x := f(s); x != nil {
			v = append(v, *x)
		}
	}
	if len(v) == 0 {
		return nil
	}
	slices.Sort(v)
	n := len(v)
	return p(math.Round(5*(v[(n-1)/2]+v[n/2])) / 10)
}

// judge decides (pure). The thresholds are a rule of thumb, taken over from the
// PowerShell module and marked as such in Method: a GPU that is the limit is
// busy over 92 % of the time, because Reflex and Anti-Lag keep it just below
// 100. The load of the game's busiest thread tells if the CPU is the limit.
// The busiest core only stands in when there is no thread time: Windows moves
// threads between cores, and in a test one thread at 100 % showed as a busiest
// core of 40 to 75 %.
func judge(ss []LoadSample, limits []string) Bottleneck {
	var use []LoadSample
	for _, s := range ss {
		if val(s.GPUPct) >= 5 { // below that the game is minimised or loading
			use = append(use, s)
		}
	}
	r := Bottleneck{Running: true, Verdict: "unclear", Samples: len(use), Limits: append([]string{}, limits...), Hints: []string{},
		GPUPct:        medianOf(use, func(s LoadSample) *float64 { return s.GPUPct }),
		BusiestThread: medianOf(use, func(s LoadSample) *float64 { return s.BusiestThread }),
		BusiestCore:   medianOf(use, func(s LoadSample) *float64 { return s.BusiestCore }),
		AllCores:      medianOf(use, func(s LoadSample) *float64 { return s.AllCores }),
		Method:        "Medians of Windows' own load counters. GPU-bound: GPU at 92 % or more. CPU-bound: a CS2 thread at 90 % or more, and no frame limit. These thresholds are a rule of thumb; cs2opt bench measures it per frame."}
	if len(use) < 5 {
		r.Reason = fmt.Sprintf("Only %d usable readings. Keep the game in the foreground and play while it measures.", len(use))
		return r
	}
	facts := fmt.Sprintf("GPU %.0f %%", *r.GPUPct)
	if r.BusiestThread != nil {
		facts += fmt.Sprintf(", busiest CS2 thread %.0f %%", *r.BusiestThread)
	}
	if r.BusiestCore != nil {
		facts += fmt.Sprintf(", busiest CPU core %.0f %%", *r.BusiestCore)
	}
	limit := strings.Join(limits, " and ")
	cpuFull := val(r.BusiestThread) >= 90
	if r.BusiestThread == nil {
		cpuFull = val(r.BusiestCore) >= 80
	}
	switch {
	case *r.GPUPct >= 92:
		r.Verdict, r.Reason = "GPU-bound", facts+". The graphics card has no time left."
		r.Advice = "A lower resolution, less MSAA, shadows or effects can raise the frame rate. CPU and Windows tweaks do not."
	case *r.GPUPct >= 85:
		r.Reason = facts + ". Between the two: the limit changes with the scene."
	case cpuFull && limit == "":
		r.Verdict, r.Reason = "CPU-bound", facts+". The graphics card waits for the CPU."
		r.Advice = "Lower video settings change little. Background programs, memory speed and power settings count. This is common in CS2 at low settings."
	case !cpuFull && limit != "":
		r.Verdict, r.Reason = "frame-capped", facts+", and there is a frame limit: "+limit+". Neither part is full, so most likely the limit decides."
		r.Advice = "That is good for even frame times. Raise the limit only if you want more FPS."
	case limit != "":
		r.Reason = facts + ", and there is a frame limit: " + limit + ". If the game reaches it, the limit decides, otherwise the CPU. Compare it with the FPS in the game."
	default:
		r.Reason = facts + ". The GPU is not the limit, and no frame limit was found. No CS2 thread is full either: most likely a limit in another program or in the driver."
		if r.BusiestThread == nil {
			r.Reason = facts + ". The GPU is not the limit, and no frame limit was found. Either the CPU, whose work moves between cores, or a limit in another program."
		}
	}
	return r
}

// cs2Limits lists the frame limits in CS2's own files. internal/cs2 cannot be
// used here: it depends on the live values, which depend on this package.
func cs2Limits(c *cli.Ctx) []string {
	in, err := steam.Detect(c.Reg, c.Cfg.SteamPath)
	if err != nil || in == nil {
		return nil
	}
	u, err := in.PrimaryUser("")
	if err != nil {
		return nil
	}
	read := func(file string, keys ...string) *vdf.Node {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil
		}
		root, err := vdf.ParseString(string(b))
		if err != nil {
			return nil
		}
		return root.Path(keys...)
	}
	fps := ""
	if n := read(filepath.Join(u.CfgDir, "cs2_machine_convars.vcfg"), "config", "convars"); n != nil {
		fps = n.String("fps_max")
	}
	if n := read(in.LocalConfigPath(u), "UserLocalConfigStore", "Software", "Valve", "Steam", "apps", "730"); n != nil {
		f := strings.Fields(strings.ToLower(n.String("LaunchOptions")))
		for i := range f { // the launch option wins over the saved value
			if f[i] == "+fps_max" && i+1 < len(f) {
				fps = strings.Trim(f[i+1], `"`)
			}
		}
	}
	var out []string
	if v, err := strconv.ParseFloat(fps, 64); err == nil && v > 0 {
		out = append(out, fmt.Sprintf("fps_max %.0f", v))
	}
	if n := read(filepath.Join(u.CfgDir, "cs2_video.txt"), "video.cfg"); n != nil && n.String("setting.mat_vsync") == "1" {
		out = append(out, "V-Sync in CS2")
	}
	return out
}

// driverLimits lists the frame limits NVIDIA's driver holds for CS2.
func driverLimits(c *cli.Ctx) []string {
	d, err := openDRS()
	if err != nil {
		return nil
	}
	defer d.Close()
	prof, _, err := readDriverProfile(c, d)
	if err != nil {
		return nil
	}
	var out []string
	for _, s := range prof.Settings {
		switch {
		case s.ID == "max-fps" && s.From != "driver default" && s.Raw > 0 && s.Raw <= 1023:
			out = append(out, fmt.Sprintf("NVIDIA Max Frame Rate %d", s.Raw))
		case s.ID == "vsync" && (s.Value == "on" || strings.HasSuffix(s.Value, "-refresh")):
			out = append(out, "V-Sync in the NVIDIA driver")
		}
	}
	return out
}

// frameLimits is swapped in tests.
var frameLimits = func(c *cli.Ctx) []string { return append(cs2Limits(c), driverLimits(c)...) }

func runBottleneck(c *cli.Ctx, args []string) error {
	fs := c.Flags("gpu bottleneck", "Read-only. Measures while CS2 runs: does the GPU, the CPU or a frame limit decide the frame rate?\nStart a match or a deathmatch, start this and play on.")
	dur := fs.Duration("duration", time.Minute, "how long to measure (20s to 10m)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *dur < bottleneckMin || *dur > maxBottleneckTime {
		return fmt.Errorf("%w: --duration must be between %v and %v", cli.ErrUsage, bottleneckMin, maxBottleneckTime)
	}
	res, err := measureBottleneck(c, *dur)
	if err != nil {
		return err
	}
	return c.Emit(res, func() {
		u := c.UI
		u.Header("What limits the frame rate: " + res.Verdict)
		u.Info("%s", res.Reason)
		if res.Advice != "" {
			u.Info("%s", res.Advice)
		}
		for _, h := range res.Hints {
			u.Warn("%s", h)
		}
		if res.Samples > 0 {
			u.Info("%d readings. %s", res.Samples, res.Method)
		}
	})
}

func measureBottleneck(c *cli.Ctx, dur time.Duration) (Bottleneck, error) {
	none := Bottleneck{Verdict: "unclear", Limits: []string{}, Hints: []string{},
		Reason: "CS2 is not running, so nothing was measured. Start a match or a deathmatch, then start this again and play on."}
	ps := core.FindProcess(listProcs, "cs2.exe")
	if len(ps) == 0 {
		return none, nil
	}
	pid := ps[0].PID
	q, err := hw.OpenCounters([]string{gpuEngineCounter, coreCounter})
	if err != nil {
		return none, fmt.Errorf("Windows' performance counters are not available: %w", err)
	}
	defer q.Close()
	limits := frameLimits(c)
	var r Reader // optional: heat, power limit and video memory
	if g, err := RenderGPU(c); err == nil {
		if r, err = openReader(c, g); err == nil {
			defer r.Close()
		} else {
			r = nil
		}
	}
	var ss []LoadSample
	reasons, vramFull, gpuReads := map[string]int{}, 0, 0
	threads := &threadMeter{pid: pid}
	start := time.Now()
	threads.busiest(start)
	t := time.NewTicker(bottleneckEvery)
	defer t.Stop()
	ended := false
	for time.Since(start) < dur && !ended {
		select {
		case <-c.Done():
			ended = true
			continue
		case <-t.C:
		}
		if !slices.ContainsFunc(core.FindProcess(listProcs, "cs2.exe"), func(x core.Proc) bool { return x.PID == pid }) {
			ended = true // the game was closed: judge what there is
			continue
		}
		m, err := q.Sample()
		if err != nil {
			c.Log.Debug("bottleneck sample", "err", err.Error())
			continue
		}
		s := loadSample(m, pid)
		s.BusiestThread = threads.busiest(time.Now())
		s.ElapsedSec, s.TotalSec = int(time.Since(start).Seconds()), int(dur.Seconds())
		ss = append(ss, s)
		c.UI.Live(s)
		c.UI.Progress("measuring", min(s.ElapsedSec, s.TotalSec), s.TotalSec)
		if r != nil && val(s.GPUPct) >= 5 {
			if v, err := r.Read(); err == nil {
				gpuReads++
				for _, l := range v.Limits {
					reasons[l]++
				}
				if v.VRAMUsedMB != nil && v.VRAMTotalMB != nil && *v.VRAMTotalMB > 0 && *v.VRAMUsedMB >= 0.95**v.VRAMTotalMB {
					vramFull++
				}
			}
		}
	}
	res := judge(ss, limits)
	res.Hints = append(res.Hints, gpuHints(reasons, vramFull, gpuReads)...)
	if len(ss) == 0 && c.Err() != nil {
		return none, errors.Join(cli.ErrCancelled, c.Err())
	}
	return res, nil
}

// gpuHints names what held the graphics card back in at least a third of the
// readings.
func gpuHints(reasons map[string]int, vramFull, n int) []string {
	often := func(k ...string) bool {
		for _, x := range k {
			if n > 0 && reasons[x]*3 >= n {
				return true
			}
		}
		return false
	}
	out := []string{}
	if often("hw_thermal_slowdown", "sw_thermal_slowdown") {
		out = append(out, "The graphics card lowers its clock because of heat. Check fans, dust and case airflow first.")
	}
	if often("hw_power_brake_slowdown", "hw_slowdown") {
		out = append(out, "The graphics card is slowed down by the hardware (power supply or heat). Check the power cables of the card.")
	}
	if often("sw_power_cap") {
		out = append(out, "The graphics card runs at its power limit. That is normal under full load.")
	}
	if n > 0 && vramFull*3 >= n {
		out = append(out, "The video memory is almost full (95 % or more). A lower texture quality helps against stutter.")
	}
	return out
}
