package netx

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/store"
)

// MonitorTarget is the outcome for one target.
type MonitorTarget struct {
	Target
	Stats    Stats           `json:"stats"`
	Spikes   int             `json:"spikes"`     // incidents, not probes
	Losses   int             `json:"lossEvents"` // incidents, not probes
	Timeline []TimelinePoint `json:"timeline,omitempty"`
}

// MonitorResult is the result of `network monitor`.
type MonitorResult struct {
	Started  time.Time       `json:"started"`
	Ended    time.Time       `json:"ended"`
	Seconds  float64         `json:"seconds"`
	Stopped  bool            `json:"stoppedByUser"`
	Interval string          `json:"interval"`
	SpikeMs  float64         `json:"spikeMs"` // over the median of the last 60 answers
	Targets  []MonitorTarget `json:"targets"`
	Events   []MonitorEvent  `json:"events"`
	// EventsNotListed counts incidents after the first 500.
	EventsNotListed int `json:"eventsNotListed,omitempty"`
	// Adapter is the growth of the error counters of the network adapter.
	Adapter *CounterDelta `json:"adapter,omitempty"`
	// Status is stable, unstable or unknown.
	Status      string `json:"status"`
	Summary     string `json:"summary"`
	PingBlocked string `json:"pingBlocked,omitempty"` // why the numbers are missing
	Note        string `json:"note"`
	HistoryID   string `json:"historyId,omitempty"`
}

func (r MonitorResult) CSV() ([]string, [][]string) {
	h := []string{"start", "end", "kind", "target", "probes", "peak_ms", "normal_ms", "where"}
	var rows [][]string
	opt := func(v *float64) string {
		if v == nil {
			return ""
		}
		return f2(*v)
	}
	for _, e := range r.Events {
		rows = append(rows, []string{e.Time.Format(time.RFC3339), e.End.Format(time.RFC3339), e.Kind, e.Target, strconv.Itoa(e.Probes), opt(e.PeakMs), opt(e.NormalMs), e.Where})
	}
	return h, rows
}

const (
	maxMonitorTime = 24 * time.Hour
	timelinePoints = 240
	// Limits for "stable", the same as the engine module used: more loss or
	// jitter than this is felt in a match.
	stableLossPct  = 0.5
	stableJitterMs = 5.0
	// Fewer probes than this cannot show half a percent of loss.
	minMonitorProbes = 30
)

func runMonitor(c *cli.Ctx, args []string) error {
	fs := c.Flags("network monitor", "Watches the connection while you use the PC: ping, jitter, loss and spikes with their time,\n"+
		"for the router, 1.1.1.1 and the nearest Valve relay. Comparing them shows where a problem is.\n"+
		"Ctrl+C ends the run and prints the summary, which is saved to the history.\n"+honestPingNote)
	duration := fs.Duration("duration", 0, "how long to watch (0 = until Ctrl+C, at most 24h)")
	pops := fs.String("pops", "", "comma list of relay locations, e.g. fra,ams (default: preferredPops of the config, else the nearest)")
	targets := fs.String("targets", "gateway,cloudflare", "other targets: gateway, cloudflare, google, quad9, IPv4 or host")
	interval := fs.Duration("interval", time.Second, "time between probes (min 200ms)")
	spike := fs.Float64("spike", 15, "a ping this many ms over the median is a spike (one CS2 tick is 15.6 ms)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *duration < 0 || *duration > maxMonitorTime || *interval < 200*time.Millisecond || *interval > time.Minute || *spike < 1 {
		return fmt.Errorf("%w: need 0 <= --duration <= 24h, 200ms <= --interval <= 1m, --spike >= 1", cli.ErrUsage)
	}
	ts, err := monitorTargets(c, *targets, *pops)
	if err != nil {
		return err
	}
	if *duration == 0 {
		*duration = maxMonitorTime
		c.UI.Info("watching %d target(s) every %s; Ctrl+C ends the run and shows the summary", len(ts), *interval)
	}
	res, err := watchConnection(c, ts, *duration, *interval, *spike)
	if err != nil {
		return err
	}
	saved := res
	saved.Targets = append([]MonitorTarget(nil), res.Targets...)
	for i := range saved.Targets {
		saved.Targets[i].Timeline = nil // the history keeps summaries
	}
	saved.Events = saved.Events[max(0, len(saved.Events)-50):]
	res.HistoryID = c.Remember(store.KindNetwork, typeMonitor, saved)
	return c.Emit(res, func() { renderMonitor(c, res) })
}

// monitorTargets always includes what can be reached: without the relay list
// the router and 1.1.1.1 still show where a problem is.
func monitorTargets(c *cli.Ctx, list, pops string) ([]Target, error) {
	r := &targetResolver{c: c}
	var out []Target
	for _, s := range splitList(list) {
		t, err := r.resolve(s)
		if err != nil {
			if errors.Is(err, cli.ErrUsage) {
				return nil, err
			}
			c.UI.Warn("skipping %s: %v", s, err)
			continue
		}
		out = append(out, t...)
	}
	codes := splitList(pops)
	if len(codes) == 0 {
		codes = c.Cfg.PreferredPOPs
	}
	if len(codes) > 0 {
		cfg, err := sdrConfig(c)
		if err != nil {
			return nil, err
		}
		r.cfg = cfg
		for _, p := range codes {
			t, err := r.pop(strings.TrimPrefix(strings.ToLower(p), "pop:"))
			if err != nil {
				return nil, err
			}
			out = append(out, t...)
		}
	} else {
		sp := c.UI.Spin("finding the nearest Valve relay")
		t, err := nearestPOP(c)
		sp.Stop()
		if c.Err() != nil {
			return nil, cli.ErrCancelled
		}
		if err != nil {
			c.UI.Warn("no Valve relay is watched: %v", err)
		} else {
			out = append(out, t)
		}
	}
	seen := map[string]bool{}
	uniq := out[:0]
	for _, t := range out {
		if !seen[t.Label] {
			seen[t.Label] = true
			uniq = append(uniq, t)
		}
	}
	if len(uniq) == 0 {
		return nil, errors.New("nothing to watch: no target could be resolved")
	}
	return uniq, nil
}

// watchConnection runs the probes until the time is up or c ends.
func watchConnection(c *cli.Ctx, targets []Target, d, interval time.Duration, spikeMs float64) (MonitorResult, error) {
	res := MonitorResult{Started: sys.Now(), Interval: interval.String(), SpikeMs: spikeMs, Note: honestPingNote}
	ctx, cancel := context.WithCancel(c)
	defer cancel()
	find := newEventFinder(targets, spikeMs)
	route, rerr := defaultRoute()
	errs := newErrorWatch(route.IfIndex, rerr == nil)
	total := max(1, int(d/interval))
	shown := total
	if d == maxMonitorTime {
		shown = 0
	}
	draw := newRoundView(c, targets, "Connection monitor (Ctrl+C to stop)", "watching", shown, 60)
	pc := probeConfig{Count: total, Interval: interval, Opts: PingOpts{Timeout: min(interval, time.Second) * 9 / 10}}
	pc.OnRound = func(round int, series [][]Sample) {
		began := find.round(round, series)
		// A VPN or another network changes every number that follows.
		if now, err := defaultRoute(); err == nil && rerr == nil && now != route {
			route = now
			e := MonitorEvent{Time: sys.Now(), End: sys.Now(), Kind: "route", Detail: "Windows switched to another connection (VPN, Wi-Fi or cable): the numbers before and after are not comparable"}
			find.add(e)
			began = append(began, e)
			errs = newErrorWatch(route.IfIndex, true)
		}
		draw.round(round, series, began)
		if sys.Now().Sub(res.Started) >= d {
			cancel() // rounds with lost probes can take longer than planned
		}
	}
	series := probeSeries(ctx, targets, pc)
	draw.end()
	res.Ended = sys.Now()
	res.Seconds = round1(res.Ended.Sub(res.Started).Seconds())
	res.Stopped = c.Err() != nil
	res.Adapter = errs.delta(res.Seconds)
	res.Events, res.EventsNotListed = find.list(), find.dropped
	stats := make([]Stats, len(targets))
	measured := false
	for i, t := range targets {
		stats[i] = ComputeStats(series[i])
		measured = measured || stats[i].Sent > 0
		res.Targets = append(res.Targets, MonitorTarget{Target: t, Stats: stats[i], Spikes: find.spikes[i], Losses: find.losses[i], Timeline: timeline(series[i], timelinePoints)})
	}
	if !measured {
		return res, cli.ErrCancelled // stopped before the first answer
	}
	res.PingBlocked = pingBlocked(c, targets, stats)
	res.Status, res.Summary = judgeMonitor(res)
	return res, nil
}

// judgeMonitor looks at the target that matters most: the relay if there is
// one, else the other Internet targets.
func judgeMonitor(r MonitorResult) (status, summary string) {
	if r.PingBlocked != "" {
		return "unknown", r.PingBlocked
	}
	var t *MonitorTarget
	for i := range r.Targets {
		x := &r.Targets[i]
		if x.Kind != "gateway" && x.Stats.Valid() && (t == nil || t.Kind != "pop" && x.Kind == "pop") {
			t = x
		}
	}
	if t == nil {
		return "unknown", "no Internet target answered ping, so nothing can be said about the connection"
	}
	s := t.Stats
	name := t.Label
	if t.Note != "" {
		name = t.Note
	}
	facts := fmt.Sprintf("%s: %s ms, jitter %s ms, %.1f%% loss, %d spike(s)", name, fmtMS(s.P50), fmtMS(s.Jitter), s.LossPct, t.Spikes)
	if s.Sent < minMonitorProbes {
		return "unknown", facts + fmt.Sprintf(". Only %d probes: too few to judge stability, watch for at least a minute", s.Sent)
	}
	fewLost := s.Sent-s.Received < 2 || s.LossPct <= stableLossPct
	fewSpikes := t.Spikes*100 <= s.Sent // at most one in a hundred
	if fewLost && fewSpikes && s.Jitter <= stableJitterMs {
		return "stable", facts + ". This is a stable connection"
	}
	return "unstable", facts + ". " + mostlyWhere(r.Events, t.Label)
}

// mostlyWhere names the place most incidents of a target point to.
func mostlyWhere(events []MonitorEvent, label string) string {
	n := map[string]int{}
	best := ""
	for _, e := range events {
		if e.Target != label || e.Where == "" {
			continue
		}
		n[e.Where]++
		if best == "" || n[e.Where] > n[best] {
			best = e.Where
		}
	}
	if best == "" || best == whereUnknown {
		return "The connection is unstable; where cannot be told from these targets"
	}
	return "The connection is unstable, mostly " + whereText[best]
}

// errorWatch reads the error counters at the start and the end of a run.
type errorWatch struct {
	idx uint32
	ok  bool
	a   IfStat
	ua  UDPStat
}

func newErrorWatch(idx uint32, ok bool) errorWatch {
	w := errorWatch{idx: idx}
	if !ok {
		return w
	}
	a, e1 := sys.Counters.Interface(idx)
	ua, e2 := sys.Counters.UDP()
	w.a, w.ua, w.ok = a, ua, e1 == nil && e2 == nil
	return w
}

func (w errorWatch) delta(seconds float64) *CounterDelta {
	if !w.ok {
		return nil
	}
	b, e1 := sys.Counters.Interface(w.idx)
	ub, e2 := sys.Counters.UDP()
	if e1 != nil || e2 != nil {
		return nil
	}
	d := counterDelta(w.a, b, w.ua, ub, seconds)
	return &d
}

func renderMonitor(c *cli.Ctx, r MonitorResult) {
	c.UI.Header(fmt.Sprintf("Connection monitor: %s", (time.Duration(r.Seconds) * time.Second).String()))
	var rows [][]string
	for _, t := range r.Targets {
		s := t.Stats
		name := t.Label
		if t.Note != "" {
			name += " " + c.UI.Dim("("+t.Note+")")
		}
		rows = append(rows, []string{name, fmtMS(s.P50), fmtMS(s.P95), fmtMS(s.Max), fmtMS(s.Jitter), fmt.Sprintf("%d of %d", s.Sent-s.Received, s.Sent), strconv.Itoa(t.Spikes)})
	}
	c.UI.Table([]string{"TARGET", "P50 MS", "P95", "MAX", "JITTER", "LOST", "SPIKES"}, rows)
	const show = 20
	if n := len(r.Events); n > 0 {
		var ev [][]string
		for _, e := range r.Events[max(0, n-show):] {
			ev = append(ev, []string{e.Time.Local().Format("15:04:05"), e.Kind, e.Target, e.Detail})
		}
		c.UI.Table([]string{"TIME", "EVENT", "TARGET", "WHAT"}, ev)
		if n > show {
			c.UI.Info("showing the last %d of %d events; --json or --out lists them all", show, n+r.EventsNotListed)
		}
	}
	if a := r.Adapter; a != nil && a.InErrors+a.OutErrors > 0 {
		c.UI.Warn("the network adapter counted %d damaged packets during the run: check the cable, the port and the driver", a.InErrors+a.OutErrors)
	}
	switch r.Status {
	case "stable":
		c.UI.OK("%s", r.Summary)
	default:
		c.UI.Warn("%s", r.Summary)
	}
	c.UI.Info("%s", r.Note)
}
