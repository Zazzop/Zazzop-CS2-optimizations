package bench

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// syntheticRun writes a SYNTHETIC frame file: noise around base ms with a few spikes.
func syntheticRun(t *testing.T, path string, seed uint64, base float64, frames int) {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 7))
	var fr []Frame
	for i := range frames {
		ft := base * (1 + 0.12*r.NormFloat64() + 0.15*math.Sin(float64(i)/4000))
		if r.IntN(700) == 0 {
			ft *= 3 + 2*r.Float64()
		}
		ft = max(ft, base/2)
		fr = append(fr, Frame{ft, ft * 0.9, ft * 0.5, ft, math.NaN(), math.NaN(), "Hardware: Independent Flip"})
	}
	fr[frames/2].FrameTimeMs = 180 // one hitch that would flatten the chart
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := writeFrames(f, "cs2.exe", fr); err != nil {
		t.Fatal(err)
	}
}

func syntheticGroup(t *testing.T, c *cli.Ctx, label string, at time.Time, base float64) {
	t.Helper()
	for i := range 3 {
		id := freshID(c, label, at.Add(time.Duration(i)*2*time.Minute))
		dir, _ := sessionDir(c, id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "presentmon.csv")
		syntheticRun(t, p, uint64(at.Unix())+uint64(i), base*(1+0.004*float64(i)), 12000)
		s, err := analyzeFile(p, "cs2.exe", Options{})
		if err != nil {
			t.Fatal(err)
		}
		s.ID, s.Label, s.Group, s.Run, s.Source, s.Started = id, label, newID(label, at), i+1, sourceTimed, at.Add(time.Duration(i)*2*time.Minute)
		s.Telemetry = &TelemetrySummary{CPUUtilAvg: 41, GPUUtilAvg: 55, MemUsedAvg: 9800}
		s.Env = &Env{CS2Build: "100", GPU: "SYNTHETIC GPU", Resolution: "1280x960", RefreshHz: "400", FPSMax: "0", Reflex: "on"}
		if err := saveSummary(c, s); err != nil {
			t.Fatal(err)
		}
		savePCState(c, id, &PCState{Services: map[string]string{"SysMain": map[bool]string{true: "auto, running", false: "disabled"}[base > 2.4]}})
	}
}

func TestReport(t *testing.T) {
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	day := time.Date(2026, 12, 20, 18, 0, 0, 0, time.Local)
	t.Setenv("USERNAME", "Somebody")
	t.Setenv("USERPROFILE", `C:\Users\Somebody`)
	syntheticGroup(t, tc.Ctx, "SYNTHETIC before", day, 2.6)
	syntheticGroup(t, tc.Ctx, "SYNTHETIC <script>alert(1)</script> somebody", day.Add(time.Hour), 2.3)
	out := filepath.Join(t.TempDir(), "report.html")
	args := []string{"latest", "--against", "SYNTHETIC before", "--to", out}
	if err := runReport(tc.Ctx, args); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("CS2OPT_KEEP_REPORT"); dir != "" { // to look at it in a browser
		_ = os.WriteFile(filepath.Join(dir, "compare.html"), b, 0o644)
	}
	html := string(b)
	for _, want := range []string{"Better after the change", "&lt;script&gt;", "&lt;name&gt;", "SysMain", "auto, running", "are cut at the top; the longest took 180 ms", "✓ better", "<svg", "default-src &#39;none&#39;"} {
		if !strings.Contains(html, want) && !strings.Contains(html, strings.ReplaceAll(want, "&#39;", "'")) {
			t.Errorf("%q missing", want)
		}
	}
	for _, bad := range []string{"<script", "somebody", "Somebody", "NaN", "Inf", "http://", "https://", "ZgotmplZ", "src="} {
		if strings.Contains(html, bad) {
			t.Errorf("the report contains %q", bad)
		}
	}
	checkSVG(t, html)
	if err := runReport(tc.Ctx, args); err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Errorf("overwrote a file: %v", err)
	}
	if err := runReport(tc.Ctx, append(args, "--replace")); err != nil {
		t.Error(err)
	}
	for _, a := range [][]string{{"latest"}, {"latest", "--to", "x.exe"}, {"--to", out}, {"latest", "--against", "latest", "--to", out, "--replace"}} {
		if err := runReport(tc.Ctx, a); !errors.Is(err, cli.ErrUsage) {
			t.Errorf("%v: %v", a, err)
		}
	}
	// One run alone.
	ss, _ := ListSummaries(tc.Ctx)
	one := filepath.Join(t.TempDir(), "one.html")
	if err := runReport(tc.Ctx, []string{ss[len(ss)-1].ID, "--to", one}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(one)
	if dir := os.Getenv("CS2OPT_KEEP_REPORT"); dir != "" {
		_ = os.WriteFile(filepath.Join(dir, "single.html"), b, 0o644)
	}
	if strings.Contains(string(b), "Before") || strings.Contains(string(b), "ZgotmplZ") {
		t.Error("a single run has no before")
	}
	checkSVG(t, string(b))
}

// checkSVG parses every chart and looks for coordinates outside of it.
func checkSVG(t *testing.T, html string) {
	t.Helper()
	charts := regexp.MustCompile(`(?s)<svg viewBox="0 0 (\d+) (\d+)".*?</svg>`).FindAllStringSubmatch(html, -1)
	if len(charts) == 0 {
		t.Fatal("no chart")
	}
	nums := regexp.MustCompile(`-?\d+(\.\d+)?`)
	for i, m := range charts {
		var w, h float64
		fmt.Sscan(m[1], &w)
		fmt.Sscan(m[2], &h)
		d := xml.NewDecoder(strings.NewReader(m[0]))
		for {
			tok, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("chart %d is not well-formed: %v", i, err)
			}
			e, ok := tok.(xml.StartElement)
			if !ok {
				continue
			}
			for _, a := range e.Attr {
				if a.Name.Local != "x" && a.Name.Local != "y" && a.Name.Local != "d" {
					continue
				}
				for _, n := range nums.FindAllString(a.Value, -1) {
					var v float64
					fmt.Sscan(n, &v)
					if v < 0 || v > w || (a.Name.Local == "y" && v > h) {
						t.Fatalf("chart %d: %s=%q outside %gx%g", i, a.Name.Local, n, w, h)
					}
				}
			}
		}
	}
}

func TestReportOfConsoleNumbers(t *testing.T) {
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	if err := runImport(tc.Ctx, []string{"--text", "[VProf] FPS: Avg=300, P1=150", "--label", "map"}); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "r.html")
	if err := runReport(tc.Ctx, []string{"map", "--to", out}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	if html := string(b); strings.Contains(html, "<svg") || !strings.Contains(html, "No charts: session") || !strings.Contains(html, "300.0") || strings.Contains(html, "NaN") {
		t.Error("console numbers: no chart, the reason and the average expected")
	}
}

func TestHidePersonal(t *testing.T) {
	t.Setenv("USERNAME", "ali")
	t.Setenv("USERPROFILE", `C:\Users\ali`)
	h := hidePersonal()
	for in, want := range map[string]string{`c:\users\ALI\x`: `%USERPROFILE%\x`, "Ali's run": "<name>'s run", "quality": "quality", "-novid +connect 1.2.3.4 +fps_max 0": "-novid +connect <hidden> +fps_max 0"} {
		if got := h(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}
