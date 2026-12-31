package netx

import (
	"context"
	"fmt"
	"math"
	"net/netip"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// The measured effect of a change: the same probes before and after it. A
// difference counts only when it is larger than what the line does by itself,
// and no gain is ever claimed without such a measurement.

const (
	effectProbes   = 30
	effectInterval = 100 * time.Millisecond
	effectSettle   = 3 * time.Second // after an adapter restart
	minNoiseMs     = 0.5             // what a ping from user mode can tell apart
)

const (
	verdictBetter  = "better"
	verdictWorse   = "worse"
	verdictSame    = "no measurable difference"
	verdictUnknown = "not measured"
)

// EffectRow compares one target.
type EffectRow struct {
	Label  string `json:"label"`
	Kind   string `json:"kind"` // gateway | host | pop | dns
	Before Stats  `json:"before"`
	After  Stats  `json:"after"`
	// DeltaMs is the change of the median; negative = faster.
	DeltaMs *float64 `json:"deltaMs"`
	// NoiseMs is the smallest difference this measurement can prove.
	NoiseMs *float64 `json:"noiseMs"`
	Verdict string   `json:"verdict"`
	Reason  string   `json:"reason,omitempty"`
}

// Effect is the comparison in a ChangeReport.
type Effect struct {
	Targets []EffectRow `json:"targets"`
	Verdict string      `json:"verdict"`
	Summary string      `json:"summary"`
	// Rollback is the command to run when the change made things worse.
	Rollback string `json:"recommendedRollback,omitempty"`
}

// effectMeter measures the same things twice.
type effectMeter struct {
	targets []Target
	// dns asks the DNS servers in use now; nil = not part of this change.
	dns func(ctx context.Context) []Sample

	before    [][]Sample
	dnsBefore []Sample
}

// newEffectMeter watches the router, 1.1.1.1 and the relay found earlier. It
// never searches for a relay: that would take longer than the change.
func newEffectMeter(c *cli.Ctx) *effectMeter {
	m := &effectMeter{}
	if rt, err := defaultRoute(); err == nil && rt.NextHop.Is4() {
		m.targets = append(m.targets, Target{Label: "gateway", Kind: "gateway", Addr: rt.NextHop})
	}
	m.targets = append(m.targets, Target{Label: "cloudflare", Kind: "host", Addr: netip.MustParseAddr("1.1.1.1")})
	if t, ok := rememberedPOP(c); ok {
		m.targets = append(m.targets, t)
	}
	return m
}

func (m *effectMeter) sample(ctx context.Context) ([][]Sample, []Sample) {
	s := probeSeries(ctx, m.targets, probeConfig{Count: effectProbes, Interval: effectInterval, Opts: PingOpts{Timeout: time.Second}})
	if m.dns == nil {
		return s, nil
	}
	return s, m.dns(ctx)
}

func (m *effectMeter) start(ctx context.Context) { m.before, m.dnsBefore = m.sample(ctx) }

// finish measures again and compares. session is the rollback session.
func (m *effectMeter) finish(ctx context.Context, session string) *Effect {
	after, dnsAfter := m.sample(ctx)
	if ctx.Err() != nil {
		return nil // half a measurement is no comparison
	}
	e := &Effect{Verdict: verdictUnknown}
	for i, t := range m.targets {
		label := t.Label
		if t.Kind == "pop" {
			label += " (" + t.Note + ")"
		}
		e.Targets = append(e.Targets, compareSeries(label, t.Kind, m.before[i], after[i]))
	}
	if m.dns != nil {
		e.Targets = append(e.Targets, compareSeries("DNS lookup", "dns", m.dnsBefore, dnsAfter))
	}
	e.judge(session)
	return e
}

// medianSpread is three standard errors of the median (1.253 sd / sqrt(n)
// each), which chance alone exceeds a few times in a thousand.
func medianSpread(a, b Stats) float64 {
	se := func(s Stats) float64 { return 1.253 * s.StdDev / math.Sqrt(float64(s.Received)) }
	return 3 * math.Hypot(se(a), se(b))
}

func compareSeries(label, kind string, before, after []Sample) EffectRow {
	a, b := ComputeStats(before), ComputeStats(after)
	r := EffectRow{Label: label, Kind: kind, Before: a, After: b, Verdict: verdictUnknown}
	lostBefore, lostAfter := a.Sent-a.Received, b.Sent-b.Received
	if a.Received < minBaseline {
		r.Reason = "too few answers before the change"
		return r
	}
	if b.Received < minBaseline {
		r.Verdict, r.Reason = verdictWorse, fmt.Sprintf("%d of %d probes lost, %d before", lostAfter, b.Sent, lostBefore)
		return r
	}
	// How far the line moved by itself within the first measurement.
	h1, h2 := ComputeStats(before[:len(before)/2]), ComputeStats(before[len(before)/2:])
	drift := 0.0
	if h1.Valid() && h2.Valid() {
		drift = 2 * math.Abs(h1.P50-h2.P50)
	}
	noise := max(minNoiseMs, medianSpread(a, b), drift)
	delta := b.P50 - a.P50
	r.DeltaMs, r.NoiseMs = optional(delta), optional(noise)
	jitter, jitterNoise := b.Jitter-a.Jitter, max(1, a.Jitter)
	switch {
	case lostAfter-lostBefore >= 2:
		r.Verdict, r.Reason = verdictWorse, fmt.Sprintf("%d of %d probes lost, %d before", lostAfter, b.Sent, lostBefore)
	case delta > noise:
		r.Verdict, r.Reason = verdictWorse, fmt.Sprintf("%.1f ms slower (noise %.1f ms)", delta, noise)
	case jitter > jitterNoise:
		r.Verdict, r.Reason = verdictWorse, fmt.Sprintf("jitter %.1f ms, %.1f ms before", b.Jitter, a.Jitter)
	case delta < -noise:
		r.Verdict, r.Reason = verdictBetter, fmt.Sprintf("%.1f ms faster (noise %.1f ms)", -delta, noise)
	case jitter < -max(1, a.Jitter/2):
		r.Verdict, r.Reason = verdictBetter, fmt.Sprintf("jitter %.1f ms, %.1f ms before", b.Jitter, a.Jitter)
	default:
		r.Verdict, r.Reason = verdictSame, fmt.Sprintf("%+.1f ms, less than the noise of %.1f ms", delta, noise)
	}
	return r
}

func (e *Effect) judge(session string) {
	by := map[string][]string{}
	for _, t := range e.Targets {
		by[t.Verdict] = append(by[t.Verdict], t.Label+": "+t.Reason)
	}
	switch {
	case len(by[verdictWorse]) > 0:
		e.Verdict = verdictWorse
		e.Rollback = "cs2opt rollback " + session + " --apply"
		e.Summary = "measured worse after the change (" + strings.Join(by[verdictWorse], "; ") + "). Measure again with 'cs2opt network ping'; if it stays, undo with: " + e.Rollback
	case len(by[verdictBetter]) > 0:
		e.Verdict = verdictBetter
		e.Summary = "measured better after the change (" + strings.Join(by[verdictBetter], "; ") + "). This is one short measurement on this line, not a promise for a match"
	case len(by[verdictSame]) > 0:
		e.Verdict = verdictSame
		e.Summary = "no measurable difference in latency, jitter or loss"
	default:
		e.Summary = "the effect could not be measured: too few pings were answered"
	}
}

// dnsLookups times raw queries to the servers an adapter uses now.
func dnsLookups(c *cli.Ctx, ifIndex uint32) func(ctx context.Context) []Sample {
	return func(ctx context.Context) []Sample {
		entries, err := effectiveDNS(c, ifIndex)
		if err != nil {
			return nil
		}
		var server netip.Addr
		for _, s := range effectiveV4(entries) {
			if a, err := parseAddr(s); err == nil && a.Is4() {
				server = a
				break // Windows asks the first server; the others are for failures
			}
		}
		if !server.IsValid() {
			return nil
		}
		var out []Sample
		for range 3 {
			for _, n := range popularNames {
				if ctx.Err() != nil {
					return out
				}
				a, err := sys.DNS.Query(ctx, server, n, 2*time.Second)
				out = append(out, Sample{Seq: len(out), OK: err == nil && a.RCode == 0, RTT: ms(a.RTT)})
			}
		}
		return out
	}
}

const measureHelp = "compare latency, jitter and loss before and after the change (about 7 s; --measure=false skips it)"
