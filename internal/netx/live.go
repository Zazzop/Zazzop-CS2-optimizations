package netx

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/live"
)

func init() { live.Register(live.Source{Name: "net", Run: runLiveNet}) }

// The dashboard source: one small ping per second to the gateway and one to
// the nearest relay, and the byte counters of the adapter. It runs only while
// the dashboard is visible (see internal/live).

const (
	liveTick    = time.Second
	liveTimeout = 900 * time.Millisecond // a round must fit into one tick
	// How long to wait before looking for a relay again after a failure.
	liveRetryRelay = 5 * time.Minute
)

// watched is one pinged target of the dashboard.
type watched struct {
	target Target
	ok     bool // target is known
	window []Sample
	ever   bool // it answered at least once
	silent int  // unanswered probes in a row
	next   time.Time
}

func (w *watched) set(t Target) { *w = watched{target: t, ok: true} }

// pause is the wait before the next probe. A target that does not answer is
// asked less and less often: it may not want to be asked at all.
func (w *watched) pause() time.Duration {
	switch {
	case w.silent < 10:
		return liveTick
	case w.silent < 20:
		return 5 * time.Second
	}
	return 30 * time.Second
}

func (w *watched) add(s Sample, now time.Time) {
	w.window = lastSamples(append(w.window, s), liveWindow)
	if s.OK {
		w.ever, w.silent = true, 0
	} else {
		w.silent++
	}
	w.next = now.Add(w.pause())
}

func (w *watched) last() (float64, bool) {
	if n := len(w.window); n > 0 && w.window[n-1].OK {
		return w.window[n-1].RTT, true
	}
	return 0, false
}

func (w *watched) lossPct() (float64, bool) {
	if !w.ever {
		return 0, false
	}
	return ComputeStats(w.window).LossPct, true
}

func runLiveNet(ctx context.Context, base *cli.Ctx, update func(func(*live.Snapshot))) {
	c := base.Fork(ctx, base.UI, base.Opts, nil)
	var (
		mu       sync.Mutex // the search for a relay runs beside the loop
		wg       sync.WaitGroup
		relay    watched
		relayWhy = "looking for the nearest Valve relay"
		busy     bool
		retry    time.Time
		network  int // counts network changes
	)
	defer wg.Wait()
	search := func() {
		busy = true
		started := network
		wg.Add(1)
		go func() {
			defer wg.Done()
			t, err := nearestPOP(c)
			mu.Lock()
			defer mu.Unlock()
			busy = false
			switch {
			case started != network:
				return // found on another network: search again
			case err == nil:
				relay.set(t)
				relayWhy = ""
				return
			case errors.Is(err, errNoRelayAnswer):
				relayWhy = explainSilence(ctx)
			default:
				relayWhy = "the nearest Valve relay is not known: " + err.Error()
			}
			retry = sys.Now().Add(liveRetryRelay)
		}()
	}

	var gw watched
	var route Route
	var prev IfStat
	var prevAt time.Time
	havePrev := false
	for ctx.Err() == nil {
		start := sys.Now()
		rt, rerr := defaultRoute()
		if rerr != nil || rt != route {
			// Another network: nothing measured before is true for it.
			route, havePrev, gw = rt, false, watched{}
			if rerr == nil && rt.NextHop.Is4() {
				gw.set(Target{Label: "gateway", Kind: "gateway", Addr: rt.NextHop})
			}
			mu.Lock()
			network++
			relay = watched{}
			relayWhy, retry = "looking for the nearest Valve relay", time.Time{}
			mu.Unlock()
		}
		mu.Lock()
		if rerr == nil && !relay.ok && !busy && !start.Before(retry) {
			search()
		}
		r, why := relay, relayWhy
		mu.Unlock()

		var round sync.WaitGroup
		probe := func(w *watched) {
			if !w.ok || start.Before(w.next) {
				return
			}
			round.Add(1)
			go func() {
				defer round.Done()
				rep := sys.ICMP.Ping(ctx, w.target.Addr, PingOpts{Timeout: liveTimeout})
				if ctx.Err() == nil {
					w.add(Sample{Time: start, OK: rep.OK, RTT: ms(rep.RTT)}, start)
				}
			}()
		}
		probe(&gw)
		probe(&r)
		round.Wait()
		if ctx.Err() != nil {
			return
		}
		mu.Lock()
		if relay.ok && relay.target == r.target {
			relay = r
		}
		mu.Unlock()

		cur, cerr := IfStat{}, rerr
		if rerr == nil {
			cur, cerr = sys.Counters.Interface(rt.IfIndex)
		}
		now := sys.Now()
		secs := now.Sub(prevAt).Seconds()
		update(func(sn *live.Snapshot) {
			fillNet(sn, rerr, &gw, &r, why)
			sn.Net.RxMbps, sn.Net.TxMbps = nil, nil
			switch {
			case cerr != nil:
				noteRate(sn, "the adapter counters could not be read: "+cerr.Error())
			case !havePrev || secs <= 0:
				noteRate(sn, "measuring")
			default:
				sn.Net.RxMbps = live.F(mbps(grown(prev.InOctets, cur.InOctets), secs))
				sn.Net.TxMbps = live.F(mbps(grown(prev.OutOctets, cur.OutOctets), secs))
				noteRate(sn, "")
			}
		})
		prev, prevAt, havePrev = cur, now, cerr == nil
		if sys.Sleep(ctx, liveTick-sys.Now().Sub(start)) != nil {
			return
		}
	}
}

// fillNet writes the latency part of a snapshot. relayWhy explains a relay
// that is not known yet.
func fillNet(sn *live.Snapshot, noRoute error, gw, relay *watched, relayWhy string) {
	sn.Net.GatewayMs, sn.Net.RelayMs, sn.Net.LossPct, sn.Net.RelayPOP = nil, nil, nil, ""
	if noRoute != nil {
		for _, k := range []string{"net.gatewayMs", "net.relayMs", "net.lossPct"} {
			note(sn, k, "this PC has no connection to the Internet")
		}
		return
	}
	switch v, ok := gw.last(); {
	case ok:
		sn.Net.GatewayMs = live.F(v)
		note(sn, "net.gatewayMs", "")
	case !gw.ok:
		note(sn, "net.gatewayMs", "this connection has no IPv4 gateway (VPN or mobile link)")
	case !gw.ever:
		note(sn, "net.gatewayMs", "the router does not answer ping. Many are set up like that")
	default:
		note(sn, "net.gatewayMs", "the last ping was lost")
	}
	if !relay.ok {
		note(sn, "net.relayMs", relayWhy)
		note(sn, "net.lossPct", relayWhy)
		return
	}
	sn.Net.RelayPOP = relay.target.POP
	switch v, ok := relay.last(); {
	case ok:
		sn.Net.RelayMs = live.F(v)
		note(sn, "net.relayMs", "")
	case !relay.ever:
		note(sn, "net.relayMs", "the relay does not answer ping. This network may block it; the game uses UDP")
	default:
		note(sn, "net.relayMs", "the last ping was lost")
	}
	if v, ok := relay.lossPct(); ok {
		sn.Net.LossPct = live.F(v)
		note(sn, "net.lossPct", "")
	} else {
		note(sn, "net.lossPct", "loss is only known once the relay has answered")
	}
}

func noteRate(sn *live.Snapshot, why string) {
	note(sn, "net.rxMbps", why)
	note(sn, "net.txMbps", why)
}

// note sets or (with "") removes the reason for a missing value.
func note(sn *live.Snapshot, field, why string) {
	if why == "" {
		delete(sn.Notes, field)
		return
	}
	if sn.Notes == nil {
		sn.Notes = map[string]string{}
	}
	sn.Notes[field] = why
}
