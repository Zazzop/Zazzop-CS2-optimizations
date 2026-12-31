package bench

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

//go:embed report.tmpl.html
var reportHTML string

var reportTemplate = template.Must(template.New("report").Parse(reportHTML))

// Chart geometry, in SVG units.
const (
	chartW, chartLeft, chartRight = 1000.0, 52.0, 990.0
	lineH, lineTop, lineBase      = 230.0, 12.0, 200.0
	histH, histTop, histBase      = 260.0, 12.0, 228.0
	hitSlices                     = 100
)

type (
	reportSide struct{ Name, RunText string }
	reportTile struct{ Label, Value, Delta, Class, Note string }
	reportRow  struct{ Name, A, B, Change, Range, Verdict, Class string }
	reportRun  struct {
		Side, Started, Name, Seconds, Avg, P1, P01, Even, CPU, GPU, RAM, Limit string
	}
	chartTick struct {
		Pos, TextPos float64
		Label        string
	}
	chartHit struct {
		X, Y, W, H float64
		Text       string
	}
	lineChart struct {
		Name, KeyClass, Class, Alt, Path, RefLabel, Cut string
		W, H, Base, RefY                                float64
		XTicks, YTicks                                  []chartTick
		Hits                                            []chartHit
	}
	histBar   struct{ Class, Path string }
	histChart struct {
		W, H, Base     float64
		XTicks, YTicks []chartTick
		Bars           []histBar
		Hits           []chartHit
		Rows           []reportRow
	}
	report struct {
		Title, Subtitle, Verdict, Rule, Footer string
		Compared                               bool
		Before, After                          reportSide
		Left, Right, TickX                     float64
		Tiles                                  []reportTile
		Deltas                                 []reportRow
		Lines                                  []lineChart
		Hist                                   *histChart
		Runs                                   []reportRun
		Changes                                []PCChange
		Facts                                  []reportRow
		Notes                                  []string
	}
)

type reportResult struct {
	File    string   `json:"file"`
	Runs    []string `json:"runs"`
	Against []string `json:"against"`
	Verdict string   `json:"verdict,omitempty"`
}

func runReport(c *cli.Ctx, args []string) error {
	fs := c.Flags("benchmark report", "Writes one HTML file with charts that opens in any browser: no scripts, no internet, no user or computer name in it.\n"+
		"<id> is a run, a group, a label or latest.")
	to := fs.String("to", "", "the HTML file to write")
	against := fs.String("against", "", "the runs from before the change (id, group or label)")
	replace := fs.Bool("replace", false, "overwrite an existing file")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(*to))
	if fs.NArg() != 1 || (ext != ".html" && ext != ".htm") {
		return fmt.Errorf("%w: benchmark report <id> [--against <id>] --to FILE.html", cli.ErrUsage)
	}
	if _, err := os.Stat(*to); err == nil && !*replace {
		return fmt.Errorf("%s exists already: choose another name or add --replace", *to)
	}
	after, err := Resolve(c, fs.Arg(0))
	if err != nil {
		return err
	}
	var before *RunSet
	if *against != "" {
		b, err := Resolve(c, *against)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(b.IDs, func(id string) bool { return slices.Contains(after.IDs, id) }) {
			return fmt.Errorf("%w: the same run is on both sides", cli.ErrUsage)
		}
		before = &b
	}
	html, verdict, err := buildReport(c, after, before, time.Now())
	if err != nil {
		return err
	}
	if err := os.WriteFile(*to, html, 0o644); err != nil {
		return err
	}
	res := reportResult{File: *to, Runs: after.IDs, Against: []string{}, Verdict: verdict}
	if before != nil {
		res.Against = before.IDs
	}
	c.UI.OK("report written: %s", *to)
	return c.Emit(res, func() {})
}

func buildReport(c *cli.Ctx, after RunSet, before *RunSet, now time.Time) ([]byte, string, error) {
	hide := hidePersonal()
	name := func(s RunSet) string { return hide(orText(s.Runs[0].Label, s.Ref)) }
	runText := func(s RunSet) string {
		if len(s.Runs) == 1 {
			return "1 run"
		}
		return fmt.Sprintf("%d runs", len(s.Runs))
	}
	r := report{Rule: consistencyRule, Left: chartLeft, Right: chartRight, TickX: chartLeft - 8, After: reportSide{name(after), runText(after)}, Compared: before != nil,
		Footer: "Written by cs2opt " + core.Version + " on " + now.Format("2006-01-02 15:04") + "."}
	r.Title = "CS2 benchmark: " + r.After.Name
	r.Subtitle = fmt.Sprintf("%s, %s. %s.", after.First.Local().Format("2 January 2006"), r.After.RunText, howMeasured(after.Runs))
	sides := []RunSet{after}
	verdict := ""
	var cmp Comparison
	if before != nil {
		r.Before = reportSide{name(*before), runText(*before)}
		r.Title = "CS2 benchmark: " + r.Before.Name + " and " + r.After.Name
		cmp = compareWithState(c, before.Ref, before.Runs, after.Ref, after.Runs)
		verdict = cmp.Verdict
		r.Verdict = hide(strings.NewReplacer("B is better", "Better after the change", "B is worse", "Worse after the change").Replace(cmp.Summary))
		for _, x := range cmp.Changes {
			r.Changes = append(r.Changes, PCChange{x.Kind, hide(x.Name), hide(x.Before), hide(x.After)})
		}
		for _, n := range cmp.Notes {
			r.Notes = append(r.Notes, hide(n))
		}
		r.Deltas = deltaRows(cmp.Deltas)
		sides = []RunSet{*before, after}
	}
	seen := map[string]bool{}
	for _, s := range sides {
		for _, x := range s.Runs {
			for _, n := range x.Notes {
				if n = hide(n); !seen[n] {
					seen[n] = true
					r.Notes = append(r.Notes, n)
				}
			}
			if x.Metrics.Capped && !seen["cap"] {
				seen["cap"] = true
				r.Notes = append(r.Notes, x.Metrics.CapNote)
			}
		}
	}
	r.Tiles = tiles(after, before, cmp)
	r.Facts = factRows(after, before)
	for i, s := range sides {
		side := "After"
		if i == 0 && before != nil {
			side = "Before"
		}
		for _, x := range s.Runs {
			r.Runs = append(r.Runs, runRow(x, side, hide))
		}
	}
	if err := r.charts(c, after, before); err != nil {
		// The statistics are still worth a report; the reason goes into it.
		r.Notes = append(r.Notes, "No charts: "+hide(err.Error())+".")
	}
	var b bytes.Buffer
	if err := reportTemplate.Execute(&b, r); err != nil {
		return nil, "", err
	}
	return b.Bytes(), verdict, nil
}

func orText(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func howMeasured(runs []*Summary) string {
	switch runs[0].Source {
	case sourceConsole:
		return "Numbers printed by CS2 itself"
	case sourceCapFrameX:
		return "Imported from CapFrameX"
	case sourceImport:
		return "Imported frame file"
	}
	return "Measured with PresentMon"
}

// hidePersonal returns a function that takes the user name, the computer name
// and the user folder out of a text. A report is made to be passed on.
func hidePersonal() func(string) string {
	type rule struct {
		re *regexp.Regexp
		to string
	}
	rules := []rule{{regexp.MustCompile(`(?i)(\+(?:password|rcon_password|connect|sv_password)\s+)\S+`), "${1}<hidden>"}}
	if p := os.Getenv("USERPROFILE"); p != "" {
		rules = append(rules, rule{regexp.MustCompile(`(?i)` + regexp.QuoteMeta(p)), "%USERPROFILE%"})
	}
	host, _ := os.Hostname()
	for _, n := range []string{os.Getenv("USERNAME"), host} {
		if len(n) >= 3 {
			rules = append(rules, rule{regexp.MustCompile(`(?i)(^|[^\pL\pN_])` + regexp.QuoteMeta(n) + `($|[^\pL\pN_])`), "${1}<name>${2}"})
		}
	}
	return func(s string) string {
		for _, r := range rules {
			s = r.re.ReplaceAllString(s, r.to)
		}
		return s
	}
}

func fpsText(v float64) string {
	if !(v > 0) || math.IsInf(v, 0) {
		return "n/a"
	}
	return strconvF(v, 1)
}

func typical(s RunSet, get func(Metrics) float64) float64 { return geoMean(metricValues(s.Runs, get)) }

func tiles(after RunSet, before *RunSet, cmp Comparison) []reportTile {
	var out []reportTile
	add := func(label, unit string, digits int, get func(Metrics) float64, metric string) {
		v := typical(after, get)
		t := reportTile{Label: label, Value: "n/a", Note: "not in this data"}
		if v > 0 {
			t.Value, t.Note = strconvF(v, digits)+unit, ""
			if len(after.Runs) > 1 {
				t.Note = "typical of " + fmt.Sprint(len(after.Runs)) + " runs"
			}
		}
		if before != nil && v > 0 {
			if w := typical(*before, get); w > 0 {
				t.Note = "before: " + strconvF(w, digits) + unit
				for _, d := range cmp.Deltas {
					// Only a proven difference gets a colour and an arrow.
					if d.Metric == metric && (d.Verdict == verdictBetter || d.Verdict == verdictWorse) {
						t.Delta, t.Class = "▲ "+signed(d.DeltaPct), "up"
						if *d.DeltaPct < 0 {
							t.Delta = "▼ " + signed(d.DeltaPct)
						}
						if d.Verdict == verdictWorse {
							t.Class = "down"
						}
					}
				}
			}
		}
		out = append(out, t)
	}
	add("Average FPS", "", 1, func(m Metrics) float64 { return m.AvgFPS }, "avg_fps")
	add("1% low (P1) FPS", "", 1, func(m Metrics) float64 { return m.P1FPS }, "p1_fps")
	add("0.1% low (P0.1) FPS", "", 1, func(m Metrics) float64 { return m.P01FPS }, "")
	add("Even frames", "%", 1, func(m Metrics) float64 { return m.Consistency }, "")
	return append(out, reportTile{Label: "Held back by", Value: limitWord(after.Bottleneck), Note: after.Bottleneck})
}

func limitWord(b string) string {
	switch {
	case strings.HasPrefix(b, "CPU"):
		return "Processor"
	case strings.HasPrefix(b, "GPU"):
		return "Graphics card"
	case strings.HasPrefix(b, "frame"):
		return "Frame cap"
	case b == "mixed":
		return "Mixed"
	}
	return "Not known"
}

var metricNames = map[string]string{"avg_fps": "Average FPS", "p1_fps": "1% low (P1) FPS", "input_latency_ms": "Input latency (ms)", "p0.1_fps": "0.1% low (P0.1) FPS",
	"low1_avg_fps": "Average of the slowest 1% (FPS)", "frametime_std_ms": "Spread of the frame times (ms)", "spikes_per_min": "Spikes per minute", "consistency_pct": "Even frames (%)"}

func deltaRows(ds []Delta) []reportRow {
	var out []reportRow
	for _, d := range ds {
		digits := 1
		if strings.HasSuffix(d.Metric, "_ms") {
			digits = 2
		}
		row := reportRow{Name: orText(metricNames[d.Metric], d.Metric), A: strconvF(d.A, digits), B: strconvF(d.B, digits), Change: "–", Range: "–"}
		if d.DeltaPct != nil {
			row.Change = signed(d.DeltaPct)
		}
		if d.LowPct != nil {
			row.Range = signed(d.LowPct) + " to " + signed(d.HighPct)
		}
		switch d.Verdict {
		case verdictBetter:
			row.Verdict, row.Class = "✓ better", "up"
		case verdictWorse:
			row.Verdict, row.Class = "✗ worse", "down"
		case verdictUnclear:
			row.Verdict = "no difference proven"
		case verdictTooFew:
			row.Verdict = "too few runs"
		default:
			row.Verdict = "not judged"
		}
		out = append(out, row)
	}
	return out
}

func runRow(s *Summary, side string, hide func(string) string) reportRun {
	p := historyPoint(s)
	f := func(v *float64, digits int, unit string) string {
		if v == nil {
			return "n/a"
		}
		return strconvF(*v, digits) + unit
	}
	name := hide(orText(s.Label, s.ID))
	if s.Run > 0 {
		name += fmt.Sprintf(" #%d", s.Run)
	}
	return reportRun{Side: side, Started: s.Started.Local().Format("2006-01-02 15:04"), Name: name, Seconds: f(p.Seconds, 0, ""), Avg: f(p.AvgFPS, 1, ""), P1: f(p.P1FPS, 1, ""), P01: f(p.P01FPS, 1, ""),
		Even: f(p.Consistency, 1, "%"), CPU: f(p.CPUPct, 0, "%"), GPU: f(p.GPUPct, 0, "%"), RAM: f(p.RAMUsedMB, 0, " MB"), Limit: limitWord(s.Metrics.Bottleneck)}
}

func factRows(after RunSet, before *RunSet) []reportRow {
	fields := []struct {
		name string
		get  func(*Env) string
	}{
		{"CS2 build", func(e *Env) string { return e.CS2Build }}, {"Windows build", func(e *Env) string { return e.Windows }}, {"Graphics card", func(e *Env) string { return e.GPU }},
		{"Graphics driver", func(e *Env) string { return e.Driver }}, {"Resolution", func(e *Env) string { return e.Resolution }}, {"Refresh rate (Hz)", func(e *Env) string { return e.RefreshHz }},
		{"fps_max", func(e *Env) string { return e.FPSMax }}, {"Reflex", func(e *Env) string { return e.Reflex }}, {"HAGS", func(e *Env) string { return e.HAGS }},
	}
	get := func(s *RunSet, f func(*Env) string) string {
		if s == nil {
			return ""
		}
		for _, x := range s.Runs {
			if x.Env != nil {
				return f(x.Env)
			}
		}
		return ""
	}
	var out []reportRow
	for _, f := range fields {
		a, b := get(&after, f.get), get(before, f.get)
		if a != "" || b != "" {
			out = append(out, reportRow{Name: f.name, A: orText(a, "not known"), B: orText(b, "not known")})
		}
	}
	return out
}

// ---------------------------------------------------------------- charts

func (r *report) charts(c *cli.Ctx, after RunSet, before *RunSet) error {
	type side struct {
		fr   *FrameSeries
		ft   []float64
		name string
	}
	load := func(s RunSet, name string) (side, error) {
		run := middleRun(s.Runs)
		fr, ft, err := frameTimes(c, run, 2*maxPoints)
		if len(s.Runs) > 1 {
			name += fmt.Sprintf(", run %d of %d", slices.Index(s.Runs, run)+1, len(s.Runs))
		}
		return side{fr, ft, name}, err
	}
	a, err := load(after, r.After.Name)
	if err != nil {
		return err
	}
	all := []side{a}
	if before != nil {
		b, err := load(*before, r.Before.Name)
		if err != nil {
			return err
		}
		b.name, all[0].name = "Before: "+b.name, "After: "+all[0].name
		all = []side{b, all[0]}
	}
	top, seconds := 0.0, 0.0
	for _, s := range all {
		sorted := slices.Sorted(slices.Values(s.ft))
		// One loading hitch must not flatten the rest of the chart.
		top = max(top, min(sorted[len(sorted)-1], max(4*s.fr.MedianMs, 1.3*QuantileR8(sorted, 0.999))))
		seconds = max(seconds, s.fr.Seconds)
	}
	for i, s := range all {
		class := "1"
		if len(all) == 2 && i == 0 {
			class = "2"
		}
		l := drawLine(s.fr, s.ft, top, seconds)
		l.Name, l.Class = s.name, "c"+class
		if class == "2" {
			l.KeyClass = "b"
		}
		l.Alt = fmt.Sprintf("Frame times of %s: median %s ms, 99%% of the frames below %s ms", s.name, trimF(s.fr.MedianMs), trimF(s.fr.P99Ms))
		r.Lines = append(r.Lines, l)
	}
	if len(all) == 2 {
		r.Hist = drawHistogram(all[1].ft, all[0].ft)
	} else {
		r.Hist = drawHistogram(a.ft, nil)
	}
	return nil
}

// niceTicks gives about n round steps from 0 to top.
func niceTicks(top float64, n int) (ticks []float64, step float64) {
	raw := top / float64(n)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	step = 10 * mag
	for _, m := range []float64{1, 2, 5} {
		if m*mag >= raw {
			step = m * mag
			break
		}
	}
	for v := 0.0; v <= top*1.0001; v += step {
		ticks = append(ticks, v)
	}
	return ticks, step
}

func num(v float64) float64 { return round(v, 2) }

func drawLine(fr *FrameSeries, ft []float64, top, seconds float64) lineChart {
	x := func(sec float64) float64 { return num(chartLeft + (chartRight-chartLeft)*sec/seconds) }
	y := func(ms float64) float64 { return num(lineBase - (lineBase-lineTop)*min(ms, top)/top) }
	l := lineChart{W: chartW, H: lineH, Base: lineBase, RefY: y(fr.MedianMs), RefLabel: "median " + trimF(fr.MedianMs) + " ms"}
	ticks, _ := niceTicks(top, 4)
	for _, v := range ticks {
		label := trimF(v)
		if v > 0 {
			label += " ms"
		}
		l.YTicks = append(l.YTicks, chartTick{y(v), y(v) + 4, label})
	}
	ticks, _ = niceTicks(seconds, 8)
	for _, v := range ticks {
		l.XTicks = append(l.XTicks, chartTick{x(v), lineBase + 18, trimF(v) + " s"})
	}
	var b strings.Builder
	for i, p := range fr.Series {
		cmd := "L"
		if i == 0 {
			cmd = "M"
		}
		fmt.Fprintf(&b, "%s%g %g", cmd, x(p[0]), y(p[1]))
	}
	l.Path = b.String()
	cut, longest := 0, 0.0
	for _, v := range ft {
		longest = max(longest, v)
		if v > top {
			cut++
		}
	}
	if cut > 0 {
		l.Cut = fmt.Sprintf("%d frame(s) took longer than %s ms and are cut at the top; the longest took %s ms.", cut, trimF(top), trimF(longest))
	}
	l.Hits = lineHits(ft, seconds, x)
	return l
}

// lineHits are invisible strips whose title is the tooltip: the report has no scripts.
func lineHits(ft []float64, seconds float64, x func(float64) float64) []chartHit {
	width := seconds / hitSlices
	var out []chartHit
	t, i := 0.0, 0
	for s := range hitSlices {
		from, to := float64(s)*width, float64(s+1)*width
		n, ms, low, high := 0, 0.0, math.Inf(1), 0.0
		for i < len(ft) && (t < to || s == hitSlices-1) {
			n++
			ms += ft[i]
			low, high = min(low, ft[i]), max(high, ft[i])
			t += ft[i] / 1000
			i++
		}
		if n == 0 {
			continue
		}
		out = append(out, chartHit{x(from), lineTop, num(x(to) - x(from)), lineBase - lineTop,
			fmt.Sprintf("%.1f to %.1f s: %.0f FPS on average, frames from %s to %s ms", from, to, float64(n)*1000/ms, trimF(low), trimF(high))})
	}
	return out
}

func drawHistogram(after, before []float64) *histChart {
	both := slices.Sorted(slices.Values(slices.Concat(after, before)))
	width := binWidth(both)
	shape := histogramWith(both, width)
	count := func(ft []float64) []float64 {
		out := make([]float64, len(shape))
		for _, v := range ft {
			i := int(math.Floor((v-shape[0].FromMs)/width + 1e-9))
			out[min(max(i, 0), len(shape)-1)]++
		}
		for i := range out {
			out[i] *= 100 / float64(len(ft))
		}
		return out
	}
	a := count(after)
	var b []float64
	if before != nil {
		b = count(before)
	}
	top := slices.Max(append(slices.Clone(a), b...)) * 1.05
	h := &histChart{W: chartW, H: histH, Base: histBase}
	y := func(pct float64) float64 { return num(histBase - (histBase-histTop)*pct/top) }
	ticks, _ := niceTicks(top, 4)
	for _, v := range ticks {
		h.YTicks = append(h.YTicks, chartTick{y(v), y(v) + 4, trimF(v) + "%"})
	}
	slot := (chartRight - chartLeft) / float64(len(shape))
	bar := func(x, w, pct float64, class string) {
		if pct <= 0 {
			return
		}
		w = min(w, 24)
		t := y(pct)
		r := min(4, w/2, histBase-t) // round only the end that carries the value
		h.Bars = append(h.Bars, histBar{class, fmt.Sprintf("M%g %gV%gQ%g %g %g %gH%gQ%g %g %g %gV%gZ", num(x), histBase, num(t+r), num(x), t, num(x+r), t, num(x+w-r), num(x+w), t, num(x+w), num(t+r), histBase)})
	}
	every := max(1, int(math.Ceil(float64(len(shape))/12)))
	for i, s := range shape {
		x := chartLeft + float64(i)*slot
		row := reportRow{Name: binName(s), A: strconvF(a[i], 2) + "%"}
		text := row.Name + ": " + row.A
		if before == nil {
			w := min(slot-2, 24)
			bar(x+(slot-w)/2, w, a[i], "f1")
		} else {
			w := min((0.8*slot-2)/2, 24) // the gap between two pairs is wider than the one inside a pair
			left := x + (slot-2*w-2)/2
			bar(left, w, b[i], "f2")
			bar(left+w+2, w, a[i], "f1")
			row.B = strconvF(b[i], 2) + "%"
			text = row.Name + ": before " + row.B + ", after " + row.A
		}
		h.Rows = append(h.Rows, row)
		h.Hits = append(h.Hits, chartHit{num(x), histTop, num(slot), histBase - histTop, text})
		if i%every == 0 && (s.ToMs != nil || len(shape) == 1) {
			h.XTicks = append(h.XTicks, chartTick{num(x), histBase + 18, trimF(s.FromMs)})
		}
	}
	if last := shape[len(shape)-1]; last.ToMs == nil && len(shape) > 1 {
		h.XTicks = append(h.XTicks, chartTick{num(chartRight - slot/2), histBase + 18, trimF(last.FromMs) + "+"})
	}
	return h
}
