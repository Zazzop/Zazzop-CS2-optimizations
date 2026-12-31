package netx

import (
	"context"
	"time"
)

// Company, school and VPN networks often drop ping. A test that then shows
// "100% loss" blames the server for a rule of the local network, so every
// command that pings says it in words instead.

const (
	silentInternetOK = "ping (ICMP) is blocked on this network: no target on the Internet answered a ping, but name resolution works. " +
		"Company, school and VPN networks often do this. The missing numbers say nothing about the CS2 servers: the game uses UDP"
	silentNoInternet = "no target on the Internet answered a ping, and name resolution does not work either: this PC is probably offline"
)

// pingBlocked explains a test in which no target outside the local network
// answered. It returns "" when at least one did, or when none was asked.
func pingBlocked(ctx context.Context, targets []Target, stats []Stats) string {
	asked := false
	for i, t := range targets {
		if t.Kind == "gateway" || stats[i].Sent == 0 {
			continue
		}
		if stats[i].Valid() {
			return ""
		}
		asked = true
	}
	if !asked {
		return ""
	}
	return explainSilence(ctx)
}

// explainSilence tells a blocked ping from a dead connection. It also runs
// after Ctrl+C, so it has its own short deadline.
func explainSilence(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if sys.Resolve(ctx, verifyName) == nil {
		return silentInternetOK
	}
	return silentNoInternet
}

func statsOf(rs []TargetResult) []Stats {
	out := make([]Stats, len(rs))
	for i, r := range rs {
		out[i] = r.Stats
	}
	return out
}
