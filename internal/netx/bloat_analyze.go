package netx

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Bufferbloat validity rules and grading. Pure functions: every rule here is
// tested without a network.
//
// A grade compares the mean latency of an idle line with the mean latency of
// a loaded line. That comparison is only true for probes that were sent while
// the load was running, so every phase is first cut to its loaded window
// (warm-up removed, nothing after the moment the transfers stopped) and then
// checked. A phase that fails a rule is never graded.

// gradeInvalid replaces the letter when the test did not measure a load.
const gradeInvalid = "invalid"

// bloatRules are the minimum conditions for a graded phase.
type bloatRules struct {
	MinIdleReplies int           // replies on the idle line
	MinLoaded      time.Duration // loaded time after the warm-up
	MinSent        int           // probes sent inside the loaded window
	MinReplies     int           // replies inside the loaded window
	MinBytes       int64         // data moved by the whole phase
	MinActive      float64       // share of rate samples that really moved data
}

var defaultBloatRules = bloatRules{
	MinIdleReplies: 10,
	MinLoaded:      3 * time.Second,
	MinSent:        20,
	MinReplies:     20,
	MinBytes:       500_000,
	MinActive:      0.7,
}

// ratePoint is the cumulative byte count at one moment of a load phase.
type ratePoint struct {
	At    time.Time
	Bytes int64
}

// loadObs is what was observed while one load phase ran.
type loadObs struct {
	Start     time.Time
	Stop      time.Time // when the last transfer ended (or the phase was over)
	Planned   time.Duration
	Warmup    time.Duration
	Bytes     int64
	Rate      []ratePoint
	BudgetHit bool
	LastErr   string
	Upload    bool
}

func (o loadObs) window() (from, to time.Time) { return o.Start.Add(o.Warmup), o.Stop }

// trimTail moves Stop back to the last moment the line was still busy. When
// the byte budget runs out the parallel streams end one after the other; the
// last seconds would otherwise count a half-loaded line as loaded.
func (o *loadObs) trimTail() {
	var d []float64
	for i := 1; i < len(o.Rate); i++ {
		d = append(d, float64(o.Rate[i].Bytes-o.Rate[i-1].Bytes))
	}
	if len(d) == 0 {
		return
	}
	sort.Float64s(d)
	half := Percentile(d, 50) / 2
	for i := len(o.Rate) - 1; i > 0 && float64(o.Rate[i].Bytes-o.Rate[i-1].Bytes) < half; i-- {
		if o.Rate[i-1].At.Before(o.Stop) {
			o.Stop = o.Rate[i-1].At
		}
	}
}

// mbps is the average throughput while the load ran (not over idle time).
func (o loadObs) mbps() float64 {
	s := o.Stop.Sub(o.Start).Seconds()
	if s <= 0 {
		return 0
	}
	return float64(o.Bytes) * 8 / s / 1e6
}

// duringLoad keeps the probes sent inside the loaded window.
func duringLoad(s []Sample, from, to time.Time) []Sample {
	var out []Sample
	for _, x := range s {
		if !x.Time.Before(from) && x.Time.Before(to) {
			out = append(out, x)
		}
	}
	return out
}

// activeShare is the share of rate samples inside the window that moved at
// least a fifth of the median sample. A stalled transfer scores low.
func activeShare(o loadObs) float64 {
	from, to := o.window()
	var d []float64
	for i := 1; i < len(o.Rate); i++ {
		if o.Rate[i-1].At.Before(from) || o.Rate[i].At.After(to) {
			continue
		}
		d = append(d, float64(o.Rate[i].Bytes-o.Rate[i-1].Bytes))
	}
	if len(d) == 0 {
		return 0
	}
	sorted := append([]float64(nil), d...)
	sort.Float64s(sorted)
	med := Percentile(sorted, 50)
	if med <= 0 {
		return 0
	}
	n := 0
	for _, v := range d {
		if v >= med/5 {
			n++
		}
	}
	return float64(n) / float64(len(d))
}

// suggestMaxMB estimates the budget that would keep this line loaded long
// enough. Download gets 60% of the budget, upload the rest.
func suggestMaxMB(o loadObs, r bloatRules) int {
	share := 0.6
	if o.Upload {
		share = 0.4
	}
	sec := (o.Warmup + r.MinLoaded).Seconds() * 1.5
	return int(math.Ceil(o.mbps()/8*sec/share/50) * 50)
}

// checkIdle returns why the idle phase cannot serve as a baseline ("" = ok).
func checkIdle(idle Stats, r bloatRules) string {
	if idle.Received >= r.MinIdleReplies {
		return ""
	}
	if idle.Sent >= r.MinIdleReplies {
		return fmt.Sprintf("the probe target answered only %d of %d idle probes: choose another --target", idle.Received, idle.Sent)
	}
	return fmt.Sprintf("only %d idle probes were sent (at least %d needed): raise --idle or lower --interval", idle.Sent, r.MinIdleReplies)
}

// checkLoad returns why a load phase cannot be graded ("" = ok). probes are
// the statistics of the loaded window.
func checkLoad(o loadObs, probes Stats, r bloatRules) string {
	if o.Bytes < r.MinBytes {
		why := fmt.Sprintf("almost no data was transferred (%.2f MB), so the line was never loaded", float64(o.Bytes)/1e6)
		if o.LastErr != "" {
			why += "; last transfer error: " + o.LastErr
		}
		return why + ". Check that the speed-test endpoint is reachable or use --endpoint"
	}
	from, to := o.window()
	loaded := max(to.Sub(from), 0)
	if loaded < r.MinLoaded {
		why := fmt.Sprintf("the load ran for only %.1f s after the %.0f s warm-up (at least %.0f s needed)",
			loaded.Seconds(), o.Warmup.Seconds(), r.MinLoaded.Seconds())
		if !o.BudgetHit {
			return why + ": raise --load"
		}
		mb := suggestMaxMB(o, r)
		if mb > maxBloatMB {
			return why + fmt.Sprintf(" because the --max-mb budget ran out at %.0f Mbps: this line is too fast for the %d MB limit at this warm-up; add --warmup 1s --max-mb %d",
				o.mbps(), maxBloatMB, maxBloatMB)
		}
		return why + fmt.Sprintf(" because the --max-mb budget ran out at %.0f Mbps: use --max-mb %d or more (it really transfers that much data)", o.mbps(), mb)
	}
	if a := activeShare(o); a < r.MinActive {
		if strings.HasPrefix(o.LastErr, "HTTP 4") {
			return "the speed-test server refused to transfer more data (" + o.LastErr + "). This says nothing about your line: wait some minutes before the next test, or use --endpoint"
		}
		why := fmt.Sprintf("the transfer stalled: data was moving in only %.0f%% of the loaded time", a*100)
		if o.LastErr != "" {
			why += "; last transfer error: " + o.LastErr
		}
		return why + ". Run the test again"
	}
	if probes.Sent < r.MinSent {
		return fmt.Sprintf("only %d latency probes fell into the loaded time (at least %d needed): raise --load or lower --interval", probes.Sent, r.MinSent)
	}
	if probes.Received < r.MinReplies {
		return fmt.Sprintf("%d of %d probes were lost under load, too few replies to grade latency. Loss this high is itself a serious problem (or the target drops pings under load: try another --target)",
			probes.Sent-probes.Received, probes.Sent)
	}
	return ""
}

// gradePhase fills the verdict of a load phase against the idle baseline.
func gradePhase(p *PhaseResult, idle Stats, idleWhy string, o loadObs, r bloatRules) {
	p.Increase, p.MedianIncrease, p.P95Increase = num(p.Target.Avg-idle.Avg), num(p.Target.P50-idle.P50), num(p.Target.P95-idle.P95)
	p.InvalidReason = checkLoad(o, p.Target, r)
	if p.InvalidReason == "" && idleWhy != "" {
		p.InvalidReason = "no usable idle baseline: " + idleWhy
	}
	p.Valid = p.InvalidReason == ""
	if p.Valid {
		p.Grade = Grade(p.Increase)
	} else {
		p.Grade = gradeInvalid
	}
}

// gradeBloat combines the phases: phases[0] is idle, the others are loads.
// One invalid phase invalidates the overall grade, because the grade is the
// worst of both directions and one of them is unknown.
func gradeBloat(res *BloatResult) {
	res.Valid, res.InvalidReason = true, ""
	worst := math.Inf(-1)
	for _, p := range res.Phases[1:] {
		if !p.Valid {
			res.Valid = false
			if res.InvalidReason != "" {
				res.InvalidReason += " | "
			}
			res.InvalidReason += p.Name + ": " + p.InvalidReason
			continue
		}
		worst = max(worst, p.Increase)
		res.LossUnderLoad = max(res.LossUnderLoad, p.Target.LossPct)
	}
	if !res.Valid || math.IsInf(worst, 0) {
		res.Valid = false
		res.Grade = gradeInvalid
		return
	}
	res.Grade = Grade(worst)
}
