package bench

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cs2"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

// Background is what Windows does while nobody uses the PC. It says nothing
// about FPS: it shows whether a debloat step really made the PC quieter.
type Background struct {
	ID        string    `json:"id"`
	Label     string    `json:"label,omitempty"`
	Taken     time.Time `json:"taken"`
	Boot      time.Time `json:"boot"`
	UptimeMin int       `json:"uptimeMin"`
	Seconds   int       `json:"seconds"`
	// Values holds the median of the samples per metric; a metric that Windows
	// did not deliver is missing.
	Values map[string]float64 `json:"values"`
	Notes  []string           `json:"notes"`
}

type backgroundMetric struct{ id, name, counter string }

const ctrGPUEngines = `\GPU Engine(*)\Utilization Percentage`

// The order of the tables. Metrics without a counter are filled in below.
var backgroundMetrics = []backgroundMetric{
	{"processes", "Processes", `\System\Processes`},
	{"threads", "Threads", `\System\Threads`},
	{"runningServices", "Running services", ""},
	{"startupPrograms", "Startup programs switched on", ""},
	{"memUsedMb", "RAM used (MB)", ctrMemAvail},
	{"commitMb", "Committed memory (MB)", `\Memory\Committed Bytes`},
	{"cpuBusyPct", "Processor busy (%)", `\Processor(_Total)\% Processor Time`},
	{"dpcPct", "DPC time (%)", `\Processor(_Total)\% DPC Time`},
	{"dpcWorstCorePct", "DPC time, busiest core (%)", `\Processor(*)\% DPC Time`},
	{"interruptPct", "Interrupt time (%)", `\Processor(_Total)\% Interrupt Time`},
	{"interruptsPerSec", "Interrupts per second", `\Processor(_Total)\Interrupts/sec`},
	{"contextSwitchesPerSec", "Context switches per second", `\System\Context Switches/sec`},
	{"gpuBusyPct", "Graphics card busy (%)", ctrGPUEngines},
}

func backgroundDir(c *cli.Ctx) string { return filepath.Join(benchRoot(c), "background") }

// backgroundEvery is shortened in tests.
var backgroundEvery = time.Second

func runBackground(c *cli.Ctx, args []string) error {
	fs := c.Flags("benchmark background", "Measures what Windows does while nobody uses the PC. Leave the PC alone until it is done.\n"+
		"It says nothing about FPS. For a fair before/after restart between the measurements and take at least 3 per side.")
	label := fs.String("label", "", "label, for example before or after")
	seconds := fs.Int("seconds", 60, "how long to measure (10-600)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *seconds < 10 || *seconds > 600 {
		return fmt.Errorf("%w: --seconds 10-600", cli.ErrUsage)
	}
	if len(core.FindProcess(processLister, "cs2.exe")) > 0 {
		return errors.New("CS2 is running: close it first, this measures the PC at rest")
	}
	up := sinceBoot()
	now := time.Now()
	b := &Background{Label: *label, Taken: now, Boot: now.Add(-up).Round(time.Second), UptimeMin: int(up.Minutes()), Seconds: *seconds, Values: map[string]float64{}, Notes: []string{}}
	if b.UptimeMin < 5 {
		b.Notes = append(b.Notes, fmt.Sprintf("Windows started %d minute(s) ago and is still busy: wait 5 minutes for a fair number", b.UptimeMin))
	}
	if err := b.measure(c); err != nil {
		return err
	}
	if err := saveBackground(c, b); err != nil {
		return err
	}
	return c.Emit(b, func() {
		c.UI.Header("Background load " + b.ID)
		var rows [][]string
		for _, m := range backgroundMetrics {
			if v, ok := b.Values[m.id]; ok {
				rows = append(rows, []string{m.name, backgroundText(v)})
			}
		}
		c.UI.Table([]string{"MEASURED AT REST", "MEDIAN"}, rows)
		for _, n := range b.Notes {
			c.UI.Info("%s", n)
		}
	})
}

func backgroundText(v float64) string {
	if v >= 100 {
		return strconvF(v, 0)
	}
	return strconvF(v, 2)
}

func (b *Background) measure(c *cli.Ctx) error {
	var paths []string
	for _, m := range backgroundMetrics {
		if m.counter != "" {
			paths = append(paths, m.counter)
		}
	}
	q, err := hw.OpenCounters(paths)
	if err != nil {
		return fmt.Errorf("the Windows performance counters are not available: %w", err)
	}
	defer q.Close()
	_, _ = q.Sample() // rates need two readings: the first one is only the start
	state := readPCState(c, cs2.GameFacts{}, b.Taken)
	total := physicalMemoryMB()
	samples := map[string][]float64{}
	sp := c.UI.Spin("measuring the PC at rest: please do not touch it")
	defer sp.Stop()
	t := time.NewTicker(backgroundEvery)
	defer t.Stop()
	for i := range b.Seconds {
		select {
		case <-c.Done():
			return cli.ErrCancelled
		case <-t.C:
		}
		v, err := q.Sample()
		if err != nil {
			continue
		}
		one := map[string]float64{}
		for _, m := range backgroundMetrics {
			if x := m.value(v, total); !math.IsNaN(x) {
				samples[m.id] = append(samples[m.id], x)
				one[m.id] = round(x, 2)
			}
		}
		c.UI.Live(map[string]any{"elapsedS": i + 1, "seconds": b.Seconds, "values": one})
		if c.UI.Sink != nil {
			c.UI.Progress("background load", i+1, b.Seconds)
		}
	}
	if len(samples) == 0 {
		return errors.New("Windows delivered no performance counter values")
	}
	for id, v := range samples {
		slices.Sort(v)
		b.Values[id] = round(QuantileR8(v, 0.5), 3)
	}
	if len(state.Services) > 0 {
		n := 0
		for _, s := range state.Services {
			if strings.HasSuffix(s, ", running") {
				n++
			}
		}
		b.Values["runningServices"] = float64(n)
	}
	b.Values["startupPrograms"] = float64(len(state.Startup))
	b.Notes = append(b.Notes, state.Missing...)
	return nil
}

func (m backgroundMetric) value(v map[string]float64, totalMB float64) float64 {
	switch m.id {
	case "runningServices", "startupPrograms":
		return math.NaN()
	case "memUsedMb":
		return totalMB - get(v, m.counter)
	case "commitMb":
		return get(v, m.counter) / (1 << 20)
	case "dpcWorstCorePct":
		worst := math.NaN()
		for k, x := range v {
			if inst, ok := strings.CutPrefix(k, m.counter+"|"); ok && inst != "_Total" && !(x <= worst) {
				worst = x
			}
		}
		return worst
	case "gpuBusyPct":
		return busiestEngine(v)
	}
	return get(v, m.counter)
}

// busiestEngine adds up what all processes do on one GPU engine and returns
// the busiest engine, as Task Manager does. The instances are named
// "pid_1_luid_0x0_0x1_phys_0_eng_0_engtype_3D".
func busiestEngine(v map[string]float64) float64 {
	engines := map[string]float64{}
	for k, x := range v {
		inst, ok := strings.CutPrefix(k, ctrGPUEngines+"|")
		if !ok || math.IsNaN(x) {
			continue
		}
		if i := strings.Index(inst, "luid_"); i >= 0 {
			engines[inst[i:]] += x
		}
	}
	busy := math.NaN()
	for _, x := range engines {
		if !(x <= busy) {
			busy = x
		}
	}
	return min(busy, 100) // NaN stays NaN
}

func saveBackground(c *cli.Ctx, b *Background) error {
	if err := os.MkdirAll(backgroundDir(c), 0o755); err != nil {
		return err
	}
	for at := b.Taken; ; at = at.Add(time.Second) {
		b.ID = newID(b.Label, at)
		p := filepath.Join(backgroundDir(c), b.ID+".json")
		if !fileExists(p) {
			return core.WriteJSONFile(p, b)
		}
	}
}

func listBackground(c *cli.Ctx) ([]*Background, error) {
	files, err := filepath.Glob(filepath.Join(backgroundDir(c), "*.json"))
	if err != nil {
		return nil, err
	}
	out := []*Background{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var b Background
		if json.Unmarshal(raw, &b) == nil && b.ID != "" {
			out = append(out, &b)
		}
	}
	// By time and not by name: in the same second "after" sorts before "before".
	slices.SortStableFunc(out, func(a, b *Background) int { return a.Taken.Compare(b.Taken) })
	return out, nil // oldest first
}

func runBackgroundList(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("benchmark background list", ""), args, false); err != nil {
		return err
	}
	l, err := listBackground(c)
	if err != nil {
		return err
	}
	return c.Emit(l, func() {
		if len(l) == 0 {
			c.UI.Info("no measurement yet — run 'cs2opt benchmark background --label before'")
			return
		}
		var rows [][]string
		for _, b := range l {
			rows = append(rows, []string{b.ID, b.Label, backgroundText(b.Values["processes"]), backgroundText(b.Values["memUsedMb"]), backgroundText(b.Values["cpuBusyPct"])})
		}
		c.UI.Table([]string{"ID", "LABEL", "PROCESSES", "RAM MB", "CPU %"}, rows)
	})
}

// BackgroundRow is one compared metric. Less is quieter in all of them.
type BackgroundRow struct {
	Metric  string   `json:"metric"`
	Name    string   `json:"name"`
	A       float64  `json:"a"`
	B       float64  `json:"b"`
	Delta   float64  `json:"delta"` // in the unit of the metric
	LowPct  *float64 `json:"lowPct"`
	HighPct *float64 `json:"highPct"`
	Verdict string   `json:"verdict"` // less, more, unclear, too-few-runs
}

// BackgroundComparison is the result of benchmark background compare.
type BackgroundComparison struct {
	A     string          `json:"a"`
	B     string          `json:"b"`
	RunsA []string        `json:"runsA"`
	RunsB []string        `json:"runsB"`
	Rows  []BackgroundRow `json:"rows"`
	Notes []string        `json:"notes"`
}

func runBackgroundCompare(c *cli.Ctx, args []string) error {
	fs := c.Flags("benchmark background compare", "Usage: cs2opt benchmark background compare <before> <after> (labels or ids)")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if fs.NArg() != 2 || strings.EqualFold(fs.Arg(0), fs.Arg(1)) {
		return fmt.Errorf("%w: benchmark background compare <before> <after>: two labels or ids, see 'cs2opt benchmark background list'", cli.ErrUsage)
	}
	all, err := listBackground(c)
	if err != nil {
		return err
	}
	pick := func(ref string) ([]*Background, error) {
		var out []*Background
		for _, b := range all {
			if b.ID == ref || strings.EqualFold(b.Label, ref) {
				out = append(out, b)
			}
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("no background measurement has the id or label %q (see 'cs2opt benchmark background list')", ref)
		}
		return out, nil
	}
	a, err := pick(fs.Arg(0))
	if err != nil {
		return err
	}
	b, err := pick(fs.Arg(1))
	if err != nil {
		return err
	}
	res := compareBackground(fs.Arg(0), a, fs.Arg(1), b)
	return c.Emit(res, func() {
		c.UI.Header(fmt.Sprintf("Background load: %s (%d) → %s (%d)", res.A, len(a), res.B, len(b)))
		var rows [][]string
		for _, r := range res.Rows {
			rows = append(rows, []string{r.Name, backgroundText(r.A), backgroundText(r.B), fmt.Sprintf("%+.2f", r.Delta), r.Verdict})
		}
		c.UI.Table([]string{"MEASURED AT REST", "BEFORE", "AFTER", "CHANGE", "RESULT"}, rows)
		for _, n := range res.Notes {
			c.UI.Info("%s", n)
		}
	})
}

func compareBackground(nameA string, a []*Background, nameB string, b []*Background) BackgroundComparison {
	res := BackgroundComparison{A: nameA, B: nameB, Rows: []BackgroundRow{}, Notes: []string{"This is the load of the PC at rest. It says nothing about FPS: measure that with 'cs2opt benchmark run'."}}
	boots := func(l []*Background) int {
		n, last := 0, time.Time{}
		for _, x := range l {
			if n == 0 || x.Boot.Sub(last).Abs() > 2*time.Minute {
				n++
			}
			last = x.Boot
		}
		return n
	}
	values := func(l []*Background, id string) []float64 {
		var out []float64
		for _, x := range l {
			if v, ok := x.Values[id]; ok {
				out = append(out, v)
			}
		}
		return out
	}
	for _, x := range a {
		res.RunsA = append(res.RunsA, x.ID)
	}
	for _, x := range b {
		res.RunsB = append(res.RunsB, x.ID)
	}
	for _, m := range backgroundMetrics {
		va, vb := values(a, m.id), values(b, m.id)
		if len(va) == 0 || len(vb) == 0 {
			continue
		}
		r := BackgroundRow{Metric: m.id, Name: m.name, A: round(geoMean(va), 3), B: round(geoMean(vb), 3), Verdict: verdictTooFew}
		r.Delta = round(r.B-r.A, 3)
		if len(va) >= minRuns && len(vb) >= minRuns {
			r.Verdict = verdictUnclear
			if iv, ok := Welch(va, vb); ok {
				r.LowPct, r.HighPct = &iv.LowPct, &iv.HighPct
				if iv.HighPct < 0 {
					r.Verdict = "less"
				} else if iv.LowPct > 0 {
					r.Verdict = "more"
				}
			}
		}
		res.Rows = append(res.Rows, r)
	}
	if len(a) < minRuns || len(b) < minRuns {
		res.Notes = append(res.Notes, fmt.Sprintf("Too few measurements to judge: take at least %d per side, one after each restart.", minRuns))
	} else if boots(a) < 2 || boots(b) < 2 {
		res.Notes = append(res.Notes, "One side was measured in a single boot. Every boot is a little different: restart between the measurements.")
	}
	return res
}
