package netx

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// netSwitch is a simulated connection that tests turn off and on.
type netSwitch struct{ gateway, internet, dns, route atomic.Bool }

func newSwitch() *netSwitch {
	n := &netSwitch{}
	n.set(true)
	return n
}

func (n *netSwitch) set(on bool) {
	n.gateway.Store(on)
	n.internet.Store(on)
	n.dns.Store(on)
	n.route.Store(on)
}

type switchRoute struct{ n *netSwitch }

func (r switchRoute) BestRoute(netip.Addr) (Route, error) {
	if !r.n.route.Load() {
		return Route{}, errors.New("no route")
	}
	return Route{IfIndex: 4, NextHop: netip.MustParseAddr("192.168.1.1")}, nil
}

func (n *netSwitch) install(e *sysEnv) {
	e.Route = switchRoute{n}
	e.ICMP = &fakePinger{fn: func(d netip.Addr, _ PingOpts, _ int) Reply {
		up := n.internet.Load()
		if d.IsPrivate() {
			up = n.gateway.Load()
		}
		if !up {
			return Reply{Err: "timed out"}
		}
		return Reply{OK: true, From: d, RTT: 5 * time.Millisecond}
	}}
	e.Resolve = func(ctx context.Context, _ string) error {
		if !n.dns.Load() {
			return errors.New("timeout")
		}
		return ctx.Err()
	}
}

func readReport(t *testing.T, tc *cli.TestCtx) ChangeReport {
	t.Helper()
	var r ChangeReport
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatalf("not one JSON document: %v\n%s", err, tc.Stdout.String())
	}
	return r
}

func dnsNow(tc *cli.TestCtx) string {
	v, _ := tc.FReg.Get("HKLM", dnsRegPath("ipv4", testGUID), "NameServer")
	return v.Str
}

func TestChangeSuccess(t *testing.T) {
	n := newSwitch()
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := dnsTestCtx(t, true, "10.0.0.53")
	tc.SetJSON(true)
	if err := runDNSSet(tc.Ctx, []string{"--provider", "google"}); err != nil {
		t.Fatal(err)
	}
	r := readReport(t, tc)
	if r.Outcome != outcomeOK || !r.ValuesRead || r.Before == nil || r.After == nil || !r.After.DNS || len(r.Rollback) != 0 {
		t.Errorf("%+v", r)
	}
	if dnsNow(tc) != "8.8.8.8,8.8.4.4" {
		t.Errorf("DNS = %s", dnsNow(tc))
	}
}

func TestChangeRegressionIsRolledBack(t *testing.T) {
	n := newSwitch()
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := dnsTestCtx(t, true, "10.0.0.53")
	tc.SetJSON(true)
	// The new resolvers do not answer (blocked by the ISP or company).
	tc.Run.(*simNet).onChange = func(int) { n.dns.Store(dnsNow(tc) == "10.0.0.53") }
	err := runDNSSet(tc.Ctx, []string{"--provider", "google"})
	if err == nil || !strings.Contains(err.Error(), "DNS resolution stopped answering") || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("err = %v", err)
	}
	r := readReport(t, tc)
	if r.Outcome != outcomeRolledBack || r.Restored == nil || !r.Restored.DNS || len(r.Rollback) != 1 || !r.Rollback[0].OK {
		t.Errorf("%+v", r)
	}
	if dnsNow(tc) != "10.0.0.53" {
		t.Errorf("DNS not restored: %s", dnsNow(tc))
	}
	if lastSession(t, tc).Pending() != 0 {
		t.Error("journal still lists the change as pending")
	}
}

func TestChangeRollbackFailure(t *testing.T) {
	n := newSwitch()
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := dnsTestCtx(t, true, "10.0.0.53")
	tc.SetJSON(true)
	sim := tc.Run.(*simNet)
	sim.onChange = func(int) {
		n.set(false)
		sim.fail["address=10.0.0.53"] = errSim // the undo is refused
	}
	err := runDNSSet(tc.Ctx, []string{"--provider", "quad9"})
	if err == nil || !strings.Contains(err.Error(), "did NOT") || !strings.Contains(err.Error(), "cs2opt rollback") || !strings.Contains(err.Error(), "ncpa.cpl") {
		t.Fatalf("err = %v", err)
	}
	r := readReport(t, tc)
	if r.Outcome != outcomeRollbackFailed || len(r.Rollback) != 1 || r.Rollback[0].OK || r.Manual == "" {
		t.Errorf("%+v", r)
	}
	if lastSession(t, tc).Pending() != 1 {
		t.Error("a failed undo must stay listed for 'cs2opt rollback'")
	}
}

func TestChangeUndoneButConnectionStillDown(t *testing.T) {
	n := newSwitch()
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := dnsTestCtx(t, true, "")
	tc.Run.(*simNet).onChange = func(int) { n.set(false) }
	err := runDNSSet(tc.Ctx, []string{"--provider", "quad9"})
	if err == nil || !strings.Contains(err.Error(), "did NOT") {
		t.Errorf("the line stayed down after the undo, this must not be reported as restored: %v", err)
	}
}

func TestChangeCancelled(t *testing.T) {
	n := newSwitch()
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := dnsTestCtx(t, true, "10.0.0.53")
	ctx, cancel := context.WithCancel(t.Context())
	tc.Context = ctx
	tc.Run.(*simNet).onChange = func(int) { cancel() } // Ctrl+C right after the change
	err := runDNSSet(tc.Ctx, []string{"--provider", "google"})
	if !errors.Is(err, cli.ErrCancelled) {
		t.Fatalf("err = %v", err)
	}
	if dnsNow(tc) != "10.0.0.53" {
		t.Errorf("an unconfirmed change must be undone, DNS = %s", dnsNow(tc))
	}
	// Cancelled before anything was applied.
	tc = dnsTestCtx(t, true, "10.0.0.53")
	sys.ICMP = &fakePinger{fn: func(d netip.Addr, _ PingOpts, _ int) Reply { return Reply{OK: true, From: d} }}
	ctx, cancel = context.WithCancel(t.Context())
	tc.Context = ctx
	sys.Resolve = func(context.Context, string) error { cancel(); return ctx.Err() }
	if err := runDNSSet(tc.Ctx, []string{"--provider", "google"}); !errors.Is(err, cli.ErrCancelled) {
		t.Fatalf("err = %v", err)
	}
	if tc.Run.(*simNet).changes != 0 {
		t.Error("changed after Ctrl+C")
	}
}

func TestChangeBrokenBeforeIsNotBlamed(t *testing.T) {
	n := newSwitch()
	n.internet.Store(false)
	n.dns.Store(false)
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := dnsTestCtx(t, true, "10.0.0.53")
	tc.SetJSON(true)
	if err := runDNSSet(tc.Ctx, []string{"--provider", "auto"}); err != nil {
		t.Fatal(err)
	}
	if r := readReport(t, tc); r.Outcome != outcomeBrokenBefore || !strings.Contains(r.Message, "already incomplete") {
		t.Errorf("%+v", r)
	}
	if dnsNow(tc) != "" {
		t.Error("the change must stay")
	}
}

func TestChangeNoVerifySendsNothing(t *testing.T) {
	withSys(t, func(e *sysEnv) { newClock().install(e) })
	tc := dnsTestCtx(t, true, "")
	tc.SetJSON(true)
	if err := runDNSSet(tc.Ctx, []string{"--provider", "google", "--no-verify"}); err != nil {
		t.Fatal(err)
	}
	if sys.ICMP.(*fakePinger).calls != 0 {
		t.Error("--no-verify sent probes")
	}
	if r := readReport(t, tc); r.Outcome != outcomeNotVerified || r.Before != nil {
		t.Errorf("%+v", r)
	}
}

func TestPreviewsSendNoProbes(t *testing.T) {
	withSys(t, nil)
	for _, f := range []func(*cli.TestCtx) error{
		func(tc *cli.TestCtx) error { return runDNSSet(tc.Ctx, []string{"--provider", "google"}) },
		func(tc *cli.TestCtx) error { return runReset(tc.Ctx, []string{"--dns", "--adapter"}) },
	} {
		if err := f(dnsTestCtx(t, false, "")); err != nil {
			t.Fatal(err)
		}
	}
	if err := runNICTune(nicTestCtx(t, false).Ctx, nil); err != nil {
		t.Fatal(err)
	}
	if n := sys.ICMP.(*fakePinger).calls; n != 0 {
		t.Errorf("%d probes sent during previews", n)
	}
}

func TestNICTuneDriverIgnoresValue(t *testing.T) {
	n := newSwitch()
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := nicTestCtx(t, true)
	tc.SetJSON(true)
	sim := tc.Run.(*simNet)
	sim.ignore["*EEE"] = true
	err := runNICTune(tc.Ctx, nil)
	if err == nil || !strings.Contains(err.Error(), "did not keep") {
		t.Fatalf("err = %v", err)
	}
	if r := readReport(t, tc); r.Outcome != outcomeRolledBack || len(r.ValueErrors) != 1 {
		t.Errorf("%+v", r)
	}
	if sim.power != "true" {
		t.Error("the other change of the same command was not undone")
	}
}

func TestNICTuneWaitsForTheAdapter(t *testing.T) {
	n := newSwitch()
	clk := newClock()
	withSys(t, func(e *sysEnv) {
		n.install(e)
		clk.install(e)
		var downUntil time.Time
		e.Sleep = func(ctx context.Context, d time.Duration) error {
			err := clk.sleep(ctx, d)
			if !downUntil.IsZero() && clk.now().After(downUntil) {
				n.set(true)
			}
			return err
		}
		downUntil = clk.now().Add(20 * time.Second)
	})
	tc := nicTestCtx(t, true)
	tc.SetJSON(true)
	tc.Run.(*simNet).onChange = func(int) { n.set(false) } // link down for 20 s
	if err := runNICTune(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	if r := readReport(t, tc); r.Outcome != outcomeOK || r.After.Time.Sub(r.Before.Time) < 20*time.Second {
		t.Errorf("%+v", r)
	}
}

func TestNICTuneApplyFailureUndoesEarlierSteps(t *testing.T) {
	n := newSwitch()
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := nicTestCtx(t, true)
	sim := tc.Run.(*simNet)
	sim.fail["Set-CimInstance -Property @{Enable=$false}"] = errSim
	err := runNICTune(tc.Ctx, nil)
	if err == nil || !strings.Contains(err.Error(), "simulated failure") || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("err = %v", err)
	}
	if sim.nic["*EEE"] != "1" {
		t.Error("*EEE was left changed after the second step failed")
	}
}

func TestResetCannotBeUndone(t *testing.T) {
	n := newSwitch()
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := dnsTestCtx(t, true, "")
	tc.SetJSON(true)
	tc.Runner.Responses["ipconfig.exe *"] = okResponse
	tc.Run = hookRunner{tc.Run, "ipconfig.exe /renew", func() { n.set(false) }}
	err := runReset(tc.Ctx, []string{"--dhcp"})
	if err == nil || !strings.Contains(err.Error(), "cannot be undone") || !strings.Contains(err.Error(), "reboot the router") {
		t.Fatalf("err = %v", err)
	}
	if r := readReport(t, tc); r.Outcome != outcomeDegraded || len(r.Rollback) != 0 || len(r.Lost) == 0 {
		t.Errorf("%+v", r)
	}
	// A Winsock reset only works after a reboot: nothing is claimed.
	n.set(true)
	tc = dnsTestCtx(t, true, "")
	tc.SetJSON(true)
	tc.Runner.Responses["netsh.exe winsock reset"] = okResponse
	if err := runReset(tc.Ctx, []string{"--winsock"}); err != nil {
		t.Fatal(err)
	}
	if r := readReport(t, tc); r.Outcome != outcomeNeedsReboot || !r.RebootNeeded || r.After != nil {
		t.Errorf("%+v", r)
	}
}

func TestBlockerVerifiesRules(t *testing.T) {
	blockerEnv(t)
	n := newSwitch()
	n.install(&sys)
	newClock().install(&sys)
	tc := testCtx(t, true)
	tc.Runner.Responses["ps:Get-NetFirewallProfile"] = okResponse
	tc.SetJSON(true)
	sim := simulate(tc)
	sim.ignore["CS2OPT-Block-ams"] = true // e.g. removed by a group policy
	err := runBlockerBlock(tc.Ctx, []string{"--pop", "ams"})
	if err == nil || !strings.Contains(err.Error(), "CS2OPT-Block-ams is missing") {
		t.Fatalf("err = %v", err)
	}
	tc = testCtx(t, true)
	tc.Runner.Responses["ps:Get-NetFirewallProfile"] = okResponse
	tc.SetJSON(true)
	sim = simulate(tc)
	if err := runBlockerBlock(tc.Ctx, []string{"--pop", "ams"}); err != nil {
		t.Fatal(err)
	}
	if r := readReport(t, tc); r.Outcome != outcomeOK || !r.ValuesRead {
		t.Errorf("%+v", r)
	}
	tc.Stdout.Reset()
	if err := runBlockerUnblock(tc.Ctx, []string{"--all"}); err != nil {
		t.Fatal(err)
	}
	if len(sim.rules) != 0 {
		t.Errorf("rules left: %v", sim.rules)
	}
}

func TestFWDifferences(t *testing.T) {
	got := []existingRule{{Name: "cs2opt-block-fra", Remote: []string{"2.2.2.2", "1.1.1.1"}}}
	if d := fwDifferences(got, []FWRule{{Name: "CS2OPT-Block-fra", Exists: true, Remote: []string{"1.1.1.1", "2.2.2.2"}}}); len(d) != 0 {
		t.Errorf("order and case must not matter: %v", d)
	}
	if d := fwDifferences(got, []FWRule{{Name: "CS2OPT-Block-fra"}}); len(d) != 1 || !strings.Contains(d[0], "still installed") {
		t.Errorf("%v", d)
	}
	if d := fwDifferences(got, []FWRule{{Name: "CS2OPT-Block-fra", Exists: true, Remote: []string{"1.1.1.1"}}}); len(d) != 1 {
		t.Errorf("%v", d)
	}
}

// inspect returns Current as JSON, the way a drift check compares it.
func inspect(t *testing.T, h journal.Handler, env journal.Env, e *journal.Entry) string {
	t.Helper()
	v, err := h.(journal.Inspector).Current(t.Context(), env, e)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func compact(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func sameJSON(t *testing.T, a string, raw json.RawMessage) bool {
	return compact(t, json.RawMessage(a)) == compact(t, raw)
}

func TestInspectorsMatchAfterAndSeeDrift(t *testing.T) {
	withSys(t, func(e *sysEnv) { newClock().install(e) })

	tc := dnsTestCtx(t, true, "10.0.0.53")
	if err := runDNSSet(tc.Ctx, []string{"--provider", "cloudflare"}); err != nil {
		t.Fatal(err)
	}
	env := journal.Env{Run: tc.Run, Reg: tc.Reg}
	e := lastSession(t, tc).Entries[0]
	if got := inspect(t, dnsHandler{}, env, e); !sameJSON(t, got, e.After) {
		t.Errorf("dns: unchanged state differs: %s vs %s", got, e.After)
	}
	_, _ = tc.Run.Run(t.Context(), "netsh.exe", "interface", "ipv4", "set", "dnsservers", "name=4", "source=static", "address=9.9.9.9")
	if got := inspect(t, dnsHandler{}, env, e); sameJSON(t, got, e.After) || !strings.Contains(got, "9.9.9.9") {
		t.Errorf("dns drift not seen: %s", got)
	}

	tc = dnsTestCtx(t, true, "10.0.0.53")
	if err := runDNSSet(tc.Ctx, []string{"--provider", "auto"}); err != nil {
		t.Fatal(err)
	}
	e = lastSession(t, tc).Entries[0]
	if got := inspect(t, dnsHandler{}, journal.Env{Run: tc.Run, Reg: tc.Reg}, e); !sameJSON(t, got, e.After) {
		t.Errorf("dns automatic: %s vs %s", got, e.After)
	}

	tc = nicTestCtx(t, true)
	if err := runNICTune(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	env = journal.Env{Run: tc.Run, Reg: tc.Reg}
	es := lastSession(t, tc).Entries
	if len(es) != 2 {
		t.Fatalf("entries: %d", len(es))
	}
	for _, e := range es {
		if got := inspect(t, nicHandler{}, env, e); !sameJSON(t, got, e.After) {
			t.Errorf("nic: %s vs %s", got, e.After)
		}
	}
	tc.Run.(*simNet).nic["*EEE"] = "1"
	if got := inspect(t, nicHandler{}, env, es[0]); sameJSON(t, got, es[0].After) || !sameJSON(t, got, es[0].Before) {
		t.Errorf("nic drift not seen: %s", got)
	}

	blockerEnv(t)
	newClock().install(&sys)
	tc = testCtx(t, true)
	tc.Runner.Responses["ps:Get-NetFirewallProfile"] = okResponse
	sim := simulate(tc)
	if err := runBlockerBlock(tc.Ctx, []string{"--pop", "ams"}); err != nil {
		t.Fatal(err)
	}
	env = journal.Env{Run: tc.Run, Reg: tc.Reg}
	e = lastSession(t, tc).Entries[0]
	if got := inspect(t, fwHandler{}, env, e); !sameJSON(t, got, e.After) {
		t.Errorf("fw: %s vs %s", got, e.After)
	}
	delete(sim.rules, "CS2OPT-Block-ams")
	if got := inspect(t, fwHandler{}, env, e); !sameJSON(t, got, e.Before) {
		t.Errorf("fw removed rule: %s vs %s", got, e.Before)
	}
	if _, err := (dnsHandler{}).Current(t.Context(), env, &journal.Entry{After: []byte(`{"guid":"x"}`)}); err == nil {
		t.Error("inspector accepted an invalid entry")
	}
}
