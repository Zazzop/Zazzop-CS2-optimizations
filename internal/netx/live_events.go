package netx

import (
	"math"
	"time"
)

// Live events. A running measurement hands these to the front end through
// c.UI.Live; "type" tells them apart:
//
//	probe        one round of ping, plot or monitor
//	server       one finished relay location of `network servers`
//	hop          one step of `network route`
//	pathping     all steps after another round of `network route --pathping`
//	bufferbloat  half a second of `network bufferbloat`
//	usage        one second of `network usage`
//	mtu          one tested packet size of `network mtu`
//
// They are for charts only. The result document of the command is complete
// without them. A time that was not measured is null, never 0.

// liveWindow is how many probes the statistics of a live event cover.
const liveWindow = 60

// LivePoint is one target in a LiveRound.
type LivePoint struct {
	Label string   `json:"label"`
	Kind  string   `json:"kind"` // gateway | host | pop
	POP   string   `json:"pop,omitempty"`
	Place string   `json:"place,omitempty"`
	RTT   *float64 `json:"rttMs"` // null = lost
	// Of the last 60 probes.
	P50     *float64 `json:"p50Ms"`
	Jitter  *float64 `json:"jitterMs"`
	LossPct *float64 `json:"lossPct"` // null while the target has never answered
}

// LiveServer is one finished location of `network servers`.
type LiveServer struct {
	Type   string    `json:"type"` // "server"
	Done   int       `json:"done"`
	Total  int       `json:"total"`
	Server ServerRow `json:"server"`
}

// LiveBloat is the state of a running bufferbloat test, about twice a second.
type LiveBloat struct {
	Type      string   `json:"type"`  // "bufferbloat"
	Phase     string   `json:"phase"` // idle | download | upload
	Step      int      `json:"step"`  // 1..3
	Seconds   float64  `json:"seconds"`
	RTTMs     *float64 `json:"rttMs"` // median since the last event
	GatewayMs *float64 `json:"gatewayMs"`
	Mbps      float64  `json:"mbps"`
}

// LiveHop is one step of a route while it is discovered.
type LiveHop struct {
	Type string `json:"type"` // "hop"
	Hop  Hop    `json:"hop"`
}

// LiveHops is the whole route after another round of --pathping.
type LiveHops struct {
	Type  string `json:"type"` // "pathping"
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Hops  []Hop  `json:"hops"`
}

// LiveRound is one round of probes to every target.
type LiveRound struct {
	Type    string         `json:"type"` // "probe"
	Seq     int            `json:"seq"`
	Total   int            `json:"total,omitempty"` // 0 = until cancelled
	Time    time.Time      `json:"time"`
	Targets []LivePoint    `json:"targets"`
	Events  []MonitorEvent `json:"events,omitempty"` // monitor only: new in this round
}

// liveRound describes the newest round of a probe series.
func liveRound(targets []Target, series [][]Sample, round, total int) LiveRound {
	r := LiveRound{Type: "probe", Seq: round, Total: total, Targets: make([]LivePoint, len(targets))}
	for i, t := range targets {
		p := LivePoint{Label: t.Label, Kind: t.Kind, POP: t.POP}
		if t.Kind == "pop" {
			p.Place = t.Note
		}
		s := series[i]
		st := ComputeStats(lastSamples(s, liveWindow))
		if st.Valid() {
			p.P50, p.LossPct = optional(st.P50), optional(st.LossPct)
			if st.Received > 1 {
				p.Jitter = optional(st.Jitter)
			}
		} else if answered(s) {
			p.LossPct = optional(100)
		}
		if n := len(s); n > 0 && s[n-1].Seq == round {
			r.Time = s[n-1].Time
			if s[n-1].OK {
				p.RTT = optional(s[n-1].RTT)
			}
		}
		r.Targets[i] = p
	}
	return r
}

func lastSamples(s []Sample, n int) []Sample { return s[max(0, len(s)-n):] }

func answered(s []Sample) bool {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i].OK {
			return true
		}
	}
	return false
}

// round1 rounds for display and JSON where more digits would only pretend
// precision.
func round1(v float64) float64 { return math.Round(v*10) / 10 }
