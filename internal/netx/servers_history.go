package netx

import (
	"math"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/store"
)

// savedServers is what the history keeps of a `network servers` run.
type savedServers struct {
	Network  string        `json:"network"`
	Revision uint64        `json:"revision"`
	Pops     []savedServer `json:"pops"`
}

type savedServer struct {
	Code   string  `json:"code"`
	Relay  string  `json:"relay"`
	P50    float64 `json:"p50Ms"`
	Jitter float64 `json:"jitterMs"`
	Loss   float64 `json:"lossPct"`
}

// ServersChange compares a run with the previous one on the same network.
type ServersChange struct {
	Since     time.Time `json:"since"`
	HistoryID string    `json:"historyId"`
	Revision  uint64    `json:"revision"`
	Faster    int       `json:"faster"`
	Slower    int       `json:"slower"`
	// Answered then but not now, and the other way round.
	Silent []string `json:"silent,omitempty"`
	Back   []string `json:"back,omitempty"`
	Note   string   `json:"note"`
}

const serversChangeNote = "a change counts when it is larger than 3 ms, 10 % and the jitter of both runs; smaller differences are noise"

// lastServers returns the newest saved run on this network.
func lastServers(c *cli.Ctx, network string) (store.Record, savedServers, bool) {
	st, err := c.History()
	if err != nil {
		return store.Record{}, savedServers{}, false
	}
	recs, _, err := st.List(store.KindNetwork)
	if err != nil {
		return store.Record{}, savedServers{}, false
	}
	var best store.Record
	var data savedServers
	found := false
	for _, r := range recs {
		var s savedServers
		if r.Type != typeServers || found && !r.Time.After(best.Time) || r.Decode(&s) != nil || s.Network != network {
			continue
		}
		best, data, found = r, s, true
	}
	return best, data, found
}

// saveServers keeps the locations that answered.
func saveServers(c *cli.Ctx, network string, res ServersResult) string {
	s := savedServers{Network: network, Revision: res.Revision}
	for _, r := range res.Rows {
		if r.Stats != nil && r.Stats.Valid() {
			j := r.Stats.jsonSafe()
			s.Pops = append(s.Pops, savedServer{Code: r.Code, Relay: r.Relay, P50: round1(j.P50), Jitter: round1(j.Jitter), Loss: round1(j.LossPct)})
		}
	}
	return c.Remember(store.KindNetwork, typeServers, s)
}

// compareServers fills the previous values of every row.
func compareServers(rows []ServerRow, rec store.Record, old savedServers) *ServersChange {
	ch := &ServersChange{Since: rec.Time, HistoryID: rec.ID, Revision: old.Revision, Note: serversChangeNote}
	prev := map[string]savedServer{}
	for _, p := range old.Pops {
		prev[p.Code] = p
	}
	for i := range rows {
		r := &rows[i]
		if r.Stats == nil || r.Stats.Sent == 0 {
			continue
		}
		p, had := prev[r.Code]
		if !r.Stats.Valid() {
			if had {
				ch.Silent = append(ch.Silent, r.Code)
				r.PreviousMs = optional(p.P50)
			}
			continue
		}
		if !had {
			ch.Back = append(ch.Back, r.Code)
			continue
		}
		now := r.Stats.jsonSafe()
		d := now.P50 - p.P50
		r.PreviousMs, r.DeltaMs = optional(p.P50), optional(d)
		if math.Abs(d) > max(3, p.P50/10, now.Jitter+p.Jitter) {
			r.Changed = true
			if d < 0 {
				ch.Faster++
			} else {
				ch.Slower++
			}
		}
	}
	return ch
}
