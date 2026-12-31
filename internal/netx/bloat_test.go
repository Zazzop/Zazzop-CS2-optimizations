package netx

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

// steadyLoad describes a transfer of mbps that ran for run of a 15 s phase.
func steadyLoad(mbps float64, run time.Duration) loadObs {
	o := loadObs{Start: t0, Stop: t0.Add(run), Planned: 15 * time.Second, Warmup: 3 * time.Second}
	per := mbps * 1e6 / 8 / 2
	for i := 0; time.Duration(i)*500*time.Millisecond <= run; i++ {
		o.Rate = append(o.Rate, ratePoint{t0.Add(time.Duration(i) * 500 * time.Millisecond), int64(per * float64(i))})
	}
	o.Bytes = o.Rate[len(o.Rate)-1].Bytes
	return o
}

// timed makes n probes, one every 100 ms from t0, with RTTs from f
// (negative = lost).
func timed(n int, f func(i int) float64) []Sample {
	var out []Sample
	for i := range n {
		s := Sample{Seq: i, Time: t0.Add(time.Duration(i) * 100 * time.Millisecond)}
		if v := f(i); v >= 0 {
			s.OK, s.RTT = true, v
		}
		out = append(out, s)
	}
	return out
}

func gradeOne(o loadObs, probes []Sample, idle Stats) PhaseResult {
	o.trimTail()
	from, to := o.window()
	p := PhaseResult{Name: "download", Target: ComputeStats(duringLoad(probes, from, to))}
	gradePhase(&p, idle, checkIdle(idle, defaultBloatRules), o, defaultBloatRules)
	return p
}

func constant(v float64) func(int) float64 { return func(int) float64 { return v } }

func TestBloatIgnoresProbesOutsideTheLoad(t *testing.T) {
	idle := ComputeStats(timed(80, constant(20)))
	// The load stops after 8 s; the remaining 7 s of probes see an idle line.
	// Averaging them in would turn +100 ms into about +55 ms.
	probes := timed(150, func(i int) float64 {
		if i >= 30 && i < 80 {
			return 120
		}
		return 20
	})
	p := gradeOne(steadyLoad(50, 8*time.Second), probes, idle)
	if !p.Valid || !near(p.Increase, 100) || p.Grade != "C" {
		t.Fatalf("got valid=%v increase=%v grade=%s (%s)", p.Valid, p.Increase, p.Grade, p.InvalidReason)
	}
	if p.Target.Sent != 50 {
		t.Errorf("probes inside the load: %d, want 50", p.Target.Sent)
	}
}

func TestBloatInvalidPhasesAreNeverGraded(t *testing.T) {
	idle := ComputeStats(timed(80, constant(20)))
	short := steadyLoad(900, 1500*time.Millisecond)
	short.BudgetHit = true
	tooFast := steadyLoad(9000, 1500*time.Millisecond)
	tooFast.BudgetHit = true
	stalled := steadyLoad(50, 15*time.Second)
	for i := range stalled.Rate { // data moves only in the first seconds of every ten
		if i%10 >= 4 {
			stalled.Rate[i].Bytes = stalled.Rate[i-i%10+3].Bytes
		}
	}
	refused := stalled
	refused.LastErr = "HTTP 403"
	dead := loadObs{Start: t0, Stop: t0.Add(15 * time.Second), Warmup: 3 * time.Second, LastErr: "HTTP 429"}
	cases := []struct {
		name   string
		o      loadObs
		probes []Sample
		idle   Stats
		want   []string
	}{
		{"no data", dead, timed(150, constant(21)), idle, []string{"almost no data", "HTTP 429"}},
		{"budget too small", short, timed(150, constant(21)), idle, []string{"--max-mb", "900 Mbps"}},
		{"line too fast for the cap", tooFast, timed(150, constant(21)), idle, []string{"too fast", "--warmup 1s"}},
		{"stalled transfer", stalled, timed(150, constant(21)), idle, []string{"stalled"}},
		{"server refuses", refused, timed(150, constant(21)), idle, []string{"refused", "HTTP 403", "nothing about your line"}},
		{"too few probes", steadyLoad(50, 15*time.Second), timed(35, constant(21)), idle, []string{"probes fell into the loaded time"}},
		{"nearly all lost", steadyLoad(50, 15*time.Second), timed(150, func(i int) float64 {
			if i%10 == 0 {
				return 400
			}
			return -1
		}), idle, []string{"lost under load", "serious problem"}},
		{"no idle baseline", steadyLoad(50, 15*time.Second), timed(150, constant(21)), ComputeStats(timed(5, constant(20))), []string{"idle", "raise --idle"}},
		{"target silent while idle", steadyLoad(50, 15*time.Second), timed(150, constant(21)), ComputeStats(timed(80, constant(-1))), []string{"choose another --target"}},
	}
	for _, c := range cases {
		p := gradeOne(c.o, c.probes, c.idle)
		if p.Valid || p.Grade != gradeInvalid {
			t.Errorf("%s: valid=%v grade=%s, must be invalid", c.name, p.Valid, p.Grade)
		}
		for _, w := range c.want {
			if !strings.Contains(p.InvalidReason, w) {
				t.Errorf("%s: reason %q does not mention %q", c.name, p.InvalidReason, w)
			}
		}
	}
}

func TestBloatLossIsReportedNotHidden(t *testing.T) {
	idle := ComputeStats(timed(80, constant(20)))
	p := gradeOne(steadyLoad(50, 15*time.Second), timed(150, func(i int) float64 {
		if i%5 == 0 {
			return -1
		}
		return 24
	}), idle)
	if !p.Valid || p.Grade != "A+" || p.Target.LossPct < 19 || p.Target.LossPct > 21 {
		t.Fatalf("moderate loss: %+v", p)
	}
	res := BloatResult{Phases: []PhaseResult{{Name: "idle"}, p, {Name: "upload", Valid: true, Increase: 70}}}
	gradeBloat(&res)
	if !res.Valid || res.Grade != "C" || res.LossUnderLoad < 19 {
		t.Errorf("overall must be the worst phase and carry the loss: %+v", res)
	}
	res.Phases[2] = PhaseResult{Name: "upload", InvalidReason: "x"}
	gradeBloat(&res)
	if res.Valid || res.Grade != gradeInvalid || !strings.Contains(res.InvalidReason, "upload: x") {
		t.Errorf("one invalid phase must invalidate the overall grade: %+v", res)
	}
}

func TestBloatTrimTail(t *testing.T) {
	o := steadyLoad(80, 10*time.Second)
	last := o.Rate[len(o.Rate)-1]
	for i := 1; i <= 6; i++ { // one leftover stream for 3 more seconds
		o.Rate = append(o.Rate, ratePoint{last.At.Add(time.Duration(i) * 500 * time.Millisecond), last.Bytes + int64(i)*100_000})
	}
	o.Stop = last.At.Add(3 * time.Second)
	o.trimTail()
	if !o.Stop.Equal(last.At) {
		t.Errorf("Stop = %s, want %s", o.Stop.Sub(t0), last.At.Sub(t0))
	}
}

func TestSuggestMaxMB(t *testing.T) {
	o := steadyLoad(400, 4*time.Second)
	// 50 MB/s * (3+3) s * 1.5 / 0.6 = 750 MB
	if got := suggestMaxMB(o, defaultBloatRules); got != 750 {
		t.Errorf("download: %d", got)
	}
	o.Upload = true
	if got := suggestMaxMB(o, defaultBloatRules); got != 1150 {
		t.Errorf("upload: %d", got)
	}
}

// slowHTTP streams bytes at a fixed pace so a phase is really loaded.
type slowHTTP struct{ perMS int }

type pacedBody struct {
	ctx   context.Context
	left  int64
	perMS int
}

func (b *pacedBody) Read(p []byte) (int, error) {
	if b.left <= 0 {
		return 0, io.EOF
	}
	select {
	case <-b.ctx.Done():
		return 0, b.ctx.Err()
	case <-time.After(5 * time.Millisecond):
	}
	n := int(min(int64(len(p)), b.left, int64(b.perMS*5)))
	b.left -= int64(n)
	return n, nil
}
func (b *pacedBody) Close() error { return nil }

func (h slowHTTP) Do(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodPost {
		_, err := io.Copy(io.Discard, io.MultiReader(pacedReader{&pacedBody{r.Context(), 1 << 40, h.perMS}, r.Body}))
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("ok"))}, nil
	}
	n, _ := strconv.ParseInt(r.URL.Query().Get("bytes"), 10, 64)
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: &pacedBody{r.Context(), n, h.perMS}}, nil
}

type failingHTTP struct{}

func (failingHTTP) Do(*http.Request) (*http.Response, error) {
	return nil, errors.New("no route to host")
}

// pacedReader copies from the request body at the pace of the paced body.
type pacedReader struct {
	pace *pacedBody
	src  io.Reader
}

func (p pacedReader) Read(b []byte) (int, error) {
	n, err := p.pace.Read(b)
	if err != nil {
		return 0, err
	}
	return p.src.Read(b[:n])
}

func TestMeasureBloatEndToEnd(t *testing.T) {
	gw := netip.MustParseAddr("192.168.1.1")
	loaded := func() bool { return false }
	withSys(t, func(e *sysEnv) {
		e.Sleep = sleepCtx
		e.HTTP = slowHTTP{perMS: 4000}
		e.ICMP = &fakePinger{fn: func(d netip.Addr, _ PingOpts, _ int) Reply {
			r := Reply{OK: true, From: d, RTT: 10 * time.Millisecond}
			if loaded() && d != gw {
				r.RTT = 50 * time.Millisecond
			}
			return r
		}}
	})
	var phase string
	ch := make(chan string, 8)
	cur := func() string {
		for {
			select {
			case phase = <-ch:
				continue
			default:
				return phase
			}
		}
	}
	mu := make(chan struct{}, 1)
	loaded = func() bool {
		mu <- struct{}{}
		defer func() { <-mu }()
		return cur() != "idle"
	}
	cfg := bloatConfig{
		Targets:  []Target{{Addr: netip.MustParseAddr("1.1.1.1")}, {Addr: gw}},
		Endpoint: "https://speed.test", Streams: 2, Budget: 1 << 30,
		Idle: 300 * time.Millisecond, Load: 900 * time.Millisecond, Warmup: 200 * time.Millisecond,
		Interval: 10 * time.Millisecond, RateGap: 50 * time.Millisecond,
		Rules:   bloatRules{MinIdleReplies: 5, MinLoaded: 300 * time.Millisecond, MinSent: 10, MinReplies: 10, MinBytes: 1000, MinActive: 0.5},
		OnPhase: func(n string, _ time.Duration) func() { ch <- n; return func() {} },
	}
	var live []LiveBloat // written by one goroutine per phase, one after the other
	cfg.OnLive = func(e LiveBloat) { live = append(live, e) }
	res, err := measureBloat(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	phases := map[string]float64{}
	for _, e := range live {
		if e.RTTMs == nil || e.GatewayMs == nil || e.Step < 1 || e.Step > 3 {
			t.Errorf("live event %+v", e)
		}
		phases[e.Phase] = max(phases[e.Phase], e.Mbps)
	}
	if len(phases) != 3 || phases["idle"] != 0 || phases["download"] == 0 || phases["upload"] == 0 {
		t.Errorf("live phases and rates: %v", phases)
	}
	cfg.OnLive = nil
	if !res.Valid || res.Grade != "B" || res.DownIncrease < 35 || res.DownIncrease > 45 {
		t.Fatalf("valid=%v grade=%s down=%v up=%v reason=%s", res.Valid, res.Grade, res.DownIncrease, res.UpIncrease, res.InvalidReason)
	}
	if !strings.Contains(res.Attribution, "modem/ISP") {
		t.Errorf("attribution: %q", res.Attribution)
	}
	if b, err := json.Marshal(res); err != nil || !strings.Contains(string(b), `"downloadIncreaseMs"`) {
		t.Errorf("json: %v", err)
	}
	// Same line, tiny budget: the load is over before the warm-up ends.
	cfg.Budget = 200_000
	res, err = measureBloat(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Valid || res.Grade != gradeInvalid || !res.Phases[1].BudgetHit || !strings.Contains(res.InvalidReason, "--max-mb") {
		t.Errorf("exhausted budget must not be graded: %+v", res)
	}
}

func TestMeasureBloatNoData(t *testing.T) {
	withSys(t, func(e *sysEnv) { e.Sleep = sleepCtx; e.HTTP = failingHTTP{} })
	cfg := bloatConfig{Targets: []Target{{Addr: netip.MustParseAddr("1.1.1.1")}}, Endpoint: "https://speed.test", Streams: 2, Budget: 50_000_000,
		Idle: 100 * time.Millisecond, Load: 200 * time.Millisecond, Interval: 10 * time.Millisecond, RateGap: 20 * time.Millisecond, Rules: defaultBloatRules}
	res, err := measureBloat(t.Context(), cfg)
	if err == nil || !strings.Contains(err.Error(), "no data") || res.Grade != gradeInvalid {
		t.Errorf("err=%v grade=%s", err, res.Grade)
	}
}

func TestLoadGenReleasesFailedReservations(t *testing.T) {
	g := &loadGen{budget: 100}
	n := g.reserve(60)
	g.release(n, 10)
	if g.reserved.Load() != 10 {
		t.Errorf("reserved %d", g.reserved.Load())
	}
	g.release(10, 30) // never below what really moved
	if g.reserved.Load() != 10 {
		t.Errorf("over-release: %d", g.reserved.Load())
	}
}
