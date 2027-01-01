package netx

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/live"
)

// rememberFra stores a nearest relay for the fake network, so a test does not
// depend on the scan.
func rememberFra(t *testing.T, dir func() (string, error), rt Route) {
	t.Helper()
	p, err := dir()
	if err != nil {
		t.Fatal(err)
	}
	n := nearestChoice{POP: "fra", Place: "Frankfurt", Relay: "155.133.226.68", Network: networkID(rt), Chosen: sys.Now()}
	if err := core.WriteJSONFile(p, n); err != nil {
		t.Fatal(err)
	}
}

var testRoute = Route{IfIndex: 4, NextHop: netip.MustParseAddr("192.168.1.1")}

// runLive runs the source for n updates and returns every snapshot.
func runLive(t *testing.T, n int, setup func(e *sysEnv)) []live.Snapshot {
	t.Helper()
	withSys(t, func(e *sysEnv) { newClock().install(e); setup(e) })
	tc := testCtx(t, false)
	rememberFra(t, func() (string, error) { return nearestPath(tc.Ctx) }, testRoute)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var out []live.Snapshot
	sn := live.Snapshot{Notes: map[string]string{}}
	runLiveNet(ctx, tc.Ctx, func(f func(*live.Snapshot)) {
		f(&sn)
		if n > 10 && strings.HasPrefix(sn.Notes["net.relayMs"], "looking") {
			time.Sleep(time.Millisecond) // the search runs in real time, the clock does not
			return
		}
		cp := sn
		cp.Notes = map[string]string{}
		for k, v := range sn.Notes {
			cp.Notes[k] = v
		}
		if out = append(out, cp); len(out) >= n {
			cancel()
		}
	})
	return out
}

func TestLiveNetMeasures(t *testing.T) {
	var bytesIn uint64
	got := runLive(t, 400, func(e *sysEnv) {
		e.ICMP = &fakePinger{fn: func(d netip.Addr, _ PingOpts, n int) Reply {
			if d.IsPrivate() {
				return Reply{OK: true, RTT: time.Millisecond}
			}
			return Reply{OK: true, RTT: 40 * time.Millisecond}
		}}
		e.Counters = fakeCounters{ifn: func(uint32) (IfStat, error) {
			bytesIn += 1_250_000 // 10 Mbit in one second
			return IfStat{Oper: 1, InOctets: bytesIn, OutOctets: bytesIn / 10}, nil
		}}
	})
	last := got[len(got)-1]
	if last.Net.GatewayMs == nil || *last.Net.GatewayMs != 1 || last.Net.RelayMs == nil || *last.Net.RelayMs != 40 ||
		last.Net.RelayPOP != "fra" || last.Net.LossPct == nil || *last.Net.LossPct != 0 {
		t.Fatalf("%+v %v", last.Net, last.Notes)
	}
	if last.Net.RxMbps == nil || !near(*last.Net.RxMbps, 10) || !near(*last.Net.TxMbps, 1) {
		t.Errorf("throughput %v %v", last.Net.RxMbps, last.Net.TxMbps)
	}
	if len(last.Notes) != 0 {
		t.Errorf("notes left: %v", last.Notes)
	}
}

func TestLiveNetBacksOffWhenNothingAnswers(t *testing.T) {
	p := &fakePinger{fn: func(netip.Addr, PingOpts, int) Reply { return Reply{} }}
	got := runLive(t, 300, func(e *sysEnv) { e.ICMP = p })
	last := got[len(got)-1]
	if last.Net.GatewayMs != nil || last.Net.RelayMs != nil || last.Net.LossPct != nil {
		t.Errorf("%+v", last.Net)
	}
	if n := last.Notes["net.relayMs"]; !strings.Contains(n, "does not answer ping") {
		t.Errorf("note = %q", n)
	}
	// 300 s: 10 probes at 1 s, 10 at 5 s, then every 30 s, for two targets.
	if p.calls > 80 {
		t.Errorf("%d pings to targets that never answer", p.calls)
	}
}

func TestLiveNetRealLoss(t *testing.T) {
	n := 0
	got := runLive(t, 400, func(e *sysEnv) {
		e.ICMP = &fakePinger{fn: func(d netip.Addr, _ PingOpts, _ int) Reply {
			if d.IsPrivate() {
				return Reply{OK: true, RTT: time.Millisecond}
			}
			n++
			return Reply{OK: n%10 != 0, RTT: 40 * time.Millisecond}
		}}
	})
	if last := got[len(got)-1]; last.Net.LossPct == nil || !near(*last.Net.LossPct, 10) {
		t.Errorf("loss = %v", last.Net.LossPct)
	}
}

func TestLiveNetFirstReadingIsNoRate(t *testing.T) {
	if got := runLive(t, 1, func(*sysEnv) {}); got[0].Net.RxMbps != nil || got[0].Notes["net.rxMbps"] == "" {
		t.Error("one counter reading is not a rate")
	}
}

func TestLiveNetOffline(t *testing.T) {
	got := runLive(t, 3, func(e *sysEnv) { e.Route = fakeRoute{err: errors.New("no route")} })
	last := got[len(got)-1]
	if last.Net.GatewayMs != nil || last.Notes["net.gatewayMs"] == "" || last.Notes["net.relayMs"] == "" || last.Notes["net.rxMbps"] == "" || last.Notes["net.txMbps"] == "" {
		t.Errorf("%+v %v", last.Net, last.Notes)
	}
}

func TestNearestPOP(t *testing.T) {
	cfg := fixtureCfg(t)
	fra := cfg.Pops["fra"].RelayAddrs()[0]
	p := &fakePinger{fn: func(d netip.Addr, _ PingOpts, _ int) Reply {
		if d == fra {
			return Reply{OK: true, RTT: 9 * time.Millisecond}
		}
		return Reply{OK: true, RTT: 50 * time.Millisecond}
	}}
	clk := newClock()
	withSys(t, func(e *sysEnv) {
		clk.install(e)
		e.ICMP = p
		e.HTTP = &fakeHTTP{bodies: map[string]string{"https://api.steampowered.com/": string(fixture(t))}}
	})
	tc := testCtx(t, false)
	got, err := nearestPOP(tc.Ctx)
	if err != nil || got.POP != "fra" || got.Addr != fra {
		t.Fatalf("%+v %v", got, err)
	}
	// The second call reuses the choice.
	before := p.calls
	if again, err := nearestPOP(tc.Ctx); err != nil || again != got || p.calls != before {
		t.Errorf("scanned again: %+v %v", again, err)
	}
	// Another network needs another scan.
	sys.Route = fakeRoute{r: Route{IfIndex: 9, NextHop: netip.MustParseAddr("10.0.0.1")}}
	if _, ok := rememberedPOP(tc.Ctx); ok {
		t.Error("the choice of another network was reused")
	}
	// The configured location wins.
	tc.Cfg.PreferredPOPs = []string{"ams"}
	if pref, err := nearestPOP(tc.Ctx); err != nil || pref.POP != "ams" {
		t.Errorf("%+v %v", pref, err)
	}
	// Nothing answers: an error, not a random location.
	tc.Cfg.PreferredPOPs = nil
	sys.ICMP = &fakePinger{fn: func(netip.Addr, PingOpts, int) Reply { return Reply{} }}
	if _, err := nearestPOP(tc.Ctx); !errors.Is(err, errNoRelayAnswer) {
		t.Errorf("err = %v", err)
	}
}
