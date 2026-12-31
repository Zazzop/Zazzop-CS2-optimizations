package bench

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// SYNTHETIC record in the layout of CapFrameX.Data.Session.
const capFrameXSample = `{"Hash":"x","Info":{"ProcessName":"cs2","GameName":"Counter-Strike 2","CreationDate":"2026-12-20T18:00:00+03:00","Comment":"SYNTHETIC"},
"Runs":[
 {"CaptureData":{"TimeInSeconds":[0,0.002,0.004,0.006],"MsBetweenPresents":[2.0,3.0,"2.5",null],"MsBetweenDisplayChange":[2,3,2,0],"PresentMode":[3,3,3,3],"Dropped":[false,true,false,false],"FrameType":["Application",null,"NotSet","NotSet"],"GpuActive":[1.5,1.0,1.2,0],"CpuActive":[0,0,0,0]},"SensorData2":{}},
 {"CaptureData":{"MsBetweenPresents":[4,4,4],"FrameType":["Application","Intel XeSS-FG","Application"]}}]}`

func TestImportCapFrameXRecord(t *testing.T) {
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	p := filepath.Join(t.TempDir(), "record.json")
	if err := os.WriteFile(p, []byte("\xEF\xBB\xBF"+capFrameXSample), 0o644); err != nil {
		t.Fatal(err)
	}
	tc.SetJSON(true)
	if err := runImport(tc.Ctx, []string{p, "--label", "cfx"}); err != nil {
		t.Fatal(err)
	}
	var res struct {
		ID       string
		Sessions []string
	}
	if err := json.Unmarshal(tc.Stdout.Bytes(), &res); err != nil || len(res.Sessions) != 2 || res.ID != res.Sessions[0] {
		t.Fatalf("%v %+v", err, res)
	}
	a, err := LoadSummary(tc.Ctx, res.Sessions[0])
	if err != nil {
		t.Fatal(err)
	}
	if a.Source != sourceCapFrameX || a.Process != "cs2.exe" || a.Metrics.Frames != 3 || *a.Dropped != 1 || a.Metrics.PresentModes[0].Name != "Hardware: Independent Flip" || a.Started.Hour() != 18 {
		t.Errorf("%+v", a)
	}
	if !a.Metrics.BoundKnown || a.Columns["cpu"] != "" {
		t.Errorf("columns = %v", a.Columns)
	}
	b, _ := LoadSummary(tc.Ctx, res.Sessions[1])
	if b.Generated != 1 || b.Metrics.Frames != 2 || b.Dropped != nil || b.Metrics.BoundKnown {
		t.Errorf("%+v", b)
	}
	// The frames are kept in PresentMon's form.
	dir, _ := sessionDir(tc.Ctx, a.ID)
	back, err := analyzeFile(filepath.Join(dir, "presentmon.csv"), "cs2.exe", Options{})
	if err != nil || back.Metrics.AvgFPS != a.Metrics.AvgFPS {
		t.Errorf("stored frames: %v", err)
	}
	if err := runImport(tc.Ctx, []string{p, "--process", "other.exe"}); err == nil {
		t.Error("a capture of another game was taken")
	}
	_ = os.WriteFile(p, []byte(`{"a":1}`), 0o644)
	if err := runImport(tc.Ctx, []string{p}); err == nil || !strings.Contains(err.Error(), "not a CapFrameX record") {
		t.Errorf("foreign JSON: %v", err)
	}
}

// SYNTHETIC console output in the form CS2 prints.
const consoleSample = `12/31 11:22:31 Loading map
[VProf] Summary of 54846 frames.  (0 frames excluded from analysis.)
[VProf] FPS: Avg=187.5, P1=104.7
[VProf] Summary of 1000 frames.
12/31 11:30:00 [VProf] FPS: Avg = 200,5 , P1 = 100,5
[VProf] FPS: Avg=300, P1=150
`

func TestImportConsoleText(t *testing.T) {
	runs := parseVProf(consoleSample)
	if len(runs) != 3 || runs[0].s.Metrics.Frames != 54846 || math.Abs(runs[0].s.Metrics.DurationS-292.5) > 0.1 || runs[1].s.Metrics.AvgFPS != 200.5 ||
		runs[2].s.Metrics.Frames != 0 || !math.IsNaN(runs[2].s.Metrics.DurationS) {
		t.Fatalf("%+v", runs)
	}
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	p := filepath.Join(t.TempDir(), "console.log")
	_ = os.WriteFile(p, []byte(consoleSample), 0o644)
	if err := runImport(tc.Ctx, []string{p, "--last", "2", "--label", "map"}); err != nil {
		t.Fatal(err)
	}
	if err := runImport(tc.Ctx, []string{"--text", "[VProf] FPS: Avg=300, P1=150", "--label", "map"}); err != nil {
		t.Fatal(err)
	}
	ss, _ := ListSummaries(tc.Ctx)
	if len(ss) != 3 || ss[0].hasFrames() || !strings.Contains(strings.Join(ss[0].Notes, " "), "imported before as "+ss[1].ID) {
		t.Fatalf("%d sessions, %+v", len(ss), ss[0])
	}
	if strings.Contains(tc.Stdout.String(), "NaN") || !strings.Contains(tc.Stdout.String(), "as CS2 prints it") {
		t.Errorf("output: %s", tc.Stdout.String())
	}
	// Only what CS2 prints can be compared.
	cmp := Compare("a", ss[:1], "b", ss[1:])
	for _, d := range cmp.Deltas {
		if d.Metric != "avg_fps" && d.Metric != "p1_fps" {
			t.Errorf("%s compared without frames", d.Metric)
		}
	}
	for _, args := range [][]string{{}, {"x.csv", "--text", "y"}, {"--text", "nothing here"}} {
		if err := runImport(tc.Ctx, args); !errors.Is(err, cli.ErrUsage) {
			t.Errorf("%v: %v", args, err)
		}
	}
}

func TestConsistency(t *testing.T) {
	even := make([]float64, 100)
	for i := range even {
		even[i] = 2
	}
	if c := consistency(even); c != 100 {
		t.Errorf("even frames = %v", c)
	}
	// One late frame in ten.
	for i := 35; i < 100; i += 10 {
		even[i] = 6
	}
	if c := consistency(even); math.Abs(c-90) > 0.01 {
		t.Errorf("7 of 70 frames late = %v, want 90", c)
	}
	// A scene that slowly gets heavier is still even.
	for i := range even {
		even[i] = 2 + float64(i)*0.02
	}
	if c := consistency(even); c != 100 {
		t.Errorf("slow drift = %v", c)
	}
	if !math.IsNaN(consistency(even[:30])) {
		t.Error("too few frames")
	}
}
