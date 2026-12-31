package bench

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// FrameSeries is the result of benchmark frames: enough for a chart, small
// enough for a window.
type FrameSeries struct {
	ID       string  `json:"id"`
	Label    string  `json:"label,omitempty"`
	Frames   int     `json:"frames"`
	Seconds  float64 `json:"seconds"`
	MedianMs float64 `json:"medianMs"`
	P99Ms    float64 `json:"p99Ms"`
	SpikeMs  float64 `json:"spikeMs"` // frames above this count as spikes
	// Sampled: Series holds the shortest and the longest frame of each small
	// time span instead of every frame. No peak is lost.
	Sampled   bool         `json:"sampled"`
	Series    [][2]float64 `json:"series"` // [second since the start, frame time in ms]
	Histogram []Bin        `json:"histogram"`
}

// Bin is one bar of the frame time histogram. ToMs is null in the last one,
// which holds everything longer.
type Bin struct {
	FromMs float64  `json:"fromMs"`
	ToMs   *float64 `json:"toMs"`
	Frames int      `json:"frames"`
	Pct    float64  `json:"pct"`
}

func (s FrameSeries) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, p := range s.Series {
		rows = append(rows, []string{strconvF(p[0], 4), strconvF(p[1], 3)})
	}
	return []string{"seconds", "frametime_ms"}, rows
}

const maxPoints = 2000

func runFrames(c *cli.Ctx, args []string) error {
	fs := c.Flags("benchmark frames", "Frame times of one session for a chart: benchmark frames <id>\nLong captures are thinned out so that every short and every long frame stays visible.")
	points := fs.Int("points", maxPoints, "at most this many points (100-20000)")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if fs.NArg() != 1 || *points < 100 || *points > 20000 {
		return fmt.Errorf("%w: benchmark frames <id> [--points 100-20000] — see 'cs2opt benchmark list'", cli.ErrUsage)
	}
	s, err := oneRun(c, fs.Arg(0))
	if err != nil {
		return err
	}
	fr, err := loadFrames(c, s, *points)
	if err != nil {
		return err
	}
	return c.Emit(fr, func() {
		c.UI.Header("Frame times of " + s.ID)
		c.UI.KV([][2]string{{"Frames", fmt.Sprintf("%d in %.1f s", fr.Frames, fr.Seconds)}, {"Median / p99", fmt.Sprintf("%.2f / %.2f ms", fr.MedianMs, fr.P99Ms)}})
		var rows [][]string
		for _, b := range fr.Histogram {
			rows = append(rows, []string{binName(b), fmt.Sprint(b.Frames), strconvF(b.Pct, 2) + "%"})
		}
		c.UI.Table([]string{"FRAME TIME", "FRAMES", "SHARE"}, rows)
		c.UI.Info("add --json or --out FILE.csv for the %d points of the chart", len(fr.Series))
	})
}

func binName(b Bin) string {
	if b.ToMs == nil {
		return trimF(b.FromMs) + " ms and more"
	}
	return trimF(b.FromMs) + " to " + trimF(*b.ToMs) + " ms"
}

// oneRun resolves ref to a single run. Of a group it takes the run whose 1% low
// is in the middle, the one a chart should show.
func oneRun(c *cli.Ctx, ref string) (*Summary, error) {
	runs, err := resolveRuns(c, ref)
	if err != nil {
		return nil, err
	}
	return middleRun(runs), nil
}

func middleRun(runs []*Summary) *Summary {
	l := append([]*Summary(nil), runs...)
	sort.SliceStable(l, func(i, j int) bool { return l[i].Metrics.P1FPS < l[j].Metrics.P1FPS })
	return l[len(l)/2]
}

func loadFrames(c *cli.Ctx, s *Summary, points int) (*FrameSeries, error) {
	fr, _, err := frameTimes(c, s, points)
	return fr, err
}

// frameTimes returns the series for a chart and every single frame time.
func frameTimes(c *cli.Ctx, s *Summary, points int) (*FrameSeries, []float64, error) {
	if !s.hasFrames() {
		return nil, nil, errors.New("session " + s.ID + " holds only the average and the P1 that CS2 printed: there are no single frames to show")
	}
	dir, err := sessionDir(c, s.ID)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(filepath.Join(dir, "presentmon.csv"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, errors.New("the frame file of session " + s.ID + " is gone: only its statistics are left")
	}
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	capture, err := ParseCSV(f, s.Process)
	if err != nil {
		return nil, nil, err
	}
	ft := make([]float64, len(capture.Frames))
	for i, x := range capture.Frames {
		ft[i] = x.FrameTimeMs
	}
	fr := &FrameSeries{ID: s.ID, Label: s.Label, Frames: len(ft), Seconds: round(sum(ft)/1000, 3)}
	sorted := append([]float64(nil), ft...)
	sort.Float64s(sorted)
	fr.MedianMs, fr.P99Ms = round(QuantileR8(sorted, 0.5), 3), round(QuantileR8(sorted, 0.99), 3)
	fr.SpikeMs = round(math.Max(2*fr.MedianMs, 8), 3)
	fr.Series, fr.Sampled = thin(ft, points)
	fr.Histogram = histogram(sorted)
	return fr, ft, nil
}

func round(v float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(v*p) / p
}

// thin keeps at most n points: the shortest and the longest frame of each of
// n/2 equal parts, in the order they happened.
func thin(ft []float64, n int) (out [][2]float64, sampled bool) {
	at := make([]float64, len(ft))
	t := 0.0
	for i, v := range ft {
		t += v / 1000
		at[i] = t
	}
	point := func(i int) [2]float64 { return [2]float64{round(at[i], 4), round(ft[i], 3)} }
	if len(ft) <= n {
		for i := range ft {
			out = append(out, point(i))
		}
		return out, false
	}
	parts := n / 2
	for p := range parts {
		from, to := p*len(ft)/parts, (p+1)*len(ft)/parts
		lo, hi := from, from
		for i := from; i < to; i++ {
			if ft[i] < ft[lo] {
				lo = i
			}
			if ft[i] > ft[hi] {
				hi = i
			}
		}
		if lo == hi {
			out = append(out, point(lo))
			continue
		}
		out = append(out, point(min(lo, hi)), point(max(lo, hi)))
	}
	return out, true
}

// histogram counts the frame times in up to 40 bars of a round width up to the
// 99% quantile; the last bar takes everything longer.
func histogram(sorted []float64) []Bin {
	if len(sorted) == 0 {
		return []Bin{}
	}
	return histogramWith(sorted, binWidth(sorted))
}

func binWidth(sorted []float64) float64 {
	raw := (QuantileR8(sorted, 0.99) - sorted[0]) / 40
	for _, w := range []float64{0.05, 0.1, 0.2, 0.25, 0.5, 1, 2, 2.5, 5, 10, 20, 25, 50} {
		if w >= raw {
			return w
		}
	}
	return 100
}

func histogramWith(sorted []float64, width float64) []Bin {
	start := math.Floor(sorted[0]/width) * width
	last := int(math.Floor((QuantileR8(sorted, 0.99)-start)/width)) + 1
	bins := make([]Bin, last+1)
	for i := range bins {
		bins[i].FromMs = round(start+float64(i)*width, 3)
		if i < last {
			to := round(start+float64(i+1)*width, 3)
			bins[i].ToMs = &to
		}
	}
	for _, v := range sorted {
		bins[min(max(int(math.Floor((v-start)/width+1e-9)), 0), last)].Frames++
	}
	for i := range bins {
		bins[i].Pct = round(100*float64(bins[i].Frames)/float64(len(sorted)), 3)
	}
	if bins[last].Frames == 0 {
		bins = bins[:last]
	}
	return bins
}
