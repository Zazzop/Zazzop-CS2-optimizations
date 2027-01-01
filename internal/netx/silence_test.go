package netx

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
)

func blockedInternet(e *sysEnv) {
	e.ICMP = &fakePinger{fn: func(d netip.Addr, o PingOpts, _ int) Reply {
		if d.IsPrivate() {
			return Reply{OK: true, From: d, RTT: time.Millisecond}
		}
		if o.TTL == 1 {
			return Reply{TTLExpired: true, From: netip.MustParseAddr("192.168.1.1"), RTT: time.Millisecond}
		}
		return Reply{Err: "timed out"}
	}}
}

func TestBlockedPingIsExplainedEverywhere(t *testing.T) {
	const want = "blocked on this network"
	withSys(t, blockedInternet)
	tc := testCtx(t, false)
	tc.SetJSON(true)
	if err := runPing(tc.Ctx, []string{"--count", "2", "--best", "0", "--no-dns"}); err != nil || !strings.Contains(tc.Stdout.String(), want) {
		t.Errorf("ping: %v %s", err, tc.Stdout)
	}
	tc.Stdout.Reset()
	if err := runRoute(tc.Ctx, []string{"1.1.1.1", "--max-hops", "3"}); err != nil || !strings.Contains(tc.Stdout.String(), want) {
		t.Errorf("route: %v %s", err, tc.Stdout)
	}
	fs, err := checkLatency(tc.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fs {
		if f.Severity == advice.Warning || strings.HasSuffix(f.ID, "cloudflare") && !strings.Contains(f.Detail, want) {
			t.Errorf("a blocked ping is not a bad connection: %+v", f)
		}
	}
}

func TestOneLostProbeIsNoWarning(t *testing.T) {
	withSys(t, func(e *sysEnv) {
		e.ICMP = &fakePinger{fn: func(d netip.Addr, _ PingOpts, n int) Reply {
			return Reply{OK: n != 11, From: d, RTT: 5 * time.Millisecond}
		}}
	})
	fs, err := checkLatency(testCtx(t, false).Ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fs {
		if f.Severity == advice.Warning {
			t.Errorf("%+v", f)
		}
	}
}
