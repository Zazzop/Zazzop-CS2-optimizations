package netx

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Where a problem was, as far as pings to several targets can tell.
const (
	whereHome    = "home"    // the router was affected as well: cable, Wi-Fi or router
	whereLine    = "line"    // router fine, every Internet target affected: line or provider
	whereTarget  = "target"  // only this target: its server or the way to it
	whereRouter  = "router"  // only the router's own answer was late; traffic through it was fine
	whereUnknown = "unknown" // not enough targets answer to tell
)

var whereText = map[string]string{
	whereHome:    "inside your home network (cable, Wi-Fi or router)",
	whereLine:    "after your router (Internet line or provider)",
	whereTarget:  "only this target (its server or the way to it)",
	whereRouter:  "only the router's own ping answer; traffic through it was not affected, so this is harmless",
	whereUnknown: "cannot be told: too few targets answer ping",
}

// MonitorEvent is one incident at one target. Bad probes that follow each
// other belong to the same incident.
type MonitorEvent struct {
	Time   time.Time `json:"time"`
	End    time.Time `json:"end"`
	Kind   string    `json:"kind"` // spike | loss | route
	Target string    `json:"target,omitempty"`
	Probes int       `json:"probes,omitempty"`
	// Spike only: the worst answer and what was normal just before.
	PeakMs   *float64 `json:"peakMs,omitempty"`
	NormalMs *float64 `json:"normalMs,omitempty"`
	Where    string   `json:"where,omitempty"`
	Detail   string   `json:"detail"`
}

const (
	maxMonitorEvents = 500
	// A baseline needs a few answers before a spike can be recognised.
	minBaseline = 5
)

// eventFinder finds spikes and losses while the probes come in.
type eventFinder struct {
	spikeMs float64
	targets []Target
	open    []*MonitorEvent // the running incident per target
	events  []*MonitorEvent
	spikes  []int // incidents per target; keeps counting after the cap
	losses  []int
	dropped int
}

func newEventFinder(targets []Target, spikeMs float64) *eventFinder {
	n := len(targets)
	return &eventFinder{spikeMs: spikeMs, targets: targets, open: make([]*MonitorEvent, n), spikes: make([]int, n), losses: make([]int, n)}
}

// baseline is the median of the answers before the newest sample. A median
// ignores earlier spikes, a mean would hide the next one.
func baseline(s []Sample) (float64, bool) {
	var v []float64
	for _, x := range lastSamples(s[:len(s)-1], liveWindow) {
		if x.OK {
			v = append(v, x.RTT)
		}
	}
	if len(v) < minBaseline {
		return 0, false
	}
	sort.Float64s(v)
	return Percentile(v, 50), true
}

// round looks at the newest samples and returns the incidents that began.
func (f *eventFinder) round(seq int, series [][]Sample) []MonitorEvent {
	n := len(f.targets)
	kind, normal, known := make([]string, n), make([]float64, n), make([]bool, n)
	remotes, badRemotes, gw := 0, 0, -1
	for i, t := range f.targets {
		s := series[i]
		if len(s) == 0 || s[len(s)-1].Seq != seq || !answered(s) {
			continue // a target that never answers cannot say anything
		}
		known[i] = true
		last := s[len(s)-1]
		if b, ok := baseline(s); !last.OK {
			kind[i] = "loss"
		} else if ok && last.RTT > b+f.spikeMs {
			kind[i], normal[i] = "spike", b
		}
		if t.Kind == "gateway" {
			gw = i
			continue
		}
		remotes++
		if kind[i] != "" {
			badRemotes++
		}
	}
	var began []*MonitorEvent
	for i := range f.targets {
		if !known[i] || kind[i] == "" {
			f.open[i] = nil
			continue
		}
		s := series[i][len(series[i])-1]
		where := locate(i == gw, gw >= 0, gw >= 0 && kind[gw] != "", remotes, badRemotes)
		e := f.open[i]
		if e == nil || e.Kind != kind[i] {
			e = &MonitorEvent{Time: s.Time, Kind: kind[i], Target: f.targets[i].Label, Where: where}
			if kind[i] == "loss" {
				f.losses[i]++
			} else {
				f.spikes[i]++
				e.NormalMs = optional(normal[i])
			}
			f.open[i] = e
			if len(f.events) < maxMonitorEvents {
				f.events = append(f.events, e)
			} else {
				f.dropped++
			}
			began = append(began, e)
		} else if rankWhere(where) > rankWhere(e.Where) {
			e.Where = where
		}
		e.End = s.Time
		e.Probes++
		if s.OK {
			e.PeakMs = optional(math.Max(s.RTT, deref(e.PeakMs)))
		}
		e.Detail = e.describe()
	}
	out := make([]MonitorEvent, len(began))
	for i, e := range began {
		out[i] = *e
	}
	return out
}

// add records an incident that does not come from a probe.
func (f *eventFinder) add(e MonitorEvent) {
	if len(f.events) < maxMonitorEvents {
		f.events = append(f.events, &e)
	} else {
		f.dropped++
	}
}

func (f *eventFinder) list() []MonitorEvent {
	out := make([]MonitorEvent, len(f.events))
	for i, e := range f.events {
		out[i] = *e
	}
	return out
}

// locate compares the targets of one round.
func locate(isGateway, gwKnown, gwBad bool, remotes, badRemotes int) string {
	switch {
	case isGateway && badRemotes == 0 && remotes > 0:
		return whereRouter
	case gwBad:
		return whereHome
	case remotes > 1 && badRemotes < remotes:
		return whereTarget
	case gwKnown && remotes > 1:
		return whereLine
	}
	return whereUnknown
}

// rankWhere orders the places by how much of the connection they explain. A
// longer incident keeps the widest one it reached.
func rankWhere(w string) int {
	switch w {
	case whereHome:
		return 4
	case whereLine:
		return 3
	case whereTarget:
		return 2
	case whereRouter:
		return 1
	}
	return 0
}

func (e MonitorEvent) describe() string {
	where := whereText[e.Where]
	if e.Kind == "loss" {
		if e.Probes == 1 {
			return "1 ping lost: " + where
		}
		return fmt.Sprintf("%d pings in a row lost: %s", e.Probes, where)
	}
	return fmt.Sprintf("%s ms instead of about %s ms: %s", fmtMS(deref(e.PeakMs)), fmtMS(deref(e.NormalMs)), where)
}

func deref(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// TimelinePoint is one slice of a long run, small enough to draw.
type TimelinePoint struct {
	Time   time.Time `json:"time"`
	Median *float64  `json:"p50Ms"` // null = nothing answered
	Max    *float64  `json:"maxMs"`
	Sent   int       `json:"sent"`
	Lost   int       `json:"lost"`
}

// timeline reduces a series to at most n points. The maximum is kept, so a
// single spike stays visible after an hour.
func timeline(s []Sample, n int) []TimelinePoint {
	if len(s) == 0 || n <= 0 {
		return nil
	}
	size := (len(s) + n - 1) / n
	out := make([]TimelinePoint, 0, n)
	for i := 0; i < len(s); i += size {
		part := s[i:min(i+size, len(s))]
		st := ComputeStats(part)
		out = append(out, TimelinePoint{Time: part[0].Time, Median: optional(st.P50), Max: optional(st.Max), Sent: st.Sent, Lost: st.Sent - st.Received})
	}
	return out
}
