package netx

import (
	"context"
	"fmt"
	"math"
	"net/netip"
	"sort"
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
	// The medians of 30 pings moved by up to 0.85 ms within one minute on a
	// quiet cable line where nothing was changed, so less proves nothing.
	minNoiseMs = 2.0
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

// medianNoise is how far chance alone moves the median: half the width of its
// three sigma interval, taken from the ranks. It needs no assumption about the
// distribution, so one spike does not widen it. v is sorted.
func medianNoise(v []float64) float64 {
	w := 150 / math.Sqrt(float64(len(v)))
	return (Percentile(v, min(50+w, 100)) - Percentile(v, max(50-w, 0))) / 2
}

// answerTimes returns the round trips and the steps from one answer to the
// next, both sorted.
func answerTimes(s []Sample) (rtt, steps []float64) {
	for _, x := range s {
		if !x.OK {
			continue
		}
		if len(rtt) > 0 {
			steps = append(steps, math.Abs(x.RTT-rtt[len(rtt)-1]))
		}
		rtt = append(rtt, x.RTT)
	}
	sort.Float64s(rtt)
	sort.Float64s(steps)
	return rtt, steps
}

// lossRose: three more lost probes on a clean line. On a line that loses some
// anyway, more than chance explains.
func lossRose(before, after int) bool {
	more := after - before
	return more >= 3 && (before == 0 || float64(more) >= 2*math.Sqrt(float64(before+after)))
}

func compareSeries(label, kind string, before, after []Sample) EffectRow {
	a, b := ComputeStats(before), ComputeStats(after)
	r := EffectRow{Label: label, Kind: kind, Before: a, After: b, Verdict: verdictUnknown}
	lostBefore, lostAfter := a.Sent-a.Received, b.Sent-b.Received
	if a.Received < minBaseline {
		r.Reason = "too few answers before the change"
		return r
	}
	lost := fmt.Sprintf("%d of %d probes lost, %d before", lostAfter, b.Sent, lostBefore)
	if b.Received < minBaseline {
		r.Verdict, r.Reason = verdictWorse, lost
		return r
	}
	// How far the line moved by itself within the first measurement.
	h1, h2 := ComputeStats(before[:len(before)/2]), ComputeStats(before[len(before)/2:])
	drift := 0.0
	if h1.Valid() && h2.Valid() {
		drift = 2 * math.Abs(h1.P50-h2.P50)
	}
	rttA, stepsA := answerTimes(before)
	rttB, stepsB := answerTimes(after)
	noise := max(minNoiseMs, math.Hypot(medianNoise(rttA), medianNoise(rttB)), drift)
	delta := b.P50 - a.P50
	r.DeltaMs, r.NoiseMs = optional(delta), optional(noise)
	// The median step, not jitterMs: that is a mean, so a single spike moves it
	// and would find a change on every line.
	jitA, jitB := Percentile(stepsA, 50), Percentile(stepsB, 50)
	jitter := fmt.Sprintf("usual jitter %.1f ms, %.1f ms before", jitB, jitA)
	jitDelta, jitNoise := jitB-jitA, max(minNoiseMs, math.Hypot(medianNoise(stepsA), medianNoise(stepsB)))
	if kind == "dns" {
		jitDelta = 0 // the names of a DNS test differ by themselves
	}
	switch {
	case lossRose(lostBefore, lostAfter):
		r.Verdict, r.Reason = verdictWorse, lost
	case delta > noise:
		r.Verdict, r.Reason = verdictWorse, fmt.Sprintf("%.1f ms slower (noise %.1f ms)", delta, noise)
	case jitDelta > jitNoise:
		r.Verdict, r.Reason = verdictWorse, jitter
	case delta < -noise:
		r.Verdict, r.Reason = verdictBetter, fmt.Sprintf("%.1f ms faster (noise %.1f ms)", -delta, noise)
	case jitDelta < -jitNoise:
		r.Verdict, r.Reason = verdictBetter, jitter
	default:
		r.Verdict, r.Reason = verdictSame, fmt.Sprintf("%+.1f ms, this measurement proves only more than %.1f ms", delta, noise)
		if lostAfter != lostBefore {
			r.Reason += "; " + lost + ", too few to judge"
		}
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
		for round := range 4 {
			for _, n := range popularNames {
				if ctx.Err() != nil {
					return out
				}
				a, err := sys.DNS.Query(ctx, server, n, 2*time.Second)
				if round == 0 {
					continue // fills the cache of the server, which would favour the second measurement
				}
				out = append(out, Sample{Seq: len(out), OK: err == nil && a.RCode == 0, RTT: ms(a.RTT)})
			}
		}
		return out
	}
}

const measureHelp = "compare latency, jitter and loss before and after the change (about 7 s; --measure=false skips it)"
