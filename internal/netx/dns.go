package netx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

const dnsNote = "DNS only resolves names (Steam login, store, APIs, CDN) before a connection is made. CS2 match traffic goes to " +
	"Valve relay IP addresses from the SDR config, so changing DNS does NOT change in-match ping, jitter or loss."

// Provider is a public resolver.
type Provider struct {
	Key  string   `json:"key"`
	Name string   `json:"name"`
	V4   []string `json:"ipv4"`
	V6   []string `json:"ipv6"`
	Src  string   `json:"source"`
}

// providers (docs/research/network.md §5.1).
var providers = []Provider{
	{"cloudflare", "Cloudflare", []string{"1.1.1.1", "1.0.0.1"}, []string{"2606:4700:4700::1111", "2606:4700:4700::1001"}, "https://developers.cloudflare.com/1.1.1.1/ip-addresses/"},
	{"google", "Google", []string{"8.8.8.8", "8.8.4.4"}, []string{"2001:4860:4860::8888", "2001:4860:4860::8844"}, "https://developers.google.com/speed/public-dns/docs/using"},
	{"quad9", "Quad9", []string{"9.9.9.9", "149.112.112.112"}, []string{"2620:fe::fe", "2620:fe::9"}, "https://www.quad9.net/service/service-addresses-and-features"},
}

func providerByKey(k string) (Provider, bool) {
	for _, p := range providers {
		if strings.EqualFold(p.Key, k) {
			return p, true
		}
	}
	return Provider{}, false
}

var popularNames = []string{"api.steampowered.com", "steamcommunity.com", "store.steampowered.com", "www.faceit.com"}

// DNSRow is the benchmark of one resolver address.
type DNSRow struct {
	Provider   string  `json:"provider"`
	Server     string  `json:"server"`
	Cached     Stats   `json:"cached"`   // popular names (likely in the resolver cache)
	Uncached   Stats   `json:"uncached"` // random sub-domain (forces recursion)
	SuccessPct float64 `json:"successPct"`
	Errors     int     `json:"errors"`
}

// DNSTestResult is the result of `network dns test`.
type DNSTestResult struct {
	Adapter string   `json:"adapter,omitempty"`
	Current []string `json:"currentServers"`
	Rows    []DNSRow `json:"resolvers"`
	Best    string   `json:"fastest,omitempty"`
	// Recommended is a provider key, only when it is clearly better than the
	// current server.
	Recommended string `json:"recommended,omitempty"`
	Advice      string `json:"advice"`
	Note        string `json:"note"`
}

func (r DNSTestResult) CSV() ([]string, [][]string) {
	h := []string{"provider", "server", "cached_p50_ms", "cached_p95_ms", "uncached_p50_ms", "uncached_p95_ms", "success_pct", "errors"}
	var rows [][]string
	for _, x := range r.Rows {
		a, b := x.Cached.jsonSafe(), x.Uncached.jsonSafe()
		rows = append(rows, []string{x.Provider, x.Server, f2(a.P50), f2(a.P95), f2(b.P50), f2(b.P95), f2(x.SuccessPct), strconv.Itoa(x.Errors)})
	}
	return h, rows
}

// dnsServerEntry is Get-DnsClientServerAddress output.
type dnsServerEntry struct {
	IfIndex int    `json:"InterfaceIndex"`
	Family  int    `json:"Family"`  // 2 = IPv4, 23 = IPv6
	Joined  string `json:"Servers"` // comma-joined: PS 5.1 mangles arrays in calculated properties
}

// Servers returns the server list.
func (e dnsServerEntry) Servers() []string { return splitList(e.Joined) }

func psDNS(ifIndex uint32) string {
	return fmt.Sprintf("Get-DnsClientServerAddress -InterfaceIndex %d | Select-Object InterfaceIndex,@{n='Family';e={[int]$_.AddressFamily}},@{n='Servers';e={$_.ServerAddresses -join ','}}", ifIndex)
}

func effectiveDNS(c *cli.Ctx, ifIndex uint32) ([]dnsServerEntry, error) {
	var out []dnsServerEntry
	if err := core.PowerShellJSON(c, c.Run, psDNS(ifIndex), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func effectiveV4(entries []dnsServerEntry) []string {
	for _, e := range entries {
		if e.Family == 2 {
			return e.Servers()
		}
	}
	return nil
}

type dnsJob struct {
	provider string
	server   netip.Addr
}

func runDNSTest(c *cli.Ctx, args []string) error {
	fs := c.Flags("network dns test", "Sends raw DNS queries (UDP 53) directly to each resolver: popular Steam/FACEIT names\n"+
		"(cached) and a random sub-domain (cache-busting). "+dnsNote)
	rounds := fs.Int("rounds", 5, "query rounds per resolver")
	timeout := fs.Duration("timeout", 2*time.Second, "per-query timeout")
	only := fs.String("providers", "current,cloudflare,google,quad9", "comma list of: current, cloudflare, google, quad9")
	adapter := fs.Int("adapter", 0, "ifIndex whose current DNS servers are tested (default: default-route adapter)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *rounds < 1 || *rounds > 50 {
		return fmt.Errorf("%w: --rounds must be 1..50", cli.ErrUsage)
	}
	res := DNSTestResult{Note: dnsNote}
	var jobs []dnsJob
	for _, k := range splitList(*only) {
		if strings.EqualFold(k, "current") {
			idx := uint32(*adapter)
			if idx == 0 {
				if rt, err := defaultRoute(); err == nil {
					idx = rt.IfIndex
				}
			}
			if idx == 0 {
				c.UI.Warn("cannot determine the default adapter; skipping current DNS servers")
				continue
			}
			entries, err := effectiveDNS(c, idx)
			if err != nil {
				c.UI.Warn("cannot read current DNS servers: %v", err)
				continue
			}
			res.Adapter = strconv.Itoa(int(idx))
			for _, s := range effectiveV4(entries) {
				if a, err := netip.ParseAddr(s); err == nil && a.Is4() {
					res.Current = append(res.Current, s)
					jobs = append(jobs, dnsJob{"current", a})
				}
			}
			continue
		}
		p, ok := providerByKey(k)
		if !ok {
			return fmt.Errorf("%w: unknown provider %q", cli.ErrUsage, k)
		}
		for _, s := range p.V4 {
			jobs = append(jobs, dnsJob{p.Key, netip.MustParseAddr(s)})
		}
	}
	if len(jobs) == 0 {
		return fmt.Errorf("%w: no resolvers to test", cli.ErrUsage)
	}
	sp := c.UI.Spin(fmt.Sprintf("querying %d resolvers × %d rounds", len(jobs), *rounds))
	res.Rows = benchmarkDNS(c, jobs, *rounds, *timeout)
	sp.Stop()
	if len(res.Rows) > 0 && res.Rows[0].SuccessPct >= 80 && res.Rows[0].Cached.Valid() {
		res.Best = res.Rows[0].Provider + " " + res.Rows[0].Server
	}
	res.Recommended, res.Advice = dnsAdvice(res.Rows)
	return c.Emit(res, func() {
		c.UI.Header("DNS resolver benchmark (raw UDP queries, no OS cache)")
		if len(res.Current) > 0 {
			c.UI.KV([][2]string{{"Current servers (ifIndex " + res.Adapter + ")", strings.Join(res.Current, ", ")}})
		}
		var rows [][]string
		for _, r := range res.Rows {
			rows = append(rows, []string{r.Provider, r.Server, fmtMS(r.Cached.P50), fmtMS(r.Cached.P95), fmtMS(r.Uncached.P50), fmtMS(r.Uncached.P95), fmt.Sprintf("%.0f%%", r.SuccessPct)})
		}
		c.UI.Table([]string{"PROVIDER", "SERVER", "CACHED P50", "CACHED P95", "UNCACHED P50", "UNCACHED P95", "SUCCESS"}, rows)
		c.UI.Info("%s", res.Advice)
		c.UI.Info("%s", dnsNote)
	})
}

// Another server is recommended only when it is better by both gains, or when
// the current one fails more often than maxDNSFailPct.
const (
	minDNSGainMs  = 10
	minDNSGainPct = 30
	maxDNSFailPct = 5
)

// dnsAdvice compares the current server with the best other one. rows are
// sorted, the best first. Windows asks the first current server; the others
// are only for failures, so the best current one is compared.
func dnsAdvice(rows []DNSRow) (recommended, text string) {
	var cur, best *DNSRow
	good := func(r *DNSRow) bool { return r.Cached.Valid() && 100-r.SuccessPct <= maxDNSFailPct }
	for i := range rows {
		r := &rows[i]
		if r.Provider == "current" {
			if cur == nil {
				cur = r
			}
		} else if best == nil && good(r) {
			best = r
		}
	}
	switch {
	case cur == nil:
		return "", "the current DNS server was not tested, so there is nothing to compare with"
	case best == nil:
		return "", "keep the current DNS server: no other one answered reliably"
	case !good(cur):
		return best.Provider, fmt.Sprintf("the current server %s failed %.0f %% of the queries; %s answered in %s ms. If this repeats: cs2opt network dns set --provider %s",
			cur.Server, 100-cur.SuccessPct, best.Provider, fmtMS(best.Cached.P50), best.Provider)
	}
	gain := cur.Cached.P50 - best.Cached.P50
	if gain >= minDNSGainMs && gain >= cur.Cached.P50*minDNSGainPct/100 {
		return best.Provider, fmt.Sprintf("%s is clearly faster here: %s ms instead of %s ms. Names are found faster, the ping in a match stays the same. Change with: cs2opt network dns set --provider %s",
			best.Provider, fmtMS(best.Cached.P50), fmtMS(cur.Cached.P50), best.Provider)
	}
	verdict := "is not clearly faster"
	if gain <= 0 {
		verdict = "is not faster"
	}
	return "", fmt.Sprintf("keep the current DNS server (%s ms). The best other one, %s, %s (%s ms)", fmtMS(cur.Cached.P50), best.Provider, verdict, fmtMS(best.Cached.P50))
}

// benchmarkDNS queries every server concurrently (each server sequentially).
func benchmarkDNS(ctx context.Context, jobs []dnsJob, rounds int, timeout time.Duration) []DNSRow {
	rows := make([]DNSRow, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var cached, uncached []Sample
			errs, total := 0, 0
			for r := 0; r < rounds && ctx.Err() == nil; r++ {
				names := append(append([]string(nil), popularNames...), randomLabel()+".example.com")
				for k, n := range names {
					a, err := sys.DNS.Query(ctx, j.server, n, timeout)
					total++
					ok := err == nil && (a.RCode == 0 || a.RCode == 3)
					if !ok {
						errs++
					}
					s := Sample{Seq: r, OK: ok}
					if ok {
						s.RTT = ms(a.RTT)
					}
					if k == len(names)-1 {
						uncached = append(uncached, s)
					} else {
						cached = append(cached, s)
					}
				}
			}
			row := DNSRow{Provider: j.provider, Server: j.server.String(), Cached: ComputeStats(cached), Uncached: ComputeStats(uncached), Errors: errs}
			if total > 0 {
				row.SuccessPct = 100 * float64(total-errs) / float64(total)
			}
			rows[i] = row
		}()
	}
	wg.Wait()
	sort.SliceStable(rows, func(a, b int) bool {
		ra, rb := rows[a], rows[b]
		okA, okB := ra.SuccessPct >= 80 && ra.Cached.Valid(), rb.SuccessPct >= 80 && rb.Cached.Valid()
		if okA != okB {
			return okA
		}
		pa, pb := ra.Cached.P50, rb.Cached.P50
		if math.IsNaN(pa) {
			pa = math.Inf(1)
		}
		if math.IsNaN(pb) {
			pb = math.Inf(1)
		}
		return pa < pb
	})
	return rows
}

// ---------------------------------------------------------------- dns set

const kindDNS = "netx-dns"

// DNSState is the journaled DNS configuration of one adapter and family.
// Static empty = servers come from DHCP/RA ("automatic").
type DNSState struct {
	IfIndex uint32   `json:"ifIndex"`
	GUID    string   `json:"guid"`
	Family  string   `json:"family"` // ipv4 | ipv6
	Static  []string `json:"static"`
}

func (s DNSState) String() string {
	if len(s.Static) == 0 {
		return "automatic (DHCP)"
	}
	return "static " + strings.Join(s.Static, ", ")
}

func (s DNSState) validate() error {
	if s.IfIndex == 0 || !reGUID.MatchString(s.GUID) {
		return fmt.Errorf("invalid adapter in DNS change")
	}
	if s.Family != "ipv4" && s.Family != "ipv6" {
		return fmt.Errorf("invalid address family %q", s.Family)
	}
	if len(s.Static) > 8 {
		return fmt.Errorf("too many DNS servers")
	}
	for _, v := range s.Static {
		a, err := netip.ParseAddr(v)
		if err != nil || (s.Family == "ipv4") != a.Is4() {
			return fmt.Errorf("invalid %s DNS server %q", s.Family, v)
		}
	}
	return nil
}

func dnsRegPath(family, guid string) string {
	svc := "Tcpip"
	if family == "ipv6" {
		svc = "Tcpip6"
	}
	return `SYSTEM\CurrentControlSet\Services\` + svc + `\Parameters\Interfaces\` + guid
}

// readStaticDNS reads the statically configured servers (empty = DHCP).
func readStaticDNS(reg core.Registry, family, guid string) ([]string, error) {
	v, err := reg.Get("HKLM", dnsRegPath(family, guid), "NameServer")
	if err != nil {
		return nil, err
	}
	if !v.Exists {
		return nil, nil
	}
	// Windows sometimes pads the value with NUL characters.
	return splitList(strings.ReplaceAll(v.Str, "\x00", " ")), nil
}

// privateDNS lists the servers in use that sit in a private network, are not
// the router, and are missing in want. Names only they know would be lost.
func privateDNS(inUse, want []string) []string {
	gw := ""
	if rt, err := defaultRoute(); err == nil {
		gw = rt.NextHop.String()
	}
	var out []string
	for _, s := range inUse {
		if a, err := netip.ParseAddr(s); err == nil && a.IsPrivate() && s != gw && !slices.Contains(want, s) {
			out = append(out, s)
		}
	}
	return out
}

// customDNS sorts addresses typed by the user into the two families.
func customDNS(list string) (v4, v6 []string, err error) {
	for _, s := range splitList(list) {
		a, err := netip.ParseAddr(s)
		if err != nil || a.Zone() != "" || a.Is4In6() || a.IsUnspecified() || a.IsMulticast() || a == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
			return nil, nil, fmt.Errorf("%w: %q is not the address of a DNS server", cli.ErrUsage, s)
		}
		if a.Is4() {
			v4 = append(v4, a.String())
		} else {
			v6 = append(v6, a.String())
		}
	}
	if len(v4) == 0 || len(v4) > 4 || len(v6) > 4 {
		return nil, nil, fmt.Errorf("%w: --servers needs one to four IPv4 addresses, and at most four IPv6 addresses", cli.ErrUsage)
	}
	return v4, v6, nil
}

// applyDNS configures one family via netsh with the interface index (no
// localized names, no output parsing; the exit code decides).
func applyDNS(ctx context.Context, run core.Runner, s DNSState) error {
	if err := s.validate(); err != nil {
		return err
	}
	ctx = core.WithTimeout(ctx, core.TimeoutChange)
	idx := "name=" + strconv.Itoa(int(s.IfIndex))
	if len(s.Static) == 0 {
		_, err := run.Run(ctx, "netsh.exe", "interface", s.Family, "set", "dnsservers", idx, "source=dhcp")
		return err
	}
	if _, err := run.Run(ctx, "netsh.exe", "interface", s.Family, "set", "dnsservers", idx, "source=static",
		"address="+s.Static[0], "register=primary", "validate=no"); err != nil {
		return err
	}
	for i, a := range s.Static[1:] {
		if _, err := run.Run(ctx, "netsh.exe", "interface", s.Family, "add", "dnsservers", idx,
			"address="+a, "index="+strconv.Itoa(i+2), "validate=no"); err != nil {
			return err
		}
	}
	return nil
}

type dnsHandler struct{}

func (dnsHandler) Validate(e *journal.Entry) error {
	var b, a DNSState
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return err
	}
	if err := json.Unmarshal(e.After, &a); err != nil {
		return err
	}
	if err := b.validate(); err != nil {
		return err
	}
	return a.validate()
}

// Current implements journal.Inspector. The adapter is found by its GUID:
// the interface index may change when an adapter is re-enabled.
func (dnsHandler) Current(_ context.Context, env journal.Env, e *journal.Entry) (any, error) {
	var a DNSState
	if err := json.Unmarshal(e.After, &a); err != nil {
		return nil, err
	}
	if err := a.validate(); err != nil {
		return nil, err
	}
	cur, err := readStaticDNS(env.Reg, a.Family, a.GUID)
	if err != nil {
		return nil, err
	}
	a.Static = cur
	return a, nil
}

func (dnsHandler) Revert(ctx context.Context, env journal.Env, e *journal.Entry) error {
	var b DNSState
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return err
	}
	return applyDNS(ctx, env.Run, b)
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}

func runDNSSet(c *cli.Ctx, args []string) error {
	fs := c.Flags("network dns set", "Sets the DNS servers of one physical adapter (default: the default-route adapter).\n"+
		"The previous static list (or DHCP) is journaled; undo with 'cs2opt rollback'. "+dnsNote)
	provider := fs.String("provider", "", "cloudflare | google | quad9 | auto (DHCP)")
	servers := fs.String("servers", "", "your own DNS servers instead of --provider, comma list of addresses")
	adapter := fs.Int("adapter", 0, "ifIndex of the adapter (see 'cs2opt network analyze')")
	ipv6 := fs.Bool("ipv6", false, "also set the provider's IPv6 resolvers")
	noVerify := fs.Bool("no-verify", false, noVerifyHelp)
	measure := fs.Bool("measure", true, measureHelp)
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	var want4, want6 []string
	auto := false
	switch p, ok := providerByKey(*provider); {
	case *servers != "" && *provider != "":
		return fmt.Errorf("%w: give either --provider or --servers", cli.ErrUsage)
	case *servers != "":
		var err error
		if want4, want6, err = customDNS(*servers); err != nil {
			return err
		}
		*ipv6 = *ipv6 || len(want6) > 0
	case strings.EqualFold(*provider, "auto") || strings.EqualFold(*provider, "dhcp"):
		auto = true
	case ok:
		want4, want6 = p.V4, p.V6
	default:
		return fmt.Errorf("%w: --provider must be cloudflare, google, quad9 or auto", cli.ErrUsage)
	}
	if !auto && sys.DomainJoined() {
		return errors.New("this PC belongs to a domain, which needs its own DNS servers: not changed")
	}
	a, _, err := selectAdapter(c, *adapter, false)
	if err != nil {
		return err
	}
	if v, err := c.Reg.Get("HKLM", dnsRegPath("ipv4", a.GUID), "ProfileNameServer"); err == nil && v.Str != "" {
		return errors.New("DNS servers are set for this one network in Windows settings, and they win over the servers of the adapter. Change them there (Network & internet, properties of the network)")
	}
	plan, states, err := buildDNSPlan(c.Reg, a, want4, want6, *ipv6)
	if err != nil {
		return err
	}
	if eff, err := effectiveDNS(c, a.IfIndex); err == nil {
		if v := effectiveV4(eff); len(v) > 0 && len(plan.Changes) > 0 {
			plan.Changes[0].Note = "currently in use: " + strings.Join(v, ", ")
			if own := privateDNS(v, want4); len(own) > 0 {
				plan.Warning = strings.Join(own, ", ") + " will no longer be asked. This is a server of a private network, not your router: names of a company, VPN or home server may stop working without it. " + plan.Warning
			}
		}
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	var effect *effectMeter
	if *measure && !*noVerify {
		effect = newEffectMeter(c)
		effect.dns = dnsLookups(c, a.IfIndex)
	}
	rep, err := applyChange(c, ss, changeSpec{
		Name: "DNS servers of " + a.Name, Count: len(states), Effect: effect,
		Apply: func() error {
			for _, st := range states {
				before, after := st[0], st[1]
				target := fmt.Sprintf("DNS %s ifIndex %d (%s)", after.Family, after.IfIndex, a.Name)
				if err := ss.Do(c, kindDNS, target, before, after, func() error { return applyDNS(c, c.Run, after) }); err != nil {
					return err
				}
			}
			_, _ = core.PowerShell(c, c.Run, "Clear-DnsClientCache")
			return nil
		},
		Values: func(context.Context) ([]string, error) { return dnsDifferences(c.Reg, states) },
		Manual: fmt.Sprintf("open the adapter's IPv4 properties (ncpa.cpl) and set DNS to automatic, or run elevated: netsh interface ipv4 set dnsservers name=%d source=dhcp", a.IfIndex),
	}, !*noVerify)
	return emitChange(c, rep, dnsNote, err)
}

// dnsDifferences reads the static servers back from the registry.
func dnsDifferences(reg core.Registry, states [][2]DNSState) ([]string, error) {
	var bad []string
	for _, st := range states {
		want := st[1]
		got, err := readStaticDNS(reg, want.Family, want.GUID)
		if err != nil {
			return nil, err
		}
		if !equalStrings(got, want.Static) {
			bad = append(bad, fmt.Sprintf("%s DNS is %s, expected %s", want.Family, DNSState{Static: got}, want))
		}
	}
	return bad, nil
}

// buildDNSPlan returns the plan and [before, after] pairs to apply.
func buildDNSPlan(reg core.Registry, a Adapter, want4, want6 []string, ipv6 bool) (cli.Plan, [][2]DNSState, error) {
	plan := cli.Plan{Title: "DNS servers for " + a.Name + " (" + a.Description + ")", Warning: dnsNote}
	var states [][2]DNSState
	fams := []string{"ipv4"}
	if ipv6 {
		fams = append(fams, "ipv6")
	}
	for _, fam := range fams {
		cur, err := readStaticDNS(reg, fam, a.GUID)
		if err != nil {
			return plan, nil, fmt.Errorf("read current %s DNS: %w", fam, err)
		}
		want := want4
		if fam == "ipv6" {
			want = want6
		}
		before := DNSState{IfIndex: a.IfIndex, GUID: a.GUID, Family: fam, Static: cur}
		after := DNSState{IfIndex: a.IfIndex, GUID: a.GUID, Family: fam, Static: want}
		if err := before.validate(); err != nil {
			return plan, nil, fmt.Errorf("current %s DNS configuration is not understood (%v); not changing it", fam, err)
		}
		if equalStrings(cur, want) {
			continue
		}
		plan.Changes = append(plan.Changes, cli.Change{Target: fmt.Sprintf("%s DNS (ifIndex %d)", fam, a.IfIndex), From: before.String(), To: after.String()})
		states = append(states, [2]DNSState{before, after})
	}
	return plan, states, nil
}
