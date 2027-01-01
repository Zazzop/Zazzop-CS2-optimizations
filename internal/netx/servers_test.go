package netx

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

func TestEveryKnownPOPHasARegion(t *testing.T) {
	cfg := fixtureCfg(t)
	for k, p := range cfg.Pops {
		country, region := placeOf(p.Desc)
		if country == "" || region == "" {
			t.Errorf("%s %q has no region", k, p.Desc)
		}
		lat, lon, ok := position(p)
		if b := regionBox[region]; !ok || lat < b[0] || lat > b[1] || lon < b[2] || lon > b[3] {
			t.Errorf("%s: %v %v %v is not in %s", k, lat, lon, ok, region)
		}
	}
	for desc, want := range map[string]string{
		"Atlanta (Georgia)": regionNA, "Hong Kong": regionAsia, "Datapacket Fujairah (UAE)": regionME, "Atlantis (Nowhere)": "", "": "",
	} {
		if _, got := placeOf(desc); got != want {
			t.Errorf("%q: %q, want %q", desc, got, want)
		}
	}
}

func TestSwappedCoordinates(t *testing.T) {
	lat, lon, ok := position(SDRPop{Desc: "Datapacket Frankfurt (Germany)", Geo: []float64{50.11, 8.68}})
	if !ok || lat != 50.11 || lon != 8.68 {
		t.Errorf("%v %v %v", lat, lon, ok)
	}
	if _, _, ok := position(SDRPop{Desc: "Frankfurt (Germany)", Geo: []float64{170, -80}}); ok {
		t.Error("an impossible position was accepted")
	}
}

func TestServersChangedSince(t *testing.T) {
	cfg := fixtureCfg(t)
	slow := map[netip.Addr]time.Duration{}
	clk := newClock()
	withSys(t, func(e *sysEnv) {
		clk.install(e)
		e.HTTP = &fakeHTTP{bodies: map[string]string{"https://api.steampowered.com/": string(fixture(t))}}
		e.ICMP = &fakePinger{fn: func(d netip.Addr, _ PingOpts, _ int) Reply {
			return Reply{OK: true, RTT: 40*time.Millisecond + slow[d]}
		}}
	})
	tc := testCtx(t, false)
	tc.SetJSON(true)
	live := 0
	tc.UI.Sink = func(e core.Event) {
		if s, ok := e.Data.(LiveServer); ok && s.Server.Stats != nil && s.Done <= s.Total {
			live++
		}
	}
	run := func() ServersResult {
		t.Helper()
		tc.Stdout.Reset()
		if err := runServers(tc.Ctx, []string{"--count", "3", "--geo=false"}); err != nil {
			t.Fatal(err)
		}
		var r ServersResult
		if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := run()
	if first.ChangedSince != nil || first.HistoryID == "" || live != len(first.Rows) {
		t.Fatalf("first run: %+v, %d live", first.ChangedSince, live)
	}
	for _, a := range cfg.Pops["fra"].RelayAddrs() {
		slow[a] = 20 * time.Millisecond
	}
	for _, a := range cfg.Pops["ams"].RelayAddrs() {
		slow[a] = 2 * time.Millisecond // noise
	}
	second := run()
	ch := second.ChangedSince
	if ch == nil || ch.HistoryID != first.HistoryID || ch.Slower != 1 || ch.Faster != 0 {
		t.Fatalf("%+v", ch)
	}
	for _, r := range second.Rows {
		if (r.Code == "fra") != r.Changed || r.PreviousMs == nil {
			t.Errorf("%s: changed=%v previous=%v", r.Code, r.Changed, r.PreviousMs)
		}
	}
	if last := second.Rows[len(second.Rows)-1]; last.Code != "fra" {
		t.Errorf("not sorted by latency: %s is last", last.Code)
	}
	// Another network is another line: no comparison.
	sys.Route = fakeRoute{r: Route{IfIndex: 9, NextHop: netip.MustParseAddr("10.0.0.1")}}
	if r := run(); r.ChangedSince != nil {
		t.Error("compared with a run on another network")
	}
	// Blocked ping says so and is not saved.
	sys.ICMP = &fakePinger{fn: func(netip.Addr, PingOpts, int) Reply { return Reply{} }}
	if r := run(); r.HistoryID != "" || !strings.Contains(r.PingBlocked, "blocked on this network") {
		t.Errorf("%q %q", r.HistoryID, r.PingBlocked)
	}
}
