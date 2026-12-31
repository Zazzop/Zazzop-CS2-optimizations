package gpu

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/gpu/nvml"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

// Reading is one cheap sample of one GPU. nil = not available; Missing then
// has the reason under the field's JSON name.
type Reading struct {
	LoadPct     *float64          `json:"loadPct"`
	TempC       *float64          `json:"tempC"`
	ClockMHz    *float64          `json:"clockMhz"`
	PowerW      *float64          `json:"powerW"`
	VRAMUsedMB  *float64          `json:"vramUsedMb"`
	VRAMTotalMB *float64          `json:"vramTotalMb"`
	Limits      []string          `json:"limits,omitempty"` // what holds the clock down
	Missing     map[string]string `json:"missing,omitempty"`
}

func (r *Reading) miss(field, why string) {
	if r.Missing == nil {
		r.Missing = map[string]string{}
	}
	r.Missing[field] = why
}

func (r *Reading) put(field string, dst **float64, v float64, err error) {
	if err == nil && !math.IsNaN(v) {
		*dst = &v
		return
	}
	why := nvml.ErrNotSupported.Error()
	if err != nil {
		why = err.Error()
	}
	r.miss(field, why)
}

// Reader samples one GPU again and again. It is used by one goroutine.
type Reader interface {
	Read() (Reading, error)
	Source() string
	Close()
}

// quickGPUs is swapped in tests.
var quickGPUs = hw.QuickGPUs

// RenderGPU picks the GPU CS2 runs on: the discrete one, unless Windows was
// told to give cs2.exe the power-saving one.
func RenderGPU(c *cli.Ctx) (*hw.GPU, error) {
	var gs []hw.GPU
	for _, g := range quickGPUs(c.Reg) {
		if !g.Virtual {
			gs = append(gs, g)
		}
	}
	if len(gs) == 0 {
		return nil, errors.New("no graphics card found")
	}
	pref := ""
	if len(gs) > 1 {
		pref = ReadWinGPUState(c.Reg, cs2ExeFunc(c), true).CS2GPUPref
	}
	return pickRenderGPU(gs, pref), nil
}

func pickRenderGPU(gs []hw.GPU, pref string) *hw.GPU {
	best := &gs[0]
	for i := range gs {
		g := &gs[i]
		switch {
		case g.Integrated != best.Integrated:
			if g.Integrated == (pref == "power") {
				best = g
			}
		case g.VRAMBytes > best.VRAMBytes:
			best = g
		}
	}
	return best
}

// openReader is swapped in tests.
var openReader = OpenReader

// OpenReader chooses the cheapest source for a GPU: NVML in this process for
// NVIDIA, one long-running nvidia-smi when NVML is missing, and Windows' own
// counters for everything else.
func OpenReader(c *cli.Ctx, g *hw.GPU) (Reader, error) {
	if g.Vendor == hw.VendorNVIDIA {
		r, err := openNVML(g)
		if err == nil {
			return r, nil
		}
		if s, serr := openSMI(c, g); serr == nil {
			return s, nil
		}
		c.Log.Debug("nvml", "err", err.Error())
	}
	return openWindows(g)
}

// ---------------------------------------------------------------- NVIDIA

type nvmlReader struct {
	d        nvml.Device
	limits   []string
	limitsAt time.Time
}

// Asking why the clock is limited took 17 ms of CPU time on a T1000, all other
// values together 2 ms. It is only of interest under load, and then not every
// second.
const (
	limitsEvery   = 5 * time.Second
	limitsMinLoad = 50
)

func openNVML(g *hw.GPU) (Reader, error) {
	if err := nvml.Open(); err != nil {
		return nil, err
	}
	ds, err := nvml.Devices()
	if err == nil {
		for _, d := range ds {
			if ven, dev, err := d.PCI(); err == nil && strings.EqualFold(fmt.Sprintf("%04X%04X", ven, dev), g.VendorID+g.DeviceID) {
				return &nvmlReader{d: d}, nil
			}
		}
		err = errors.New("NVML does not list this GPU")
	}
	nvml.Close()
	return nil, err
}

func (r *nvmlReader) Source() string { return "NVML (NVIDIA driver)" }
func (r *nvmlReader) Close()         { nvml.Close() }

func (r *nvmlReader) Read() (Reading, error) {
	var out Reading
	load, err := r.d.Load()
	if err != nil && !errors.Is(err, nvml.ErrNotSupported) {
		return out, err // driver reset or update: open again
	}
	out.put("loadPct", &out.LoadPct, load, err)
	v, err := r.d.TempC()
	out.put("tempC", &out.TempC, v, err)
	v, err = r.d.ClockMHz()
	out.put("clockMhz", &out.ClockMHz, v, err)
	v, err = r.d.PowerW()
	out.put("powerW", &out.PowerW, v, err)
	used, total, err := r.d.Memory()
	out.put("vramUsedMb", &out.VRAMUsedMB, float64(used)/(1<<20), err)
	out.put("vramTotalMb", &out.VRAMTotalMB, float64(total)/(1<<20), err)
	switch {
	case load < limitsMinLoad:
		r.limits, r.limitsAt = nil, time.Time{}
	case time.Since(r.limitsAt) >= limitsEvery:
		r.limits, _ = r.d.Limits() // optional
		r.limitsAt = time.Now()
	}
	out.Limits = r.limits
	return out, nil
}

// smiReader follows one nvidia-smi process that prints a line every second.
type smiReader struct {
	mu     sync.Mutex
	last   Sample
	at     time.Time
	err    error
	index  int
	buf    []byte
	used   []string
	cancel context.CancelFunc
}

func openSMI(c *cli.Ctx, g *hw.GPU) (Reader, error) {
	smi, err := NewSMI(c)
	if err != nil {
		return nil, err
	}
	first, err := smi.Samples()
	if err != nil {
		return nil, err
	}
	r := &smiReader{index: -1}
	for _, s := range first {
		if r.index < 0 || strings.Contains(strings.ToUpper(g.Name), strings.ToUpper(s.Name)) {
			r.index, r.last, r.at = s.Index, s, time.Now()
		}
	}
	args, used := smi.StreamArgs(time.Second)
	r.used = used
	ctx, cancel := context.WithCancel(core.WithTimeout(c, 0)) // runs as long as the window is watched
	r.cancel = cancel
	go func() {
		_, err := core.RunStreaming(ctx, c.Run, r, SMIExe, args...)
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.err = err; err == nil {
			r.err = errors.New("nvidia-smi ended")
		}
	}()
	return r, nil
}

// Write receives nvidia-smi's output in pieces of any size.
func (r *smiReader) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, p...)
	for {
		i := strings.IndexByte(string(r.buf), '\n')
		if i < 0 {
			return len(p), nil
		}
		for _, s := range ParseSamplesLenient(string(r.buf[:i]), r.used) {
			if s.Index == r.index {
				r.last, r.at = s, time.Now()
			}
		}
		r.buf = r.buf[i+1:]
	}
}

func (r *smiReader) Source() string { return "nvidia-smi" }
func (r *smiReader) Close()         { r.cancel() }

func (r *smiReader) Read() (Reading, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return Reading{}, r.err
	}
	if time.Since(r.at) > 5*time.Second {
		return Reading{}, errors.New("nvidia-smi gives no new values")
	}
	return fromSample(r.last), nil
}

func fromSample(s Sample) Reading {
	var out Reading
	out.put("loadPct", &out.LoadPct, s.Util, nil)
	out.put("tempC", &out.TempC, s.TempC, nil)
	out.put("clockMhz", &out.ClockMHz, s.ClockMHz, nil)
	out.put("powerW", &out.PowerW, s.PowerW, nil)
	out.put("vramUsedMb", &out.VRAMUsedMB, s.MemUsedMiB, nil)
	out.put("vramTotalMb", &out.VRAMTotalMB, s.MemTotalMiB, nil)
	out.Limits = s.ActiveReasons()
	return out
}

// ---------------------------------------------------------------- AMD, Intel

const gpuMemoryCounter = `\GPU Adapter Memory(*)\Dedicated Usage`

type sensorReader interface {
	Sensors() (hw.GPUSensors, error)
	Close()
}

// openSensors is swapped in tests.
var openSensors = func(l hw.LUID) (sensorReader, error) { return hw.OpenKMT(l) }

type windowsReader struct {
	g   hw.GPU
	q   hw.Counters
	kmt sensorReader
}

func openWindows(g *hw.GPU) (Reader, error) {
	q, err := hw.OpenCounters([]string{gpuEngineCounter, gpuMemoryCounter})
	if err != nil {
		return nil, fmt.Errorf("GPU performance counters unavailable: %w", err)
	}
	r := &windowsReader{g: *g, q: q}
	if a, err := openSensors(g.LUID); err == nil { // optional: load and memory work without it
		r.kmt = a
	}
	return r, nil
}

func (r *windowsReader) Source() string { return "Windows performance counters" }

func (r *windowsReader) Close() {
	r.q.Close()
	if r.kmt != nil {
		r.kmt.Close()
	}
}

func (r *windowsReader) Read() (Reading, error) {
	var out Reading
	s, err := r.q.Sample()
	if err != nil {
		return out, err
	}
	load, used, seen := adapterCounters(s, r.g.LUID)
	if seen {
		out.put("loadPct", &out.LoadPct, load, nil)
	} else {
		out.miss("loadPct", "Windows has no counters for this GPU")
	}
	if r.g.Integrated {
		const shared = "integrated graphics use the memory of the PC"
		out.miss("vramUsedMb", shared)
		out.miss("vramTotalMb", shared)
	} else {
		out.put("vramUsedMb", &out.VRAMUsedMB, used/(1<<20), nil)
		if r.g.VRAMBytes > 0 {
			out.put("vramTotalMb", &out.VRAMTotalMB, float64(r.g.VRAMBytes)/(1<<20), nil)
		}
	}
	var sens hw.GPUSensors
	if r.kmt != nil {
		sens, _ = r.kmt.Sensors()
	}
	const silent = "the graphics driver does not report it to Windows"
	if sens.TempC > 0 {
		out.TempC = &sens.TempC
	} else {
		out.miss("tempC", silent)
	}
	if sens.ClockMHz > 0 {
		out.ClockMHz = &sens.ClockMHz
	} else {
		out.miss("clockMhz", silent)
	}
	out.miss("powerW", "Windows only knows the power draw in percent, not in watts")
	return out, nil
}

// adapterCounters sums the 3D load of all programs and the used memory of one
// adapter. Several 3D engines of one adapter: the busiest one counts, as in
// Task Manager. seen is false when Windows does not know the adapter; a known
// adapter without engine counters is idle, because no program has opened it.
func adapterCounters(sample map[string]float64, l hw.LUID) (load, usedBytes float64, seen bool) {
	engines := map[string]float64{}
	usedBytes = math.NaN()
	want := strings.ToUpper(l.String())
	for k, v := range sample {
		path, inst, ok := strings.Cut(k, "|")
		inst = strings.ToUpper(inst)
		at := strings.Index(inst, want)
		if !ok || at < 0 {
			continue
		}
		seen = true
		switch path {
		case gpuEngineCounter:
			engines[inst[at:]] += v
		case gpuMemoryCounter:
			if math.IsNaN(usedBytes) {
				usedBytes = 0
			}
			usedBytes += v
		}
	}
	for _, v := range engines {
		load = math.Max(load, v)
	}
	return math.Min(load, 100), usedBytes, seen
}
