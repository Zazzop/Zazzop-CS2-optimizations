package bench

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// Sources of a Summary.
const (
	sourceTimed     = "presentmon-timed"
	sourceManual    = "presentmon-manual"
	sourceImport    = "import"      // PresentMon CSV, or the CSV export of CapFrameX
	sourceCapFrameX = "capframex"   // CapFrameX record (JSON)
	sourceConsole   = "cs2-console" // the [VProf] lines CS2 prints
)

const consoleColumn = "[VProf] FPS (CS2 console)"

// hasFrames is false for results that CS2 printed: those are two numbers.
func (s *Summary) hasFrames() bool { return s.Source != sourceConsole }

// imported is one run found in a file.
type imported struct {
	s       *Summary
	copyOf  string  // file to keep as presentmon.csv
	frames  []Frame // or the frames to write there
	content string
}

type importResult struct {
	*Summary          // the first run, as before
	Sessions []string `json:"sessions"` // ids of every run stored by this import
}

func runImport(c *cli.Ctx, args []string) error {
	fs := c.Flags("benchmark import", "Stores every run found as a session. Files it reads:\n"+
		"  PresentMon CSV (default, --v1_metrics or --v2_metrics columns), CapFrameX CSV export\n"+
		"  CapFrameX record (.json): one session per run in it\n"+
		"  a console.log of CS2, or --text with the lines the benchmark map prints: [VProf] FPS: Avg=517.3, P1=183.5")
	label := fs.String("label", "", "label")
	process := fs.String("process", "", "application to analyse (default: the one with most frames)")
	spike := fs.Float64("spike-ms", 8, "absolute spike threshold")
	text := fs.String("text", "", "console text of CS2 with a [VProf] FPS line")
	last := fs.Int("last", 0, "keep only the last N runs found (a console.log also holds the results of matches)")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if (fs.NArg() == 0) == (*text == "") || *last < 0 {
		return fmt.Errorf("%w: benchmark import <file> [<file>...], or --text \"[VProf] FPS: Avg=…, P1=…\"", cli.ErrUsage)
	}
	var runs []imported
	if *text != "" {
		if runs = parseVProf(*text); len(runs) == 0 {
			return fmt.Errorf("%w: no CS2 result in the text. The line looks like this: [VProf] FPS: Avg=517.3, P1=183.5", cli.ErrUsage)
		}
		for i := range runs {
			runs[i].s.Started = time.Now()
		}
	}
	for _, p := range fs.Args() {
		found, err := readRuns(p, *process, Options{SpikeMs: *spike})
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		runs = append(runs, found...)
	}
	if *last > 0 && len(runs) > *last {
		runs = runs[len(runs)-*last:]
	}
	known := map[string]string{}
	if old, err := ListSummaries(c); err == nil {
		for _, s := range old {
			if s.Content != "" {
				known[s.Content] = s.ID
			}
		}
	}
	res := importResult{}
	var done []*Summary
	for _, r := range runs {
		s := r.s
		s.ID, s.Label, s.Content = freshID(c, *label, time.Now()), *label, r.content
		if id := known[s.Content]; id != "" {
			s.Notes = append(s.Notes, "the same run was imported before as "+id+": count it only once in a comparison")
		}
		known[s.Content] = s.ID
		if err := storeImport(c, r); err != nil {
			return err
		}
		done, res.Sessions = append(done, s), append(res.Sessions, s.ID)
	}
	res.Summary = done[0]
	return c.Emit(res, func() {
		for _, s := range done {
			renderSummary(c, s)
		}
	})
}

func storeImport(c *cli.Ctx, r imported) error {
	dir, err := sessionDir(c, r.s.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(dir, "presentmon.csv")
	switch {
	case r.copyOf != "":
		if err := copyFile(r.copyOf, dst); err != nil {
			return err
		}
	case len(r.frames) > 0:
		f, err := os.Create(dst)
		if err != nil {
			return err
		}
		err = writeFrames(f, r.s.Process, r.frames)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return saveSummary(c, r.s)
}

func contentHash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

// readRuns returns every run in a file, whatever kind of file it is.
func readRuns(path, process string, o Options) ([]imported, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	data, _ := DecodeCSVBytes(raw)
	text := strings.TrimSpace(string(data[:min(len(data), 512)]))
	var out []imported
	switch {
	case strings.HasPrefix(text, "{"):
		out, err = parseCapFrameX(data, process, o)
	case vprofRe.Match(data):
		out = parseVProf(string(data))
	default:
		var s *Summary
		if s, err = analyzeFile(path, process, o); err == nil {
			s.Source = sourceImport
			out = []imported{{s: s, copyOf: path, content: contentHash(raw)}}
		}
	}
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(path); err == nil {
		for i := range out {
			if out[i].s.Started.IsZero() {
				out[i].s.Started = st.ModTime()
			}
		}
	}
	return out, nil
}

// CS2 prints this after a benchmark map or a match; the form is known from the
// public workshop benchmark maps:
//
//	[VProf] Summary of 54846 frames.  (0 frames excluded from analysis.)
//	[VProf] FPS: Avg=187.5, P1=104.7
var (
	vprofRe       = regexp.MustCompile(`\[VProf\]\s+FPS:\s*Avg\s*=\s*(\d+(?:[.,]\d+)?)\s*,\s*P1\s*=\s*(\d+(?:[.,]\d+)?)`)
	vprofFramesRe = regexp.MustCompile(`\[VProf\]\s+Summary of (\d+) frames`)
)

func parseVProf(text string) []imported {
	var out []imported
	frames := 0
	for line := range strings.Lines(text) {
		if m := vprofFramesRe.FindStringSubmatch(line); m != nil {
			frames, _ = strconv.Atoi(m[1])
		}
		m := vprofRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		avg, p1 := parseNum(strings.Replace(m[1], ",", ".", 1)), parseNum(strings.Replace(m[2], ",", ".", 1))
		if avg > 0 {
			n := math.NaN()
			s := &Summary{Process: "cs2.exe", Source: sourceConsole, Columns: map[string]string{"ft": consoleColumn},
				Metrics: Metrics{Frames: frames, AvgFPS: avg, P1FPS: p1, DurationS: n, MinFPS: n, MaxFPS: n, MedianFPS: n, P01FPS: n, Low1AvgFPS: n, Low01AvgFPS: n, Low1IntFPS: n,
					FrameTimeAvg: 1000 / avg, FrameTimeStd: n, FrameTimeVar: n, FrameTimeMed: n, FrameTimeP99: n, SpikesPerMin: n, Consistency: n,
					Bottleneck: "unknown (CS2 prints only the average and P1)", Halves: [2]HalfMetrics{{n, n}, {n, n}}},
				Notes: []string{"numbers printed by CS2 itself: there are no single frames, so no 0.1% low, frame times or CPU/GPU split"}}
			if frames > 0 {
				s.Metrics.DurationS = float64(frames) / avg
			}
			out = append(out, imported{s: s, content: contentHash(fmt.Appendf(nil, "%d|%g|%g", frames, avg, p1))})
		}
		frames = 0
	}
	return out
}

// looseNum reads a JSON number, a number in quotes, or anything else as NaN.
type looseNum float64

func (n *looseNum) UnmarshalJSON(b []byte) error {
	*n = looseNum(parseNum(strings.Trim(string(b), `"`)))
	return nil
}

// capFrameXRecord is the part of a CapFrameX record that is used here
// (CapFrameX.Data.Session: Session, SessionInfo, SessionCaptureData).
type capFrameXRecord struct {
	Info struct {
		ProcessName  string
		CreationDate string
		Comment      string
	}
	Runs []struct {
		CaptureData struct {
			MsBetweenPresents      []looseNum
			MsBetweenDisplayChange []looseNum
			GpuActive              []looseNum
			CpuActive              []looseNum
			PresentMode            []int
			Dropped                []bool
			FrameType              []*string
		}
	}
}

// capFrameXModes are the values of EPresentMode.
var capFrameXModes = []string{"", "Hardware: Legacy Flip", "Hardware: Legacy Copy to front buffer", "Hardware: Independent Flip", "Composed: Flip",
	"Composed: Copy with GPU GDI", "Composed: Copy with CPU GDI", "Composed: Composition Atlas", "Hardware Composed: Independent Flip", "Other"}

func parseCapFrameX(data []byte, process string, o Options) ([]imported, error) {
	var rec capFrameXRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("not a readable CapFrameX record: %w", err)
	}
	if len(rec.Runs) == 0 {
		return nil, errors.New("no runs in it: not a CapFrameX record")
	}
	name := exeName(rec.Info.ProcessName)
	if process != "" && name != "" && !strings.EqualFold(process, name) {
		return nil, fmt.Errorf("the file is a capture of %s, not of %s", name, process)
	}
	var out []imported
	for i, run := range rec.Runs {
		d := run.CaptureData
		n := len(d.MsBetweenPresents)
		at := func(v []looseNum, i int) float64 {
			// CapFrameX fills columns it did not record with 0.
			if len(v) != n || !(v[i] > 0) {
				return math.NaN()
			}
			return float64(v[i])
		}
		cp := &Capture{Application: name, Encoding: "utf-8", Columns: map[string]string{"ft": "MsBetweenPresents"}}
		dropped := 0
		for k := range n {
			if len(d.FrameType) == n && d.FrameType[k] != nil && !realFrameTypes[*d.FrameType[k]] {
				cp.Generated++
				continue
			}
			ft := at(d.MsBetweenPresents, k)
			if math.IsNaN(ft) {
				continue
			}
			if len(d.Dropped) == n && d.Dropped[k] {
				dropped++
			}
			f := Frame{FrameTimeMs: ft, CPUBusyMs: at(d.CpuActive, k), GPUBusyMs: at(d.GpuActive, k), DisplayMs: at(d.MsBetweenDisplayChange, k), ClickToPhoton: math.NaN(), InputMs: math.NaN()}
			if len(d.PresentMode) == n && d.PresentMode[k] >= 0 && d.PresentMode[k] < len(capFrameXModes) {
				f.PresentMode = capFrameXModes[d.PresentMode[k]]
			}
			if !math.IsNaN(f.GPUBusyMs) {
				cp.Columns["gpu"] = "GpuActive"
			}
			if !math.IsNaN(f.CPUBusyMs) {
				cp.Columns["cpu"] = "CpuActive"
			}
			cp.Frames = append(cp.Frames, f)
		}
		if len(cp.Frames) < 2 {
			return nil, fmt.Errorf("run %d has no frame times", i+1)
		}
		if len(d.Dropped) == n {
			cp.Dropped = &dropped
		}
		s := summarize(cp, o)
		s.Source, s.Note = sourceCapFrameX, strings.TrimSpace(rec.Info.Comment)
		if name == "" {
			s.Process = "cs2.exe"
			s.Notes = append(s.Notes, "the file does not name the game: taken as CS2")
		}
		if t, err := time.Parse(time.RFC3339, rec.Info.CreationDate); err == nil {
			s.Started = t
		}
		b, _ := json.Marshal(d.MsBetweenPresents)
		out = append(out, imported{s: s, frames: cp.Frames, content: contentHash(b)})
	}
	return out, nil
}
