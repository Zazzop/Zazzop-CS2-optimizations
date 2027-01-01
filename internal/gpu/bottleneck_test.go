package gpu

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

func reps(n int, s LoadSample) []LoadSample { return slices.Repeat([]LoadSample{s}, n) }

func TestJudge(t *testing.T) {
	s := func(gpu, thread, core float64) LoadSample {
		return LoadSample{GPUPct: p(gpu), BusiestThread: p(thread), BusiestCore: p(core), AllCores: p(30)}
	}
	for _, x := range []struct {
		name   string
		ss     []LoadSample
		limits []string
		want   string
	}{
		{"gpu", reps(10, s(97, 95, 90)), nil, "GPU-bound"},
		{"gpu wins over a limit", reps(10, s(97, 40, 40)), []string{"fps_max 400"}, "GPU-bound"},
		{"between", reps(10, s(88, 95, 90)), nil, "unclear"},
		{"cpu by thread", reps(10, s(60, 96, 55)), nil, "CPU-bound"},
		{"cpu by core", reps(10, LoadSample{GPUPct: p(60), BusiestCore: p(85)}), nil, "CPU-bound"},
		{"another program fills a core", reps(10, s(60, 40, 99)), nil, "unclear"},
		{"capped", reps(10, s(50, 60, 55)), []string{"fps_max 200"}, "frame-capped"},
		{"cpu full and a limit", reps(10, s(50, 96, 85)), []string{"fps_max 400"}, "unclear"},
		{"nothing full", reps(10, s(50, 60, 55)), nil, "unclear"},
		{"too few", reps(4, s(97, 95, 90)), nil, "unclear"},
		{"minimised", append(reps(20, s(1, 5, 20)), reps(3, s(97, 95, 90))...), nil, "unclear"},
		{"loading does not count", append(reps(20, s(1, 5, 20)), reps(6, s(97, 95, 90))...), nil, "GPU-bound"},
		{"no counters", reps(10, LoadSample{}), nil, "unclear"},
	} {
		r := judge(x.ss, x.limits)
		if r.Verdict != x.want || r.Reason == "" {
			t.Errorf("%s: %s (%s)", x.name, r.Verdict, r.Reason)
		}
		if r.Samples == 0 && r.GPUPct != nil {
			t.Errorf("%s: a median without readings", x.name)
		}
	}
}

func TestLoadSample(t *testing.T) {
	s := loadSample(map[string]float64{
		gpuEngineCounter + "|pid_42_luid_0x0_0x1_phys_0_eng_0_engtype_3D":  70,
		gpuEngineCounter + "|pid_42_luid_0x0_0x2_phys_0_eng_0_engtype_3D":  5,
		gpuEngineCounter + "|pid_421_luid_0x0_0x1_phys_0_eng_0_engtype_3D": 99,
		coreCounter + "|0,0":      30,
		coreCounter + "|0,1":      81,
		coreCounter + "|0,_Total": 95,
		coreCounter + "|_Total":   40,
	}, 42)
	if *s.GPUPct != 70 || *s.BusiestCore != 81 || *s.AllCores != 40 {
		t.Errorf("%v %v %v", *s.GPUPct, *s.BusiestCore, *s.AllCores)
	}
	if s := loadSample(nil, 42); s.GPUPct != nil || s.BusiestCore != nil {
		t.Error("no counter must not read as 0")
	}
}

func TestThreadMeter(t *testing.T) {
	old := readThreads
	defer func() { readThreads = old }()
	const ms = 10000 // 100 ns units
	steps := []map[uintptr]int64{{1: 100 * ms, 2: 0}, {1: 600 * ms, 2: 950 * ms, 3: 5000 * ms}, nil, {1: 0}}
	readThreads = func(uint32) (map[uintptr]int64, error) {
		s := steps[0]
		steps = steps[1:]
		if s == nil {
			return nil, errors.New("ended")
		}
		return s, nil
	}
	m, now := &threadMeter{}, time.Now()
	if m.busiest(now) != nil {
		t.Error("the first reading has nothing to compare with")
	}
	// Thread 3 is new: its time is from before the interval.
	if v := m.busiest(now.Add(time.Second)); v == nil || *v != 95 {
		t.Errorf("busiest %v", val(v))
	}
	if m.busiest(now.Add(2*time.Second)) != nil || m.busiest(now.Add(3*time.Second)) != nil {
		t.Error("a failed reading must not give a value")
	}
}

func bottleneckCtx(t *testing.T, running func() bool) *cli.TestCtx {
	tc := newCtx(t)
	a, b, c, d, e, f, g, h := listProcs, bottleneckEvery, bottleneckMin, hw.OpenCounters, frameLimits, quickGPUs, openReader, readThreads
	t.Cleanup(func() {
		listProcs, bottleneckEvery, bottleneckMin, hw.OpenCounters, frameLimits, quickGPUs, openReader, readThreads = a, b, c, d, e, f, g, h
	})
	bottleneckEvery, bottleneckMin = time.Millisecond, 0
	readThreads = func(uint32) (map[uintptr]int64, error) { return nil, errors.New("no threads") }
	listProcs = func() ([]core.Proc, error) {
		if running() {
			return []core.Proc{{PID: 42, Name: "cs2.exe"}}, nil
		}
		return nil, nil
	}
	hw.OpenCounters = func([]string) (hw.Counters, error) {
		return &hw.FakeCounters{Samples: []map[string]float64{{gpuEngineCounter + "|pid_42_luid_0x0_0x1_phys_0_eng_0_engtype_3D": 98, coreCounter + "|0,0": 50, coreCounter + "|_Total": 20}}}, nil
	}
	frameLimits = func(*cli.Ctx) []string { return nil }
	quickGPUs = func(core.Registry) []hw.GPU { return []hw.GPU{{Name: "x", VRAMBytes: 1}} }
	openReader = func(*cli.Ctx, *hw.GPU) (Reader, error) {
		return fixedReader{Reading{VRAMUsedMB: p(7900), VRAMTotalMB: p(8000), Limits: []string{"sw_thermal_slowdown"}}}, nil
	}
	tc.SetJSON(true)
	return tc
}

type fixedReader struct{ v Reading }

func (f fixedReader) Read() (Reading, error) { return f.v, nil }
func (fixedReader) Source() string           { return "test" }
func (fixedReader) Close()                   {}

func TestBottleneckCommand(t *testing.T) {
	tc := bottleneckCtx(t, func() bool { return true })
	live := 0
	tc.UI.Sink = func(e core.Event) {
		if e.Kind == "data" {
			live++
		}
	}
	if err := runBottleneck(tc.Ctx, []string{"--duration", "300ms"}); err != nil {
		t.Fatal(err)
	}
	var r Bottleneck
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil || r.Verdict != "GPU-bound" || !r.Running || r.BusiestThread != nil || len(r.Hints) != 2 {
		t.Errorf("%v %+v", err, r)
	}
	if live == 0 {
		t.Error("no live samples")
	}
	if err := runBottleneck(tc.Ctx, []string{"--duration", "1h"}); !errors.Is(err, cli.ErrUsage) {
		t.Error(err)
	}
}

func TestBottleneckWithoutGame(t *testing.T) {
	tc := bottleneckCtx(t, func() bool { return false })
	hw.OpenCounters = func([]string) (hw.Counters, error) { t.Error("measured without a game"); return nil, errors.New("x") }
	if err := runBottleneck(tc.Ctx, []string{"--duration", "300ms"}); err != nil {
		t.Fatal(err)
	}
	var r Bottleneck
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil || r.Running || r.Verdict != "unclear" || r.GPUPct != nil || !strings.Contains(r.Reason, "not running") {
		t.Errorf("%v %+v", err, r)
	}
}

func TestBottleneckGameClosed(t *testing.T) {
	n := 0
	tc := bottleneckCtx(t, func() bool { n++; return n < 4 })
	start := time.Now()
	if err := runBottleneck(tc.Ctx, []string{"--duration", "1m"}); err != nil || time.Since(start) > 10*time.Second {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
	if !strings.Contains(tc.Stdout.String(), "usable readings") {
		t.Errorf("%s", tc.Stdout)
	}
}

func TestCS2Limits(t *testing.T) {
	tc := newCtx(t)
	dir := t.TempDir()
	write := func(rel, s string) {
		f := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	esc := strings.ReplaceAll(dir, `\`, `\\`)
	write("steam.exe", "")
	write(`steamapps\libraryfolders.vdf`, `"libraryfolders" { "0" { "path" "`+esc+`" "apps" { "730" "1" } } }`)
	write(`steamapps\appmanifest_730.acf`, `"AppState" { "appid" "730" "installdir" "Counter-Strike Global Offensive" }`)
	write(`steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe`, "")
	write(`config\loginusers.vdf`, `"users" { "76561197960265729" { "PersonaName" "x" "MostRecent" "1" } }`)
	cfg := `userdata\1\730\local\cfg\`
	write(cfg+"cs2_machine_convars.vcfg", `"config" { "convars" { "fps_max" "400" } }`)
	write(cfg+"cs2_video.txt", `"video.cfg" { "setting.mat_vsync" "1" }`)
	tc.Cfg.SteamPath = dir
	if got := cs2Limits(tc.Ctx); !slices.Equal(got, []string{"fps_max 400", "V-Sync in CS2"}) {
		t.Errorf("%v", got)
	}
	write(`userdata\1\config\localconfig.vdf`, `"UserLocalConfigStore" { "Software" { "Valve" { "Steam" { "apps" { "730" { "LaunchOptions" "-novid +fps_max 0" } } } } } }`)
	if got := cs2Limits(tc.Ctx); !slices.Equal(got, []string{"V-Sync in CS2"}) {
		t.Errorf("the launch option wins: %v", got)
	}
}

func TestDriverLimits(t *testing.T) {
	tc := withDriver(t, &fakeDriver{global: map[uint32]uint32{0x10835002: 300, idVsync: 0x47814940}})
	if got := driverLimits(tc.Ctx); !slices.Equal(got, []string{"V-Sync in the NVIDIA driver", "NVIDIA Max Frame Rate 300"}) {
		t.Errorf("%v", got)
	}
	tc = withDriver(t, &fakeDriver{global: map[uint32]uint32{0x10835002: 0, idVsync: 0x60925292}})
	if got := driverLimits(tc.Ctx); got != nil {
		t.Errorf("%v", got)
	}
}
