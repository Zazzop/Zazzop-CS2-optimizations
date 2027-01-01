package netx

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// Change validation. Every network change is applied through applyChange:
//
//	measure connectivity -> apply -> read the new values back -> measure again
//	-> undo our own changes when something that worked before no longer does
//
// Only losses are judged. A target that was already silent before the change
// is reported, but never blamed on it. A blocked POP is meant to become
// unreachable, so relays are not part of the test.

const (
	verifyPings      = 3
	verifyPoll       = 2 * time.Second
	verifyWait       = 12 * time.Second // ordinary changes
	verifyWaitLink   = 45 * time.Second // adapter restarts, DHCP
	rollbackDeadline = 2 * time.Minute
)

// verifyHosts are public addresses that answer ping; one reply is enough.
var verifyHosts = []string{"1.1.1.1", "8.8.8.8", "9.9.9.9"}

const verifyName = "api.steampowered.com"

// Connectivity is one snapshot of what works.
type Connectivity struct {
	Time     time.Time `json:"time"`
	Gateway  string    `json:"gateway,omitempty"`
	RouteOK  bool      `json:"defaultRoute"`
	GWReply  bool      `json:"gatewayReplies"`
	Internet bool      `json:"internetReplies"`
	DNS      bool      `json:"dnsAnswers"`
}

func (s Connectivity) String() string {
	yn := func(b bool) string {
		if b {
			return "ok"
		}
		return "no reply"
	}
	return fmt.Sprintf("gateway %s, internet %s, DNS %s", yn(s.GWReply), yn(s.Internet), yn(s.DNS))
}

// checkConnectivity tests the gateway, the Internet and name resolution in
// parallel. DNS bypasses the Windows cache, otherwise a dead resolver would
// look healthy.
func checkConnectivity(ctx context.Context) Connectivity {
	s := Connectivity{Time: sys.Now()}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ping := func(a netip.Addr, ok *bool) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < verifyPings && ctx.Err() == nil; i++ {
				if sys.ICMP.Ping(ctx, a, PingOpts{Timeout: time.Second}).OK {
					mu.Lock()
					*ok = true
					mu.Unlock()
					return
				}
			}
		}()
	}
	if rt, err := defaultRoute(); err == nil {
		s.RouteOK = true
		if rt.NextHop.Is4() {
			s.Gateway = rt.NextHop.String()
			ping(rt.NextHop, &s.GWReply)
		}
	}
	for _, h := range verifyHosts {
		ping(netip.MustParseAddr(h), &s.Internet)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		dctx, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		ok := sys.Resolve(dctx, verifyName) == nil
		mu.Lock()
		s.DNS = ok
		mu.Unlock()
	}()
	wg.Wait()
	return s
}

// lost names what worked in before and does not work in after.
func lost(before, after Connectivity) []string {
	var out []string
	if before.RouteOK && !after.RouteOK {
		out = append(out, "the default route")
	}
	if before.GWReply && !after.GWReply {
		out = append(out, "the gateway")
	}
	if before.Internet && !after.Internet {
		out = append(out, "the Internet")
	}
	if before.DNS && !after.DNS {
		out = append(out, "DNS resolution")
	}
	return out
}

// Outcomes of a validated change.
const (
	outcomeOK             = "ok"
	outcomeNotVerified    = "not-verified"    // --no-verify
	outcomeBrokenBefore   = "broken-before"   // applied; some checks already failed before
	outcomeNeedsReboot    = "needs-reboot"    // cannot be judged before a restart
	outcomeRolledBack     = "rolled-back"     // undone, previous state restored
	outcomeRollbackFailed = "rollback-failed" // undo did not (fully) work
	outcomeDegraded       = "degraded"        // connectivity lost and nothing can be undone
	outcomeCancelled      = "cancelled"       // Ctrl+C, undone
)

// ChangeReport tells what happened to a network change.
type ChangeReport struct {
	Change       string                   `json:"change"`
	Outcome      string                   `json:"outcome"`
	Message      string                   `json:"message"`
	Session      string                   `json:"rollbackSession,omitempty"`
	Before       *Connectivity            `json:"before,omitempty"`
	After        *Connectivity            `json:"after,omitempty"`
	Restored     *Connectivity            `json:"afterRollback,omitempty"`
	Lost         []string                 `json:"lost,omitempty"`
	ValueErrors  []string                 `json:"valueErrors,omitempty"`
	ValuesRead   bool                     `json:"valuesVerified"`
	Rollback     []journal.RollbackResult `json:"rollback,omitempty"`
	Manual       string                   `json:"manualRecovery,omitempty"`
	Applied      int                      `json:"appliedChanges"`
	RebootNeeded bool                     `json:"rebootNeeded,omitempty"`
	// Effect compares latency, jitter and loss before and after the change.
	Effect *Effect `json:"effect,omitempty"`
}

// changeSpec describes one network change to applyChange.
type changeSpec struct {
	Name  string // "DNS servers of Ethernet"
	Count int
	Apply func() error
	// Values reads the new state back and returns every difference. An error
	// means "could not be read", which is reported but is no proof of failure.
	Values func(ctx context.Context) ([]string, error)
	// Restarts marks changes that take the link down for some seconds.
	Restarts bool
	// Irreversible changes are reported, never "rolled back".
	Irreversible bool
	// Reboot: the effect only exists after a restart of Windows.
	Reboot bool
	Effect *effectMeter // optional: measure the effect on the connection
	Manual string       // what the user can do by hand
	Note   string       // printed with a successful result
}

// applyChange runs spec and validates it. The returned error is non-nil
// whenever the change is not in place or connectivity got worse.
func applyChange(c *cli.Ctx, ss *journal.Session, spec changeSpec, verify bool) (ChangeReport, error) {
	rep := ChangeReport{Change: spec.Name, Session: ss.ID, Manual: spec.Manual}
	// The undo must also work after Ctrl+C, so it has its own deadline.
	undoCtx := func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.WithoutCancel(c), rollbackDeadline)
	}
	if verify {
		sp := c.UI.Spin("testing connectivity before the change")
		b := checkConnectivity(c)
		sp.Stop()
		if c.Err() != nil {
			return rep, cli.ErrCancelled // nothing applied yet
		}
		rep.Before = &b
		if spec.Effect != nil {
			sp := c.UI.Spin("measuring latency before the change")
			spec.Effect.start(c)
			sp.Stop()
			if c.Err() != nil {
				return rep, cli.ErrCancelled
			}
		}
	}
	mark := ss.Mark()
	undo := func() bool {
		ctx, cancel := undoCtx()
		defer cancel()
		c.UI.Warn("undoing the change")
		rep.Rollback = ss.RollbackSince(ctx, mark)
		ok := true
		for _, r := range rep.Rollback {
			ok = ok && r.OK
		}
		if rep.Before != nil {
			st := waitConnectivity(ctx, *rep.Before, spec.Restarts)
			rep.Restored = &st
			ok = ok && len(lost(*rep.Before, st)) == 0
		}
		return ok
	}
	fail := func(outcome, why string) (ChangeReport, error) {
		rep.Outcome = outcome
		if undo() {
			rep.Message = why + ". The previous settings were restored"
			if rep.Restored != nil {
				rep.Message += " and the connection works as before (" + rep.Restored.String() + ")"
			}
			return rep, errors.New(rep.Message)
		}
		rep.Outcome = outcomeRollbackFailed
		rep.Message = why + ". Restoring the previous settings did NOT bring everything back"
		for _, r := range rep.Rollback {
			if !r.OK {
				rep.Message += "; " + r.Target + ": " + r.Error
			}
		}
		rep.Message += ". Try 'cs2opt rollback " + ss.ID + " --apply'. By hand: " + spec.Manual
		return rep, errors.New(rep.Message)
	}

	if err := spec.Apply(); err != nil {
		cancelled := c.Err() != nil
		if ss.Mark() == mark {
			if cancelled {
				return rep, cli.ErrCancelled
			}
			return rep, err // refused before anything was recorded or changed
		}
		if spec.Irreversible {
			rep.Outcome, rep.Message = outcomeDegraded, err.Error()
			return rep, err
		}
		if cancelled {
			return cancelUndo(&rep, fail)
		}
		return fail(outcomeRolledBack, "applying the change failed: "+err.Error())
	}
	rep.Applied = spec.Count
	if spec.Reboot {
		rep.Outcome, rep.RebootNeeded = outcomeNeedsReboot, true
		rep.Message = "applied. The effect starts after a restart of Windows, so it cannot be tested now: run 'cs2opt network analyze' after the restart"
		return rep, nil
	}
	if !verify {
		rep.Outcome, rep.Message = outcomeNotVerified, "applied, not tested (--no-verify)"
		return rep, nil
	}

	sp := c.UI.Spin("waiting for the connection and testing it again")
	after := waitConnectivity(c, *rep.Before, spec.Restarts)
	rep.After = &after
	if spec.Values != nil && c.Err() == nil {
		bad, err := spec.Values(c)
		if err != nil && c.Err() == nil {
			c.UI.Warn("the new values could not be read back: %v", err)
		}
		rep.ValueErrors, rep.ValuesRead = bad, err == nil
	}
	sp.Stop()
	rep.Lost = lost(*rep.Before, after)
	switch {
	case c.Err() != nil && !spec.Irreversible:
		return cancelUndo(&rep, fail)
	case c.Err() != nil:
		return rep, cli.ErrCancelled
	case len(rep.Lost) > 0 && spec.Irreversible:
		rep.Outcome = outcomeDegraded
		rep.Message = "this repair cannot be undone and " + strings.Join(rep.Lost, ", ") + " stopped answering (" + after.String() + "). " + spec.Manual
		return rep, errors.New(rep.Message)
	case len(rep.Lost) > 0:
		return fail(outcomeRolledBack, "after the change "+strings.Join(rep.Lost, ", ")+" stopped answering ("+after.String()+")")
	case len(rep.ValueErrors) > 0 && !spec.Irreversible:
		return fail(outcomeRolledBack, "Windows or the driver did not keep the new values: "+strings.Join(rep.ValueErrors, "; "))
	}
	rep.Outcome, rep.Message = outcomeOK, "applied and tested: "+after.String()
	if b := *rep.Before; !b.RouteOK || !b.Internet || !b.DNS {
		rep.Outcome = outcomeBrokenBefore
		rep.Message = "applied, but the connection was already incomplete before this change (" + b.String() + "); now: " + after.String()
	}
	if spec.Effect != nil {
		sp := c.UI.Spin("measuring latency after the change")
		if !spec.Restarts || sys.Sleep(c, effectSettle) == nil {
			rep.Effect = spec.Effect.finish(c, ss.ID)
		}
		sp.Stop()
		if rep.Effect != nil {
			rep.Message += ". Effect: " + rep.Effect.Summary
		} else {
			rep.Message += ". The effect was not measured (stopped)"
		}
	}
	return rep, nil
}

// cancelUndo handles Ctrl+C: an untested change is not left in place.
func cancelUndo(rep *ChangeReport, fail func(outcome, why string) (ChangeReport, error)) (ChangeReport, error) {
	r, err := fail(outcomeCancelled, "cancelled before the change was confirmed")
	if r.Outcome == outcomeCancelled {
		err = cli.ErrCancelled
	}
	*rep = r
	return r, err
}

// waitConnectivity polls until nothing from before is missing, or until the
// time is up. An adapter restart needs several seconds.
func waitConnectivity(ctx context.Context, before Connectivity, restarts bool) Connectivity {
	limit := verifyWait
	if restarts {
		limit = verifyWaitLink
		// The link may still look up for a moment while it is going down.
		if sys.Sleep(ctx, verifyPoll) != nil {
			return checkConnectivity(ctx)
		}
	}
	end := sys.Now().Add(limit)
	for {
		st := checkConnectivity(ctx)
		if len(lost(before, st)) == 0 || !sys.Now().Before(end) {
			return st
		}
		if sys.Sleep(ctx, verifyPoll) != nil {
			return st
		}
	}
}

// emitChange prints the report (one JSON document) and returns err, which
// decides the exit code.
func emitChange(c *cli.Ctx, rep ChangeReport, note string, err error) error {
	if rep.Outcome == "" || rep.Outcome == outcomeCancelled {
		return err
	}
	eerr := c.Emit(rep, func() {
		kv := [][2]string{{"Result", rep.Outcome}}
		for _, x := range []struct {
			n string
			s *Connectivity
		}{{"Before", rep.Before}, {"After", rep.After}, {"After undo", rep.Restored}} {
			if x.s != nil {
				kv = append(kv, [2]string{x.n, x.s.String()})
			}
		}
		if rep.Before != nil && rep.After != nil {
			v := "read back and confirmed"
			if !rep.ValuesRead {
				v = "not checked"
			} else if len(rep.ValueErrors) > 0 {
				v = strings.Join(rep.ValueErrors, "; ")
			}
			kv = append(kv, [2]string{"New values", v})
		}
		c.UI.Header("Change test: " + rep.Change)
		c.UI.KV(kv)
		if e := rep.Effect; e != nil {
			var rows [][]string
			for _, t := range e.Targets {
				rows = append(rows, []string{t.Label, fmtMS(t.Before.P50), fmtMS(t.After.P50), fmtMS(t.Before.Jitter), fmtMS(t.After.Jitter),
					fmt.Sprintf("%d / %d", t.Before.Sent-t.Before.Received, t.After.Sent-t.After.Received), t.Verdict})
			}
			c.UI.Table([]string{"TARGET", "BEFORE MS", "AFTER MS", "JITTER BEFORE", "JITTER AFTER", "LOST", "VERDICT"}, rows)
		}
		if err == nil {
			say := c.UI.OK
			if rep.Effect != nil && rep.Effect.Verdict == verdictWorse {
				say = c.UI.Warn
			}
			say("%s: %s", rep.Change, rep.Message)
			if note != "" {
				c.UI.Info("%s", note)
			}
		}
	})
	if err != nil {
		return err
	}
	return eerr
}

const noVerifyHelp = "do not test gateway, Internet and DNS before and after the change (no automatic undo)"
