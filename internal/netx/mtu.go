package netx

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// Path MTU: the largest packet that reaches a target in one piece. Ported from
// engine/modules/Network/Diagnostics.ps1. It is measured with pings that
// routers may not split.

const (
	ipICMPHeader = 28 // IPv4 header 20 + ICMP header 8
	fullMTU      = 1500
	floorMTU     = 1000 // when this does not pass, ping is blocked or lossy
	// Valve's network library sends at most 1300 bytes, plus 28 for the IP and
	// UDP headers. Larger packets never occur in a match.
	gameMTU      = 1328
	udpSizeTries = 8
	srcGNS       = "https://github.com/ValveSoftware/GameNetworkingSockets/blob/master/src/steamnetworkingsockets/steamnetworkingsockets_internal.h"
)

// PathMTU is the result for one target.
type PathMTU struct {
	Target
	// Bytes is the largest whole IP packet; null when it could not be measured.
	Bytes *int `json:"bytes"`
	// Reported: a router or this PC named the limit. If not, larger packets
	// disappear without a message.
	Reported bool `json:"reported"`
	// UDPPassed: a UDP packet of 1328 bytes got an answer where large pings did
	// not. Tried only then, and only at DNS servers.
	UDPPassed  bool   `json:"udp1328Passed,omitempty"`
	EnoughGame *bool  `json:"enoughForCS2"` // null = not known
	Pings      int    `json:"pings"`
	Note       string `json:"note"`
}

// MTUResult is the result of `network mtu`.
type MTUResult struct {
	// InterfaceMTU is the limit Windows uses for this adapter.
	InterfaceMTU int       `json:"interfaceMtu,omitempty"`
	Paths        []PathMTU `json:"paths"`
	Status       string    `json:"status"` // ok | warning | unknown
	Summary      string    `json:"summary"`
	PingBlocked  string    `json:"pingBlocked,omitempty"`
	Sources      []string  `json:"sources"`
}

func (r MTUResult) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, p := range r.Paths {
		b := ""
		if p.Bytes != nil {
			b = strconv.Itoa(*p.Bytes)
		}
		rows = append(rows, []string{p.Label, p.Addr.String(), b, strconv.FormatBool(p.Reported), strconv.Itoa(p.Pings), p.Note})
	}
	return []string{"target", "addr", "path_mtu_bytes", "limit_reported", "pings", "note"}, rows
}

// LiveMTU is one tested packet size.
type LiveMTU struct {
	Type   string `json:"type"` // "mtu"
	Target string `json:"target"`
	Bytes  int    `json:"bytes"`
	Passed bool   `json:"passed"`
}

// findPathMTU looks for the largest packet that passes.
func findPathMTU(ctx context.Context, dst netip.Addr, tested func(bytes int, passed bool)) (bytes, pings int, reported bool) {
	passes := func(size int) bool {
		// Two tries, so that one lost packet is not taken for a limit.
		for range 2 {
			if ctx.Err() != nil {
				return false
			}
			pings++
			rep := sys.ICMP.Ping(ctx, dst, PingOpts{Timeout: time.Second, Size: size - ipICMPHeader, DontFragment: true})
			if rep.OK {
				tested(size, true)
				return true
			}
			if rep.Status == ipPacketTooBig {
				reported = true
				break
			}
		}
		tested(size, false)
		return false
	}
	if passes(fullMTU) {
		return fullMTU, pings, false
	}
	if !passes(floorMTU) {
		return 0, pings, false
	}
	low, high := floorMTU, fullMTU // low passes, high does not
	for high-low > 1 && ctx.Err() == nil {
		if mid := (low + high) / 2; passes(mid) {
			low = mid
		} else {
			high = mid
		}
	}
	return low, pings, reported
}

func runMTU(c *cli.Ctx, args []string) error {
	fs := c.Flags("network mtu", "Read-only: the largest packet that reaches a target without being split (path MTU).\n"+
		"At most about 25 pings per target. CS2 needs 1328 bytes; ordinary lines carry 1500, PPPoE 1492, VPNs less.")
	targets := fs.String("targets", "cloudflare", "comma list: cloudflare, google, quad9, IPv4 or host")
	pops := fs.String("pops", "", "comma list of relay locations, e.g. fra (default: preferredPops of the config, else the nearest)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	ts, err := monitorTargets(c, *targets, *pops)
	if err != nil {
		return err
	}
	res := MTUResult{Sources: []string{srcGNS}}
	if rt, err := defaultRoute(); err == nil {
		if s, err := sys.Counters.Interface(rt.IfIndex); err == nil {
			res.InterfaceMTU = s.MTU
		}
	}
	sp := c.UI.Spin("looking for the largest packet")
	for _, t := range ts {
		b, n, rep := findPathMTU(c, t.Addr, func(size int, ok bool) {
			c.UI.Live(LiveMTU{Type: "mtu", Target: t.Label, Bytes: size, Passed: ok})
		})
		if c.Err() != nil {
			sp.Stop()
			return cli.ErrCancelled
		}
		udp := false
		if b < gameMTU && !rep && isResolver(t.Addr) {
			// Public resolvers leave many large queries unanswered, so one
			// answer counts and silence means nothing.
			for i := 0; i < udpSizeTries && !udp && c.Err() == nil; i++ {
				udp = sys.UDPFits(c, t.Addr, gameMTU) == nil
			}
		}
		res.Paths = append(res.Paths, describeMTU(t, b, n, rep, udp))
	}
	sp.Stop()
	res.judge(c)
	return c.Emit(res, func() { renderMTU(c, res) })
}

// isResolver reports a public DNS server this tool knows.
func isResolver(a netip.Addr) bool {
	for _, p := range providers {
		for _, s := range p.V4 {
			if s == a.String() {
				return true
			}
		}
	}
	return false
}

func describeMTU(t Target, bytes, pings int, reported, udp bool) PathMTU {
	p := PathMTU{Target: t, Pings: pings, Reported: reported, UDPPassed: udp}
	if t.Kind == "pop" {
		p.Label = t.Label + " (" + t.Note + ")"
	}
	if udp {
		yes := true
		p.EnoughGame, p.Note = &yes, "large pings are filtered on the way, but a UDP packet of 1328 bytes, the largest CS2 uses, got an answer"
		return p
	}
	if bytes == 0 {
		p.Note = "not known: even 1000-byte pings get no answer. Ping, or large pings, may be blocked on the way"
		return p
	}
	enough := bytes >= gameMTU
	p.Bytes = &bytes
	switch {
	case bytes >= fullMTU:
		p.EnoughGame, p.Note = &enough, "full size: nothing on the way limits packets"
	case enough:
		p.EnoughGame, p.Note = &enough, "below 1500, as usual with PPPoE, a VPN or a mobile line. Enough for CS2; TCP adapts by itself"
	case reported:
		p.EnoughGame, p.Note = &enough, "too small for the largest CS2 packets (1328 bytes), they are split on the way. A VPN or a wrong MTU in the router is the usual cause"
	default:
		// Large pings can be filtered while UDP of the same size passes.
		p.Note = "larger pings disappear without a message. Either only pings are filtered, or a device on the way drops large packets silently"
	}
	return p
}

func (r *MTUResult) judge(ctx context.Context) {
	r.Status, r.Summary = "ok", "packets of the size CS2 uses pass in one piece"
	answered, udp := false, ""
	unsure := ""
	for _, p := range r.Paths {
		answered = answered || p.Bytes != nil || p.UDPPassed
		switch {
		case p.EnoughGame != nil && !*p.EnoughGame:
			r.Status, r.Summary = "warning", p.Label+": "+p.Note
			return
		case p.UDPPassed:
			udp = p.Label + ": " + p.Note
		case p.EnoughGame == nil && unsure == "":
			unsure = p.Label + ": " + p.Note
		}
	}
	switch {
	case udp != "":
		// The same filter explains the other targets.
		r.Summary = udp
	case unsure != "":
		r.Status, r.Summary = "unknown", unsure
	}
	if !answered {
		r.PingBlocked = explainSilence(ctx)
		r.Status, r.Summary = "unknown", r.PingBlocked
	}
}

func renderMTU(c *cli.Ctx, r MTUResult) {
	c.UI.Header("Path MTU")
	var rows [][]string
	for _, p := range r.Paths {
		b := "not known"
		if p.Bytes != nil {
			b = strconv.Itoa(*p.Bytes)
		}
		rows = append(rows, []string{p.Label, b, p.Note})
	}
	c.UI.Table([]string{"TARGET", "BYTES", "MEANING"}, rows)
	if r.InterfaceMTU > 0 {
		c.UI.KV([][2]string{{"MTU of the adapter", fmt.Sprint(r.InterfaceMTU)}})
	}
	if r.Status == "ok" {
		c.UI.OK("%s", r.Summary)
	} else {
		c.UI.Warn("%s", r.Summary)
	}
}
