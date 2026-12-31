package netx

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// pathPinger passes packets up to limit bytes; above it a router reports the
// limit (say) or the packet disappears.
func pathPinger(limit int, say bool, drop func(n int) bool) *fakePinger {
	return &fakePinger{fn: func(d netip.Addr, o PingOpts, n int) Reply {
		switch {
		case drop != nil && drop(n):
			return Reply{Status: ipReqTimedOut}
		case !o.DontFragment:
			return Reply{Err: "the test must forbid splitting"}
		case o.Size+ipICMPHeader <= limit:
			return Reply{OK: true, From: d, RTT: time.Millisecond}
		case say:
			return Reply{Status: ipPacketTooBig}
		}
		return Reply{Status: ipReqTimedOut}
	}}
}

func TestFindPathMTU(t *testing.T) {
	for _, tt := range []struct {
		limit    int
		say      bool
		want     int
		maxPings int
	}{
		{9000, true, 1500, 1},
		{1500, true, 1500, 1},
		{1492, true, 1492, 12},
		{1492, false, 1492, 21},
		{1280, true, 1280, 12},
		{1001, false, 1001, 21},
		{576, false, 0, 4},
	} {
		withSys(t, func(e *sysEnv) { e.ICMP = pathPinger(tt.limit, tt.say, nil) })
		got, pings, rep := findPathMTU(t.Context(), netip.MustParseAddr("1.1.1.1"), func(int, bool) {})
		if got != tt.want || pings > tt.maxPings || got > 0 && got < 1500 && rep != tt.say {
			t.Errorf("limit %d (reported %v): %d after %d pings, reported %v", tt.limit, tt.say, got, pings, rep)
		}
	}
	// One lost ping is no limit.
	withSys(t, func(e *sysEnv) { e.ICMP = pathPinger(1492, true, func(n int) bool { return n == 4 }) })
	if got, _, _ := findPathMTU(t.Context(), netip.MustParseAddr("1.1.1.1"), func(int, bool) {}); got != 1492 {
		t.Errorf("one lost ping changed the result to %d", got)
	}
}

func TestMTUFilteredPingsButUDPPasses(t *testing.T) {
	tc := monitorCtx(t, func(netip.Addr, int) Reply { return Reply{} })
	sys.ICMP = pathPinger(1024, false, nil) // a company firewall that drops large pings
	asked := 0
	sys.UDPFits = func(_ context.Context, a netip.Addr, n int) error {
		if asked++; !isResolver(a) || n != gameMTU {
			t.Errorf("UDP test of %d bytes to %s", n, a)
		}
		return nil
	}
	if err := runMTU(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	var r MTUResult
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if asked != 1 || r.Status != "ok" || !r.Paths[0].UDPPassed || r.Paths[1].EnoughGame != nil {
		t.Errorf("%d %+v", asked, r)
	}
}

func TestPaddedQuery(t *testing.T) {
	q, err := paddedQuery(7, verifyName, 1300)
	if err != nil || len(q) != 1300 {
		t.Fatalf("%d bytes, %v", len(q), err)
	}
	plain, _ := buildQuery(7, verifyName)
	opt := q[len(plain):]
	if q[11] != 1 || opt[0] != 0 || opt[2] != 41 || int(opt[9])<<8|int(opt[10]) != len(opt)-11 || opt[12] != 12 || int(opt[13])<<8|int(opt[14]) != len(opt)-15 {
		t.Errorf("header %x option %x", q[:12], opt[:15])
	}
	if _, err := paddedQuery(7, verifyName, 40); err == nil {
		t.Error("impossible size accepted")
	}
}

func TestMTUCommand(t *testing.T) {
	for name, tt := range map[string]struct {
		p      *fakePinger
		status string
		text   string
	}{
		"full":     {pathPinger(1500, true, nil), "ok", "pass in one piece"},
		"pppoe":    {pathPinger(1492, true, nil), "ok", "pass in one piece"},
		"tunnel":   {pathPinger(1280, true, nil), "warning", "too small"},
		"filtered": {pathPinger(1100, false, nil), "unknown", "filtered"},
		"blocked":  {pathPinger(0, false, nil), "unknown", "blocked on this network"},
	} {
		tc := monitorCtx(t, func(netip.Addr, int) Reply { return Reply{} })
		sys.ICMP = tt.p
		if err := runMTU(tc.Ctx, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var r MTUResult
		if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		if r.Status != tt.status || !strings.Contains(r.Summary, tt.text) || len(r.Paths) != 2 {
			t.Errorf("%s: %+v", name, r)
		}
		if tt.status == "unknown" && r.Paths[0].EnoughGame != nil {
			t.Errorf("%s: a guess was reported as a fact", name)
		}
	}
}
