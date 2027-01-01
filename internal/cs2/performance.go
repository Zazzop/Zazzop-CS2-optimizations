package cs2

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// BenchmarkFacts is the newest benchmark, as 'cs2 performance' needs it.
type BenchmarkFacts struct {
	ID          string    `json:"id"`
	Label       string    `json:"label,omitempty"`
	Time        time.Time `json:"time"`
	Runs        int       `json:"runs"`
	AvgFPS      float64   `json:"avgFps"`
	P1FPS       float64   `json:"p1Fps"`
	P01FPS      float64   `json:"p01Fps"`
	Limit       string    `json:"limit"` // CPU-bound, GPU-bound, mixed, frame-capped, unknown …
	CapFPS      float64   `json:"capFps,omitempty"`
	CS2Build    string    `json:"cs2Build,omitempty"`
	GPUBoundPct float64   `json:"gpuBoundPct"`
	CPUBoundPct float64   `json:"cpuBoundPct"`
}

// ShaderCache is one shader cache folder.
type ShaderCache struct {
	Owner  string `json:"owner"`
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Empty  bool   `json:"empty"`
}

// Hooks set by the benchmark package, which already depends on this one.
var (
	// LatestBenchmarkFunc returns the newest capture of cs2.exe, nil = none.
	LatestBenchmarkFunc func(c *cli.Ctx) (*BenchmarkFacts, error)
	// ShaderCachesFunc lists the known shader cache folders.
	ShaderCachesFunc func(c *cli.Ctx, steamLibraries []string) []ShaderCache
)

type fpsCap struct {
	Value string `json:"value"`
	From  string `json:"from"` // file, launch options or "default"
}

type reflexState struct {
	Value        string `json:"value"` // 0, 1, 2 or ""
	Text         string `json:"text"`
	LaunchOption string `json:"launchOption,omitempty"` // -noreflex, -noantilag
}

type performanceReport struct {
	Findings      []advice.Finding   `json:"findings"`
	Limit         string             `json:"limit"` // what holds the FPS back, from the newest benchmark
	Benchmark     *BenchmarkFacts    `json:"benchmark"`
	Resolution    *currentResolution `json:"resolution"`
	Reflex        *reflexState       `json:"reflex"`
	FPSMax        *fpsCap            `json:"fpsMax"`
	LaunchOptions *string            `json:"launchOptions"`
	ShaderCache   []ShaderCache      `json:"shaderCache"`
	Notes         []string           `json:"notes"`
}

func (r performanceReport) CSV() ([]string, [][]string) {
	return advice.Result{Findings: r.Findings}.CSV()
}

const unknownLimit = "unknown: no benchmark yet"

func performanceCommands() []*cli.Command {
	return []*cli.Command{{Path: "cs2 performance", Summary: "One answer from video settings, launch options, Reflex, fps_max, shader cache and the newest benchmark", Run: runPerformance}}
}

func runPerformance(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 performance", "Reads only. It names what your own benchmark and settings show, never an estimated FPS gain.")
	account := fs.String("user", "", "Steam account id (default: most recent)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	rep := collectPerformance(c, *account)
	return c.Emit(rep, func() {
		u := c.UI
		u.Header("CS2 performance")
		kv := [][2]string{{"Held back by", rep.Limit}}
		if b := rep.Benchmark; b != nil {
			kv = append(kv, [2]string{"Newest benchmark", fmt.Sprintf("%s: average %.0f, 1%% low %.0f FPS", b.ID, b.AvgFPS, b.P1FPS)})
		}
		if r := rep.Resolution; r != nil {
			kv = append(kv, [2]string{"Resolution", fmt.Sprintf("%dx%d, %s, %g Hz", r.Width, r.Height, orNA(r.Mode), r.RefreshHz)})
		}
		if rep.Reflex != nil {
			kv = append(kv, [2]string{"Reflex / Anti-Lag 2", rep.Reflex.Text})
		}
		if rep.FPSMax != nil {
			kv = append(kv, [2]string{"fps_max", rep.FPSMax.Value + " (" + rep.FPSMax.From + ")"})
		}
		if rep.LaunchOptions != nil {
			kv = append(kv, [2]string{"Launch options", orNA(*rep.LaunchOptions)})
		}
		u.KV(kv)
		advice.Render(c, rep.Findings, false)
		for _, f := range rep.Findings {
			if f.Detail != "" && f.Severity != advice.OK {
				u.Info("%s: %s", f.Title, f.Detail)
			}
		}
		for _, n := range rep.Notes {
			u.Info("%s", n)
		}
	})
}

func collectPerformance(c *cli.Ctx, account string) performanceReport {
	rep := performanceReport{Findings: []advice.Finding{}, Limit: unknownLimit, Notes: []string{}, ShaderCache: []ShaderCache{}}
	add := func(f advice.Finding) {
		f.Module = "cs2"
		rep.Findings = append(rep.Findings, f)
	}
	if LatestBenchmarkFunc != nil {
		b, err := LatestBenchmarkFunc(c)
		if err != nil {
			rep.Notes = append(rep.Notes, "the benchmarks could not be read: "+err.Error())
		}
		if b != nil {
			rep.Benchmark, rep.Limit = b, b.Limit
		}
	}
	p, err := findPlace(c, account)
	if err != nil {
		rep.Notes = append(rep.Notes, "CS2's settings are not known: "+err.Error())
		benchmarkFindings(rep, add)
		return rep
	}
	if ShaderCachesFunc != nil {
		rep.ShaderCache = append(rep.ShaderCache, ShaderCachesFunc(c, p.in.Libraries)...)
	}
	if p.cfgDir == "" {
		rep.Notes = append(rep.Notes, "CS2 has not saved any settings yet: start it once")
		benchmarkFindings(rep, add)
		return rep
	}
	video := filepath.Join(p.cfgDir, "cs2_video.txt")
	launchPerformance(c, video, &rep, add)
	capPerformance(p, &rep)
	if v, err := LoadVideo(video); err != nil {
		rep.Notes = append(rep.Notes, "the video settings could not be read: "+err.Error())
	} else {
		rep.Resolution, _ = readResolution(video)
		videoPerformance(c, v, video, &rep, add)
	}
	benchmarkFindings(rep, add)
	overlayPerformance(add)
	shaderPerformance(&rep, add)
	if b := rep.Benchmark; b != nil && b.CS2Build != "" && p.in.BuildID != "" && b.CS2Build != p.in.BuildID {
		add(advice.Finding{ID: "perf-old-benchmark", Title: "CS2 was updated since the newest benchmark", Severity: advice.Info, Class: advice.ClassProven,
			Current: "measured on build " + b.CS2Build, Expected: "installed build " + p.in.BuildID, Detail: "an update can change the FPS, so measure again before you judge a setting", Confidence: "high", Fix: "cs2opt benchmark run --runs 5"})
	}
	advice.Rank(rep.Findings)
	return rep
}

func launchPerformance(c *cli.Ctx, video string, rep *performanceReport, add func(advice.Finding)) {
	user := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(video))))
	raw, _, err := readLaunchOptions(filepath.Join(user, "config", "localconfig.vdf"))
	if err != nil {
		rep.Notes = append(rep.Notes, "the launch options could not be read: "+err.Error())
		return
	}
	rep.LaunchOptions = &raw
	a := AnalyzeLaunch(raw)
	byVerdict := map[Verdict][]string{}
	for _, o := range a.Options {
		byVerdict[o.Verdict] = append(byVerdict[o.Verdict], o.Token.String())
	}
	if l := byVerdict[Harmful]; len(l) > 0 {
		add(advice.Finding{ID: "perf-launch-harmful", Title: "Launch options that can cost performance", Severity: advice.Warning, Class: advice.ClassRegression,
			Current: strings.Join(l, " "), Expected: "not set", Detail: "see 'cs2opt cs2 launch analyze' for the reason of each", Effect: "removes a possible brake",
			Risk: "low", RiskNote: "Steam must be closed", Confidence: "high", Reversal: "cs2opt rollback --last --apply", Fix: "cs2opt cs2 launch set --clean --apply"})
	}
	if l := append(byVerdict[Deprecated], byVerdict[Redundant]...); len(l) > 0 {
		add(advice.Finding{ID: "perf-launch-useless", Title: "Launch options without any effect in CS2", Severity: advice.Info, Class: advice.ClassNeutral,
			Current: strings.Join(l, " "), Detail: "they do no harm and bring no FPS; removing them only tidies up", Effect: "none on FPS", Risk: "low", Confidence: "high",
			Reversal: "cs2opt rollback --last --apply", Fix: "cs2opt cs2 launch set --clean --apply"})
	}
}

func capPerformance(p place, rep *performanceReport) {
	v, from := p.current().get("fps_max")
	if from == "" {
		from = "default"
	}
	if rep.LaunchOptions != nil {
		for _, t := range SplitLaunch(*rep.LaunchOptions) {
			if strings.EqualFold(t.Name, "+fps_max") && len(t.Args) > 0 {
				v, from = normalValue(t.Args[0]), "launch options"
			}
		}
	}
	rep.FPSMax = &fpsCap{Value: v, From: from}
}

func videoPerformance(c *cli.Ctx, v *VideoFile, path string, rep *performanceReport, add func(advice.Finding)) {
	ll := v.Get(keyLowLatency)
	rep.Reflex = &reflexState{Value: ll, Text: map[string]string{"0": "off", "1": "on", "2": "on + boost"}[ll], LaunchOption: lowLatencyOffFor(c, path)}
	if rep.Reflex.Text == "" {
		rep.Reflex.Text = "not set"
	}
	undo := "cs2opt rollback --last --apply"
	switch {
	case rep.Reflex.LaunchOption != "":
		add(advice.Finding{ID: "perf-reflex", Title: "Low latency mode is off by launch option", Severity: advice.Info, Class: advice.ClassHardware, Current: rep.Reflex.LaunchOption,
			Detail: lowLatencyOffNote(rep.Reflex.LaunchOption), Confidence: "high"})
	case ll == "0":
		add(advice.Finding{ID: "perf-reflex", Title: "Reflex / Anti-Lag 2 is off", Severity: advice.Suggest, Class: advice.ClassProven, Current: "off", Expected: "on",
			Detail: "it lowers input latency, most of all when the graphics card is the limit. It is not an FPS setting", Effect: "less input latency when GPU-bound", Risk: "low",
			RiskNote: "the fix applies the whole profile; CS2 must be closed", Confidence: "high", Reversal: undo, Fix: "cs2opt pro apply low-latency --apply"})
	}
	if v.Get("setting.mat_vsync") == "1" {
		add(advice.Finding{ID: "perf-vsync", Title: "V-Sync is on", Severity: advice.Suggest, Class: advice.ClassProven, Current: "on", Expected: "off, unless you use G-SYNC with Reflex",
			Detail: "V-Sync on its own limits FPS to the refresh rate and adds latency", Effect: "less input latency; FPS no longer tied to the refresh rate", Risk: "low", RiskNote: "tearing can appear",
			Confidence: "high", Reversal: undo, Fix: "cs2opt pro apply low-latency --apply"})
	}
	if r := rep.Resolution; r != nil && r.Mode != "" && r.Mode != "fullscreen" {
		add(advice.Finding{ID: "perf-window-mode", Title: "CS2 does not run in fullscreen", Severity: advice.Suggest, Class: advice.ClassProven, Current: r.Mode, Expected: "fullscreen",
			Detail: "in a window the desktop sets the refresh rate. Fullscreen is the simplest way to the lowest delay", Effect: "less display delay", Risk: "low", RiskNote: "Alt+Tab takes a moment longer; CS2 must be closed",
			Confidence: "medium", Reversal: undo, Fix: fmt.Sprintf("cs2opt cs2 resolution set --width %d --height %d --mode fullscreen --apply", r.Width, r.Height)})
	}
	if r := rep.Resolution; r != nil {
		if hz, ok := monitorRefresh(c, r.Width, r.Height); ok && hz > 0 && r.Mode == "fullscreen" && r.RefreshHz > 0 && r.RefreshHz < float64(hz)-1 {
			add(advice.Finding{ID: "perf-refresh", Title: "CS2 runs below the refresh rate of the monitor", Severity: advice.Warning, Class: advice.ClassProven,
				Current: fmt.Sprintf("%g Hz", r.RefreshHz), Expected: fmt.Sprintf("%d Hz", hz), Detail: "a higher refresh rate shows new frames sooner", Effect: "smoother picture and less display delay", Risk: "low",
				RiskNote: "CS2 must be closed", Confidence: "high", Reversal: undo, Fix: fmt.Sprintf("cs2opt cs2 resolution set --width %d --height %d --apply", r.Width, r.Height)})
		}
	}
	// Graphics settings only matter when the graphics card is the limit.
	prof, err := LoadProfile(c, "max-fps")
	if err != nil {
		return
	}
	var costly []string
	for _, d := range Compare(v, prof, false) {
		if d.Differs && d.Impact == ImpactFPS && d.Current != "" {
			costly = append(costly, d.Label+" "+d.Current+" → "+d.Target)
		}
	}
	if len(costly) == 0 {
		return
	}
	f := advice.Finding{ID: "perf-graphics", Title: "Graphics settings above the fastest profile", Severity: advice.Info, Class: advice.ClassHardware, Current: strings.Join(costly, "; "),
		Effect: "less work for the graphics card", Risk: "low", RiskNote: "the picture gets coarser; CS2 must be closed", Reversal: undo, Fix: "cs2opt pro apply max-fps --apply"}
	switch {
	case strings.HasPrefix(rep.Limit, "GPU"):
		f.Severity, f.Confidence = advice.Suggest, "high"
		f.Detail = "your benchmark says the graphics card is the limit, so these cost FPS on this PC. Measure before and after"
	case strings.HasPrefix(rep.Limit, "CPU"), strings.HasPrefix(rep.Limit, "frame"):
		f.Confidence = "medium"
		f.Detail = "your benchmark says the graphics card is not the limit, so lowering them will change little"
	default:
		f.Confidence = "low"
		f.Detail = "whether they cost FPS here depends on what the limit is: measure first"
	}
	add(f)
}

func benchmarkFindings(rep performanceReport, add func(advice.Finding)) {
	b := rep.Benchmark
	if b == nil {
		add(advice.Finding{ID: "perf-no-benchmark", Title: "No benchmark yet: nobody can say what holds this PC back", Severity: advice.Suggest, Class: advice.ClassProven,
			Detail: "five runs on the same route show the average, the 1% low and whether the processor or the graphics card is the limit", Effect: "tells which settings are worth changing", Risk: "low",
			Confidence: "high", Fix: "cs2opt benchmark run --label baseline --runs 5"})
		return
	}
	now := fmt.Sprintf("average %.0f, 1%% low %.0f FPS", b.AvgFPS, b.P1FPS)
	switch {
	case strings.HasPrefix(b.Limit, "frame"):
		at := ""
		if b.CapFPS > 0 {
			at = fmt.Sprintf(" at about %.0f FPS", b.CapFPS)
		}
		f := advice.Finding{ID: "perf-capped", Title: "A frame cap holds the FPS" + at, Severity: advice.Info, Class: advice.ClassProven, Current: now, Confidence: "medium",
			Detail: "the frames are evenly spaced while the graphics card has time left. That is fine if you want it (a cap the PC always reaches gives even frame times); otherwise look at fps_max, V-Sync, Reflex with G-SYNC, or a limit in the graphics driver"}
		if rep.FPSMax != nil {
			if cap, err := strconv.ParseFloat(rep.FPSMax.Value, 64); err == nil && cap > 0 && b.CapFPS > 0 && b.CapFPS > cap*0.97 && b.CapFPS < cap*1.03 {
				f.Current += ", fps_max " + rep.FPSMax.Value
				f.Detail = "the frames sit at fps_max " + rep.FPSMax.Value + " (" + rep.FPSMax.From + "). A higher cap only helps if the PC can hold it: compare both with a benchmark"
				f.Confidence, f.Effect, f.Risk, f.Reversal = "high", "shows what the PC can really do", "low", "cs2opt rollback --last --apply"
				f.Fix = "cs2opt cs2 autoexec --fps-cap 0 --apply"
			}
		}
		add(f)
	case strings.HasPrefix(b.Limit, "CPU"):
		add(advice.Finding{ID: "perf-cpu-bound", Title: "The processor is the limit", Severity: advice.Info, Class: advice.ClassHardware, Current: now, Confidence: "medium",
			Detail: fmt.Sprintf("in %.0f%% of the frames the graphics card was waiting. Lower graphics settings or another resolution will bring little; background programs, memory speed and the processor itself matter", b.CPUBoundPct)})
	case strings.HasPrefix(b.Limit, "GPU"):
		add(advice.Finding{ID: "perf-gpu-bound", Title: "The graphics card is the limit", Severity: advice.Info, Class: advice.ClassHardware, Current: now, Confidence: "medium",
			Detail: fmt.Sprintf("in %.0f%% of the frames the graphics card was busy all the time. Graphics settings and the resolution matter; Reflex keeps the latency low", b.GPUBoundPct)})
	default:
		add(advice.Finding{ID: "perf-mixed", Title: "No single limit: " + b.Limit, Severity: advice.Info, Class: advice.ClassHardware, Current: now, Confidence: "low"})
	}
}

// overlays draw over the game or record it. Whether theirs is switched on
// cannot be seen from outside, so a running one is a hint and not a fault.
var overlays = []struct{ process, name, off string }{
	{"GameOverlayUI.exe", "Steam overlay", "Steam > Settings > In Game"},
	{"gameoverlayui64.exe", "Steam overlay", "Steam > Settings > In Game"},
	{"Discord.exe", "Discord", "User Settings > Game Overlay (voice chat can stay on)"},
	{"NVIDIA Overlay.exe", "NVIDIA App overlay", "NVIDIA App > Settings > NVIDIA Overlay; Instant Replay records all the time"},
	{"NVIDIA Share.exe", "GeForce Experience overlay", "GeForce Experience > Settings > In-Game Overlay"},
	{"RadeonSoftware.exe", "AMD Software", "Settings > Preferences > In-Game Overlay, and Record & Stream > Instant Replay"},
	{"GameBar.exe", "Xbox Game Bar", "Settings > Gaming > Game Bar. Keep the app itself on a Ryzen 9 X3D"},
	{"RTSS.exe", "RivaTuner Statistics Server", "close it when you do not measure"},
	{"Overwolf.exe", "Overwolf", "close it, or its CS2 apps"},
	{"Medal.exe", "Medal", "it records all the time: Settings > Clips"},
	{"obs64.exe", "OBS Studio", "a hardware encoder and Game or Display Capture cost GPU time"},
}

func overlayPerformance(add func(advice.Finding)) {
	ps, err := processLister()
	if err != nil {
		return
	}
	var names, off []string
	for _, o := range overlays {
		if !slices.Contains(names, o.name) && slices.ContainsFunc(ps, func(p core.Proc) bool { return strings.EqualFold(p.Name, o.process) }) {
			names, off = append(names, o.name), append(off, o.name+": "+o.off)
		}
	}
	if len(names) > 0 {
		add(advice.Finding{ID: "perf-overlays", Title: "Programs with an overlay or a recorder are running", Severity: advice.Info, Class: advice.ClassHardware, Current: strings.Join(names, ", "), Confidence: "low",
			Detail: "if you do not need their overlay or recording in CS2, switch it off there. " + strings.Join(off, "; ")})
	}
}

func shaderPerformance(rep *performanceReport, add func(advice.Finding)) {
	var empty []string
	for _, s := range rep.ShaderCache {
		if s.Exists && s.Empty {
			empty = append(empty, s.Owner)
		}
	}
	if len(empty) == 0 {
		return
	}
	add(advice.Finding{ID: "perf-shader-cache", Title: "A shader cache is empty", Severity: advice.Info, Class: advice.ClassProven, Current: strings.Join(empty, ", "), Confidence: "medium",
		Detail: "after a driver or CS2 update, or after clearing the cache, the first matches stutter while shaders are built. Play a few rounds before you measure, and do not clear the cache as a routine"})
}

// GameFacts are the CS2 settings a benchmark keeps with its result, so that a
// later comparison can name what was changed. Empty = not known.
type GameFacts struct {
	LaunchOptions string
	FPSMax        string
	Reflex        string
	Video         map[string]string // every value of cs2_video.txt
}

// ReadGameFacts never fails: what cannot be read stays empty.
func ReadGameFacts(c *cli.Ctx) GameFacts {
	var g GameFacts
	p, err := findPlace(c, "")
	if err != nil || p.cfgDir == "" {
		return g
	}
	video := filepath.Join(p.cfgDir, "cs2_video.txt")
	rep := performanceReport{}
	launchPerformance(c, video, &rep, func(advice.Finding) {})
	capPerformance(p, &rep)
	if rep.LaunchOptions != nil {
		g.LaunchOptions = *rep.LaunchOptions
	}
	g.FPSMax = rep.FPSMax.Value
	if v, err := LoadVideo(video); err == nil {
		g.Reflex = v.Get(keyLowLatency)
		g.Video = map[string]string{}
		for _, kv := range v.block().Children {
			g.Video[kv.Key] = kv.Value
		}
	}
	return g
}
