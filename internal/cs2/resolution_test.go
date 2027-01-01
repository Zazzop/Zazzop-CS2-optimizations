package cs2

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

func fakeMonitor(t *testing.T, modes map[[2]int]int) {
	t.Helper()
	MaxRefreshAtFunc = func(_ *cli.Ctx, w, h int) (int, error) { return modes[[2]int{w, h}], nil }
	t.Cleanup(func() { MaxRefreshAtFunc = nil })
}

func TestAspect(t *testing.T) {
	for _, r := range knownResolutions {
		if got := aspectOf(r.Width, r.Height); got != r.Aspect {
			t.Errorf("%dx%d = %s, want %s", r.Width, r.Height, got, r.Aspect)
		}
	}
	if aspectOf(1366, 768) != "16:9" || aspectOf(1000, 1000) != "" || aspectOf(0, 0) != "" {
		t.Error("unusual formats")
	}
}

func TestDisplayMode(t *testing.T) {
	for text, want := range map[string]string{
		`"setting.fullscreen" "1" "setting.coop_fullscreen" "0"`: "fullscreen",
		`"setting.fullscreen" "1" "setting.coop_fullscreen" "1"`: "fullscreen windowed",
		`"setting.fullscreen" "0" "setting.nowindowborder" "1"`:  "fullscreen windowed",
		`"setting.fullscreen" "0" "setting.nowindowborder" "0"`:  "windowed",
		`"x" "1"`: "",
	} {
		p := t.TempDir() + `\v.txt`
		_ = os.WriteFile(p, []byte(`"video.cfg" { `+text+` }`), 0o644)
		v, err := LoadVideo(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := displayMode(v); got != want {
			t.Errorf("%s = %q, want %q", text, got, want)
		}
	}
}

func TestResolutionShowAndSet(t *testing.T) {
	tc, video, _, _ := fakeInstall(t)
	fakeMonitor(t, map[[2]int]int{{1024, 768}: 240, {1280, 960}: 360, {1920, 1080}: 400})
	tc.SetJSON(true)
	if err := runResolution(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	var rep resolutionReport
	mustJSON(t, tc.Stdout.String(), &rep)
	if c := rep.Current; c == nil || c.Width != 1024 || c.Aspect != "4:3" || c.Mode != "fullscreen" || c.RefreshHz != 144 {
		t.Errorf("current = %+v", rep.Current)
	}
	for _, o := range rep.Options {
		if o.Supported == nil || *o.Supported != (o.MaxRefreshHz > 0) || o.Current != (o.Width == 1024) {
			t.Errorf("option = %+v", o)
		}
	}
	if !strings.Contains(strings.Join(rep.Notes, " "), "144 Hz, the monitor offers 240 Hz") {
		t.Errorf("notes = %v", rep.Notes)
	}
	tc.SetJSON(false)

	orig := readText(t, video)
	applyMode(tc)
	if err := runResolutionSet(tc.Ctx, []string{"--preset", "1280x960"}); err != nil {
		t.Fatal(err)
	}
	v, _ := LoadVideo(video)
	for k, want := range map[string]string{"setting.defaultres": "1280", "setting.defaultresheight": "960", "setting.aspectratiomode": "0",
		"setting.refreshrate_numerator": "360", "setting.fullscreen": "1", "setting.mat_vsync": "1"} {
		if got := v.Get(k); got != want {
			t.Errorf("%s = %s, want %s", k, got, want)
		}
	}
	if v.Get("setting.coop_fullscreen") != "" {
		t.Error("the window mode changed without --mode")
	}
	st, _ := tc.Journal()
	ss, _ := st.Sessions()
	ss[0].Rollback(tc)
	if readText(t, video) != orig {
		t.Error("rollback is not byte-exact")
	}
	for _, args := range [][]string{{}, {"--width", "1024"}, {"--preset", "5x5"}, {"--preset", "1024x768", "--width", "1280"},
		{"--width", "1280", "--height", "960", "--mode", "windowed"}, {"--width", "1280", "--height", "960", "--refresh", "500"}} {
		if err := runResolutionSet(tc.Ctx, args); !errors.Is(err, cli.ErrUsage) {
			t.Errorf("%v: %v", args, err)
		}
	}
	// Not offered by the monitor: written with a warning, refresh untouched.
	if err := runResolutionSet(tc.Ctx, []string{"--width", "1440", "--height", "1080", "--mode", "fullscreen"}); err != nil {
		t.Fatal(err)
	}
	v, _ = LoadVideo(video)
	if v.Get("setting.refreshrate_numerator") != "144" || v.Get("setting.coop_fullscreen") != "0" || !strings.Contains(tc.Stderr.String(), "does not offer 1440x1080") {
		t.Errorf("refresh %s, output %s", v.Get("setting.refreshrate_numerator"), tc.Stderr.String())
	}
}

func TestResolutionWithoutSteam(t *testing.T) {
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	tc.Cfg.SteamPath = t.TempDir()
	fakeMonitor(t, map[[2]int]int{{1920, 1080}: 60})
	tc.SetJSON(true)
	if err := runResolution(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	var rep resolutionReport
	mustJSON(t, tc.Stdout.String(), &rep)
	if rep.Current != nil || len(rep.Options) == 0 || !strings.Contains(rep.Notes[0], "not known") {
		t.Errorf("%+v", rep)
	}
}

func TestPerformance(t *testing.T) {
	tc, video, _, gameCfg := fakeInstall(t)
	userConfigs(t, video, gameCfg)
	fakeMonitor(t, map[[2]int]int{{1024, 768}: 240})
	bench := &BenchmarkFacts{ID: "x", Time: time.Now(), Runs: 5, AvgFPS: 398, P1FPS: 250, Limit: "frame-capped", CapFPS: 399}
	LatestBenchmarkFunc = func(*cli.Ctx) (*BenchmarkFacts, error) { return bench, nil }
	ShaderCachesFunc = func(*cli.Ctx, []string) []ShaderCache {
		return []ShaderCache{{Owner: "NVIDIA", Path: "x", Exists: true, Empty: true}}
	}
	t.Cleanup(func() { LatestBenchmarkFunc, ShaderCachesFunc = nil, nil })
	byID := func() map[string]advice.Finding {
		m := map[string]advice.Finding{}
		for _, f := range collectPerformance(tc.Ctx, "").Findings {
			m[f.ID] = f
			if f.Fix != "" && (f.Confidence == "" || f.Effect == "" && f.ID != "perf-old-benchmark") {
				t.Errorf("%s: a remedy without effect or confidence", f.ID)
			}
			if strings.Contains(f.Detail+f.Effect, "+") && strings.Contains(f.Detail+f.Effect, "FPS gain") {
				t.Errorf("%s promises FPS", f.ID)
			}
		}
		return m
	}
	m := byID()
	for _, id := range []string{"perf-reflex", "perf-vsync", "perf-refresh", "perf-graphics", "perf-capped", "perf-shader-cache", "perf-launch-useless"} {
		if _, ok := m[id]; !ok {
			t.Errorf("%s missing: %v", id, m)
		}
	}
	if f := m["perf-capped"]; !strings.Contains(f.Detail, "fps_max 400") || f.Fix == "" {
		t.Errorf("cap = %+v", f)
	}
	if f := m["perf-graphics"]; f.Severity != advice.Info {
		t.Errorf("graphics settings matter only when GPU-bound: %+v", f)
	}
	oldLister := processLister
	t.Cleanup(func() { processLister = oldLister })
	processLister = func() ([]core.Proc, error) { return []core.Proc{{Name: "discord.exe"}, {Name: "obs64.exe"}}, nil }
	if err := os.WriteFile(video, []byte(strings.Replace(readText(t, video), `"setting.fullscreen"		"1"`, `"setting.fullscreen"		"0"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	bench.Limit = "GPU-bound"
	if m = byID(); m["perf-graphics"].Severity != advice.Suggest || m["perf-gpu-bound"].ID == "" {
		t.Errorf("GPU-bound: %+v", m)
	}
	if m["perf-overlays"].Current != "Discord, OBS Studio" || m["perf-window-mode"].Current == "" {
		t.Errorf("overlays = %+v, window = %+v", m["perf-overlays"], m["perf-window-mode"])
	}
	LatestBenchmarkFunc = nil
	if m = byID(); m["perf-no-benchmark"].Fix == "" {
		t.Errorf("no benchmark: %+v", m)
	}
	// Everything still answers without Steam, as one JSON document.
	tc.Cfg.SteamPath = t.TempDir()
	tc.SetJSON(true)
	if err := runPerformance(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	var rep map[string]any
	if err := json.Unmarshal(tc.Stdout.Bytes(), &rep); err != nil || rep["resolution"] != nil || len(rep["notes"].([]any)) == 0 {
		t.Errorf("%v %v", err, rep)
	}
}
