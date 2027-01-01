package netx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/store"
)

// Cloudflare's public speed-test endpoints (verified 2026-12-16:
// __down caps at bytes < 100,000,000; __up accepts POST).
const (
	cfSpeedBase      = "https://speed.cloudflare.com"
	cfMaxDownRequest = 99_999_999
)

// Waveform bufferbloat grade thresholds (added latency in ms, "less than"),
// taken from Waveform's production bundle: A+ <5, A <30, B <60, C <200,
// D <400, F otherwise. docs/research/network.md §4.1
var gradeThresholds = []struct {
	Until float64
	Grade string
}{{5, "A+"}, {30, "A"}, {60, "B"}, {200, "C"}, {400, "D"}, {math.Inf(1), "F"}}

// Grade maps the added latency under load to a letter grade.
func Grade(addedMs float64) string {
	if math.IsNaN(addedMs) {
		return "?"
	}
	for _, t := range gradeThresholds {
		if addedMs < t.Until {
			return t.Grade
		}
	}
	return "F"
}

// PhaseResult is one bufferbloat phase.
type PhaseResult struct {
	Name       string  `json:"name"` // idle | download | upload
	Target     Stats   `json:"target"`
	Gateway    *Stats  `json:"gateway,omitempty"`
	Bytes      int64   `json:"bytes"`
	Seconds    float64 `json:"seconds"`
	Mbps       float64 `json:"mbps"`
	BudgetHit  bool    `json:"budgetExhausted,omitempty"`
	MeanTarget float64 `json:"meanMs"`

	// Loaded phases only. The statistics above cover just the probes sent
	// while the load was running (LoadedSeconds, after the warm-up).
	LoadedSeconds  float64 `json:"loadedSeconds,omitempty"`
	DiscardedProbe int     `json:"discardedProbes,omitempty"` // sent before/after the loaded time
	Increase       float64 `json:"increaseMs"`
	MedianIncrease float64 `json:"medianIncreaseMs"`
	P95Increase    float64 `json:"p95IncreaseMs"`
	Valid          bool    `json:"valid"`
	InvalidReason  string  `json:"invalidReason,omitempty"`
	Grade          string  `json:"grade,omitempty"`
}

// BloatResult is the result of `network bufferbloat`.
type BloatResult struct {
	ProbeTarget  string        `json:"probeTarget"`
	Gateway      string        `json:"gateway,omitempty"`
	Streams      int           `json:"streams"`
	Phases       []PhaseResult `json:"phases"`
	DownIncrease float64       `json:"downloadIncreaseMs"`
	UpIncrease   float64       `json:"uploadIncreaseMs"`
	// Grade is a letter only when Valid; otherwise "invalid".
	Grade         string  `json:"grade"`
	Valid         bool    `json:"valid"`
	InvalidReason string  `json:"invalidReason,omitempty"`
	LossUnderLoad float64 `json:"lossUnderLoadPct"`
	DataUsedMB    float64 `json:"dataUsedMB"`
	Colo          string  `json:"cloudflareColo,omitempty"`
	Attribution   string  `json:"attribution,omitempty"`
	Note          string  `json:"note"`
	HistoryID     string  `json:"historyId,omitempty"`
}

func (r BloatResult) CSV() ([]string, [][]string) {
	h := []string{"phase", "mean_ms", "p50_ms", "p95_ms", "jitter_ms", "loss_pct", "mbps", "bytes", "gateway_p50_ms", "loaded_seconds", "valid", "grade"}
	var rows [][]string
	for _, p := range r.Phases {
		t := p.Target.jsonSafe()
		gw := ""
		if p.Gateway != nil {
			gw = f2(p.Gateway.jsonSafe().P50)
		}
		rows = append(rows, []string{p.Name, f2(num(p.MeanTarget)), f2(t.P50), f2(t.P95), f2(t.Jitter), f2(t.LossPct), f2(p.Mbps), strconv.FormatInt(p.Bytes, 10), gw, f2(p.LoadedSeconds), strconv.FormatBool(p.Valid), p.Grade})
	}
	rows = append(rows, []string{"grade:" + r.Grade, f2(r.DownIncrease), f2(r.UpIncrease), "", "", "", "", "", "", "", strconv.FormatBool(r.Valid), r.Grade})
	return h, rows
}

const bloatNote = "Waveform-compatible thresholds (A+ <5, A <30, B <60, C <200, D <400 ms added latency, worst of download/upload, means), " +
	"measured with ICMP probes while loading Cloudflare's speed endpoints. This approximates, but is not, the Waveform test. " +
	"A bad grade is fixed on the router (SQM: fq_codel/CAKE), not by Windows tweaks."

// attribute explains where the bloat lives from gateway vs Internet probes.
func attribute(idleGW, loadGW *Stats, idleT, loadT Stats) string {
	if idleGW == nil || loadGW == nil || !idleGW.Valid() || !loadGW.Valid() || !idleT.Valid() || !loadT.Valid() {
		return ""
	}
	gwInc := loadGW.Avg - idleGW.Avg
	tInc := loadT.Avg - idleT.Avg
	switch {
	case tInc < 30:
		return ""
	case gwInc >= tInc*0.5:
		return "latency to your own router also rose under load: the queue is on the LAN/Wi-Fi side (or the router is overloaded). Heuristic: some routers deprioritise ICMP to themselves."
	default:
		return "latency to your router stayed low while Internet latency rose: the queue is at the modem/ISP uplink — enable SQM on the router with limits slightly below your line speed."
	}
}

// loadGen drives parallel HTTP transfers until ctx ends or the byte budget
// is exhausted.
type loadGen struct {
	base     string
	streams  int
	budget   int64        // bytes for this phase
	used     atomic.Int64 // bytes actually transferred
	reserved atomic.Int64 // bytes requested so far
	exhaust  atomic.Bool
	colo     atomic.Value
	lastErr  atomic.Value // string: the last transfer error
}

// release returns the unused part of a failed request to the budget, so a
// few rejected requests cannot use up the whole phase without moving data.
func (g *loadGen) release(reserved, moved int64) {
	if left := reserved - moved; left > 0 {
		g.reserved.Add(-left)
	}
}

// countingReader adds what was read to the phase total and, when set, to the
// total of one request.
type countingReader struct {
	r   io.Reader
	n   *atomic.Int64
	one *atomic.Int64
}

func (c countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	if c.one != nil {
		c.one.Add(int64(n))
	}
	return n, err
}

// reserve claims up to chunk bytes of the phase budget (CAS loop), so the
// total requested never exceeds the budget even with parallel streams.
func (g *loadGen) reserve(chunk int64) int64 {
	for {
		cur := g.reserved.Load()
		left := g.budget - cur
		if left <= 0 {
			g.exhaust.Store(true)
			return 0
		}
		n := min(chunk, left)
		if g.reserved.CompareAndSwap(cur, cur+n) {
			return n
		}
	}
}

func (g *loadGen) run(ctx context.Context, upload bool) {
	var wg sync.WaitGroup
	var payload []byte
	if upload {
		payload = make([]byte, 8<<20)
	}
	for i := 0; i < g.streams; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				var err error
				var n, moved int64
				if upload {
					if n = g.reserve(int64(len(payload))); n == 0 {
						return
					}
					moved, err = g.post(ctx, payload[:n])
				} else {
					if n = g.reserve(25_000_000); n == 0 {
						return
					}
					moved, err = g.get(ctx, min(n, cfMaxDownRequest))
				}
				if err != nil && ctx.Err() == nil {
					g.release(n, moved)
					g.lastErr.Store(err.Error())
					if sys.Sleep(ctx, 500*time.Millisecond) != nil {
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}

func (g *loadGen) get(ctx context.Context, n int64) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.base+"/__down?bytes="+strconv.FormatInt(n, 10), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", userAgent())
	resp, err := sys.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if ray := resp.Header.Get("CF-RAY"); ray != "" && g.colo.Load() == nil {
		g.colo.Store(rayColo(ray))
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	// The limit keeps --max-mb a hard cap even if the server sends more.
	return io.Copy(io.Discard, countingReader{r: io.LimitReader(resp.Body, n), n: &g.used})
}

func (g *loadGen) post(ctx context.Context, body []byte) (int64, error) {
	var sent atomic.Int64
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base+"/__up", countingReader{r: bytes.NewReader(body), n: &g.used, one: &sent})
	if err != nil {
		return 0, err
	}
	req.ContentLength = int64(len(body))
	req.Header.Set("User-Agent", userAgent())
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := sys.HTTP.Do(req)
	if err != nil {
		return sent.Load(), err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK {
		return sent.Load(), fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return int64(len(body)), nil
}

func rayColo(ray string) string {
	for i := len(ray) - 1; i >= 0; i-- {
		if ray[i] == '-' {
			return ray[i+1:]
		}
	}
	return ""
}

const (
	maxBloatMB    = 2000
	rateSampleGap = 500 * time.Millisecond
)

// bloatConfig is one complete test setup.
type bloatConfig struct {
	Targets  []Target // [0] is graded, [1] (optional) is the gateway
	Endpoint string
	Streams  int
	Budget   int64
	Idle     time.Duration
	Load     time.Duration
	Warmup   time.Duration
	Interval time.Duration
	RateGap  time.Duration
	Rules    bloatRules
	OnPhase  func(name string, d time.Duration) (done func())
	OnLive   func(LiveBloat) // optional
}

// probeWhile sends one probe per target every interval until stop closes,
// without waiting for earlier replies: with a closed loop a one-second queue
// would allow only one probe per second and hide exactly the bad moments.
func probeWhile(ctx context.Context, targets []Target, interval, timeout time.Duration, stop <-chan struct{}, answered func(target int, rtt float64)) [][]Sample {
	series := make([][]Sample, len(targets))
	var mu sync.Mutex
	var wg sync.WaitGroup
	next := sys.Now()
	for seq := 0; ctx.Err() == nil; seq++ {
		select {
		case <-stop:
			wg.Wait()
			return series
		default:
		}
		now := sys.Now()
		mu.Lock()
		for i := range targets {
			series[i] = append(series[i], Sample{Seq: seq, Time: now})
		}
		mu.Unlock()
		for i, t := range targets {
			wg.Add(1)
			go func() {
				defer wg.Done()
				// Not the loop's context: a probe already on the wire when
				// the phase ends still counts.
				rep := sys.ICMP.Ping(context.WithoutCancel(ctx), t.Addr, PingOpts{Timeout: timeout})
				if rep.OK {
					mu.Lock()
					series[i][seq].OK, series[i][seq].RTT = true, ms(rep.RTT)
					mu.Unlock()
					if answered != nil {
						answered(i, ms(rep.RTT))
					}
				}
			}()
		}
		next = next.Add(interval)
		if sys.Sleep(ctx, next.Sub(sys.Now())) != nil {
			break
		}
	}
	wg.Wait()
	return series
}

// watchRate records the cumulative byte count until stop closes.
func watchRate(g *loadGen, gap time.Duration, stop <-chan struct{}) []ratePoint {
	t := time.NewTicker(gap)
	defer t.Stop()
	pts := []ratePoint{{sys.Now(), 0}}
	for {
		select {
		case <-stop:
			return pts
		case <-t.C:
			pts = append(pts, ratePoint{sys.Now(), g.used.Load()})
		}
	}
}

// bloatFeed turns the replies of a phase into live events.
type bloatFeed struct {
	send  func(LiveBloat)
	gap   time.Duration
	mu    sync.Mutex
	fresh [2][]float64 // replies since the last event
}

func (f *bloatFeed) answered(target int, rtt float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if target < len(f.fresh) {
		f.fresh[target] = append(f.fresh[target], rtt)
	}
}

func (f *bloatFeed) median(target int) *float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	v := f.fresh[target]
	f.fresh[target] = nil
	if len(v) == 0 {
		return nil
	}
	sort.Float64s(v)
	return optional(Percentile(v, 50))
}

// run sends events until the returned function is called.
func (f *bloatFeed) run(phase string, step int, g *loadGen) (end func()) {
	if f.send == nil {
		return func() {}
	}
	quit, done := make(chan struct{}), make(chan struct{})
	start := sys.Now()
	go func() {
		defer close(done)
		t := time.NewTicker(f.gap)
		defer t.Stop()
		at, bytes := start, int64(0)
		for {
			select {
			case <-quit:
				return
			case <-t.C:
			}
			now, total := sys.Now(), int64(0)
			if g != nil {
				total = g.used.Load()
			}
			e := LiveBloat{Type: "bufferbloat", Phase: phase, Step: step, Seconds: round1(now.Sub(start).Seconds()),
				RTTMs: f.median(0), GatewayMs: f.median(1), Mbps: round1(mbps(uint64(total-bytes), now.Sub(at).Seconds()))}
			at, bytes = now, total
			f.send(e)
		}
	}()
	return func() { close(quit); <-done }
}

// measureBloat runs the three phases and grades them.
func measureBloat(ctx context.Context, cfg bloatConfig) (BloatResult, error) {
	res := BloatResult{ProbeTarget: cfg.Targets[0].Addr.String(), Streams: cfg.Streams, Note: bloatNote}
	if len(cfg.Targets) > 1 {
		res.Gateway = cfg.Targets[1].Addr.String()
	}
	// Replies slower than this count as lost; a badly bloated line can queue
	// more than one second.
	const timeout = 3 * time.Second
	feed := &bloatFeed{send: cfg.OnLive, gap: cfg.RateGap}
	step := 0
	phaseProbes := func(name string, d time.Duration, g *loadGen, load func(pctx context.Context)) [][]Sample {
		step++
		defer feed.run(name, step, g)()
		if cfg.OnPhase != nil {
			defer cfg.OnPhase(name, d)()
		}
		pctx, cancel := context.WithTimeout(ctx, d)
		defer cancel()
		stop := make(chan struct{})
		go func() {
			defer close(stop)
			if load == nil {
				<-pctx.Done()
				return
			}
			load(pctx)
		}()
		series := probeWhile(ctx, cfg.Targets, cfg.Interval, timeout, stop, feed.answered)
		cancel()
		<-stop // the load goroutine has finished and its observations are complete
		return series
	}
	fill := func(p *PhaseResult, series [][]Sample) {
		p.Target, p.MeanTarget = ComputeStats(series[0]), num(meanRTT(series[0]))
		if len(series) > 1 {
			st := ComputeStats(series[1])
			p.Gateway = &st
		}
	}

	start := sys.Now()
	idle := PhaseResult{Name: "idle"}
	fill(&idle, phaseProbes("idle", cfg.Idle, nil, nil))
	idle.Seconds = sys.Now().Sub(start).Seconds()
	idle.InvalidReason = checkIdle(idle.Target, cfg.Rules)
	idle.Valid = idle.InvalidReason == ""
	res.Phases = []PhaseResult{idle}

	left := cfg.Budget
	for _, up := range []bool{false, true} {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		g := &loadGen{base: cfg.Endpoint, streams: cfg.Streams, budget: left}
		p := PhaseResult{Name: "upload"}
		if !up {
			p.Name, g.budget = "download", cfg.Budget*6/10
		}
		o := loadObs{Start: sys.Now(), Planned: cfg.Load, Warmup: cfg.Warmup, Upload: up}
		series := phaseProbes(p.Name, cfg.Load, g, func(pctx context.Context) {
			rateStop, rateDone := make(chan struct{}), make(chan []ratePoint)
			go func() { rateDone <- watchRate(g, cfg.RateGap, rateStop) }()
			g.run(pctx, up)
			o.Stop = sys.Now()
			close(rateStop)
			o.Rate = <-rateDone
		})
		o.Bytes, o.BudgetHit = g.used.Load(), g.exhaust.Load()
		o.LastErr, _ = g.lastErr.Load().(string)
		p.Bytes, p.BudgetHit = o.Bytes, o.BudgetHit
		p.Seconds, p.Mbps = o.Stop.Sub(o.Start).Seconds(), o.mbps()
		o.trimTail()
		from, to := o.window()
		p.LoadedSeconds = max(to.Sub(from).Seconds(), 0)
		p.DiscardedProbe = len(series[0])
		for k := range series {
			series[k] = duringLoad(series[k], from, to)
		}
		p.DiscardedProbe -= len(series[0])
		fill(&p, series)
		gradePhase(&p, idle.Target, idle.InvalidReason, o, cfg.Rules)
		res.Phases = append(res.Phases, p)
		res.DataUsedMB += float64(p.Bytes) / 1e6
		if v, ok := g.colo.Load().(string); ok && v != "" {
			res.Colo = v
		}
		left -= g.used.Load()
	}
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	down, upl := res.Phases[1], res.Phases[2]
	res.DownIncrease, res.UpIncrease = down.Increase, upl.Increase
	gradeBloat(&res)
	if res.Valid {
		worst := down
		if upl.Increase > down.Increase {
			worst = upl
		}
		res.Attribution = attribute(idle.Gateway, worst.Gateway, idle.Target, worst.Target)
	}
	if down.Bytes == 0 && upl.Bytes == 0 {
		return res, errors.New("no data could be transferred to the speed-test endpoint; bufferbloat cannot be measured")
	}
	return res, nil
}

func runBufferbloat(c *cli.Ctx, args []string) error {
	fs := c.Flags("network bufferbloat", "Measures latency idle, while downloading and while uploading (Waveform-style).\n"+
		"Uses Cloudflare's public speed-test endpoints; transfers real data up to --max-mb.\n"+
		"Only probes sent while the load was really running are used. A phase that was not loaded long enough\n"+
		"(at least 3 s after the warm-up) is reported as invalid instead of getting a grade: on fast lines raise --max-mb.\n"+
		"Asks for confirmation first; in scripts pass --yes.")
	maxMB := fs.Int("max-mb", 300, "hard cap on data transferred (MB, download+upload)")
	streams := fs.Int("streams", 8, "parallel HTTP streams (Waveform uses 12)")
	idleDur := fs.Duration("idle", 8*time.Second, "idle measurement duration")
	loadDur := fs.Duration("load", 15*time.Second, "longest duration of each loaded phase (it ends early when its data budget is used up)")
	target := fs.String("target", "1.1.1.1", "IPv4 address probed for latency during the test")
	interval := fs.Duration("interval", 100*time.Millisecond, "probe interval (Waveform: 100ms)")
	warmup := fs.Duration("warmup", 3*time.Second, "ignore probes in the first part of each loaded phase")
	endpoint := fs.String("endpoint", cfSpeedBase, "speed-test base URL serving /__down?bytes=N and POST /__up")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *maxMB < 20 || *maxMB > maxBloatMB || *streams < 1 || *streams > 32 || *interval < 20*time.Millisecond ||
		*idleDur < 2*time.Second || *loadDur < 5*time.Second || *warmup < 0 || *warmup >= *loadDur {
		return fmt.Errorf("%w: need 20<=--max-mb<=%d, 1<=--streams<=32, --interval>=20ms, --idle>=2s, --load>=5s, 0<=--warmup<--load", cli.ErrUsage, maxBloatMB)
	}
	dst, err := netip.ParseAddr(*target)
	if err != nil || !dst.Is4() {
		return fmt.Errorf("%w: --target must be an IPv4 address", cli.ErrUsage)
	}
	q := fmt.Sprintf("The bufferbloat test transfers up to %d MB through %s for about %s. Continue?", *maxMB, *endpoint, *idleDur+2**loadDur)
	if !c.UI.Confirm(q, c.Opts.Yes) {
		return cli.ErrCancelled
	}
	cfg := bloatConfig{Endpoint: *endpoint, Streams: *streams, Budget: int64(*maxMB) * 1_000_000, Idle: *idleDur, Load: *loadDur,
		Warmup: *warmup, Interval: *interval, RateGap: rateSampleGap, Rules: defaultBloatRules,
		Targets: []Target{{Label: *target, Kind: "host", Addr: dst}}}
	if rt, err := defaultRoute(); err == nil && rt.NextHop.Is4() {
		cfg.Targets = append(cfg.Targets, Target{Label: "gateway", Kind: "gateway", Addr: rt.NextHop})
	}
	cfg.OnLive = func(e LiveBloat) { c.UI.Live(e) }
	n := 0
	cfg.OnPhase = func(name string, d time.Duration) func() {
		n++
		sp := c.UI.Spin(fmt.Sprintf("phase %d/3: %s (up to %s)", n, name, d))
		return sp.Stop
	}
	res, err := measureBloat(c, cfg)
	if err != nil {
		return err
	}
	res.HistoryID = c.Remember(store.KindNetwork, typeBloat, res)
	return c.Emit(res, func() { renderBloat(c, res) })
}

func renderBloat(c *cli.Ctx, r BloatResult) {
	c.UI.Header("Bufferbloat (latency under load)")
	var rows [][]string
	for _, p := range r.Phases {
		gw, thr, loaded, grade := "-", "-", "-", "-"
		if p.Gateway != nil && p.Gateway.Valid() {
			gw = fmtMS(p.Gateway.P50)
		}
		if p.Name != "idle" {
			thr, loaded, grade = fmt.Sprintf("%.1f Mbps", p.Mbps), fmt.Sprintf("%.1f s", p.LoadedSeconds), colorGrade(c, p.Grade)
		}
		rows = append(rows, []string{p.Name, fmtMS(p.Target.Avg), fmtMS(p.Target.P50), fmtMS(p.Target.P95), fmtMS(p.Target.Jitter),
			fmt.Sprintf("%.1f%% of %d", p.Target.LossPct, p.Target.Sent), gw, thr, loaded, grade})
	}
	c.UI.Table([]string{"PHASE", "MEAN MS", "P50", "P95", "JITTER", "LOSS", "GATEWAY P50", "THROUGHPUT", "LOADED", "GRADE"}, rows)
	inc := func(p PhaseResult) string {
		if !p.Valid {
			return "not graded: " + p.InvalidReason
		}
		return fmt.Sprintf("mean %+.1f ms, median %+.1f ms, p95 %+.1f ms, loss %.1f%%", p.Increase, p.MedianIncrease, p.P95Increase, p.Target.LossPct)
	}
	kv := [][2]string{
		{"Added latency (download)", inc(r.Phases[1])},
		{"Added latency (upload)", inc(r.Phases[2])},
		{"Grade", colorGrade(c, r.Grade)},
		{"Data used", fmt.Sprintf("%.1f MB", r.DataUsedMB)},
	}
	if r.Colo != "" {
		kv = append(kv, [2]string{"Cloudflare location", r.Colo})
	}
	c.UI.KV(kv)
	if !r.Valid {
		c.UI.Warn("no overall grade: a letter needs a valid idle, download and upload phase")
	} else if r.LossUnderLoad >= 1 {
		c.UI.Warn("%.1f%% of the probes were lost under load. The letter only covers latency; loss is felt in game as well", r.LossUnderLoad)
	}
	if r.Attribution != "" {
		c.UI.Info("%s", r.Attribution)
	}
	c.UI.Info("%s Fix guidance: %s", r.Note, srcBloat)
}

func colorGrade(c *cli.Ctx, g string) string {
	switch g {
	case "A+", "A":
		return c.UI.Green(g)
	case "B", "C", gradeInvalid:
		return c.UI.Yellow(g)
	}
	return c.UI.Red(g)
}
