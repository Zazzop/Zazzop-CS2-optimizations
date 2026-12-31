package webui

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

const fakeEnv = "CS2OPT_FAKE_WINDOW"

// TestFakeWindow serves the real window with invented commands until it is
// killed, so that tools/ui-check/flow.mjs can press Apply. No command here
// changes anything, and the elevated side runs in this process: no
// administrator prompt can appear.
func TestFakeWindow(t *testing.T) {
	if os.Getenv(fakeEnv) == "" {
		t.Skip("only for tools/ui-check/flow.mjs: set " + fakeEnv + "=1")
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(fakeApp(), cli.NewTestCtx(t.TempDir(), "", false).Ctx, l.Addr().String())
	child := cli.NewTestCtx(t.TempDir(), "", false)
	child.Elevated = true
	startElevated = func(args []string) (windows.Handle, error) {
		if slices.Contains(args, "declined") {
			return 0, core.ErrDeclined
		}
		go s.app.Execute(child.Ctx, args)
		return 0, nil
	}
	fmt.Println("open once:", s.url())
	t.Error(http.Serve(l, s.handler()))
}

// fakeApp has one command for each way a change can end.
func fakeApp() *cli.App {
	a := cli.NewApp()
	plan := func(n int) *cli.Plan {
		p := &cli.Plan{Title: "Fake change", Changes: []cli.Change{}}
		for i := range n {
			p.Changes = append(p.Changes, cli.Change{Target: fmt.Sprintf(`HKCU\Software\cs2opt-fake\Value%d`, i+1), From: "1", To: "0", Note: "nothing real"})
		}
		return p
	}
	// add makes a command whose preview shows doc; apply runs after the click.
	add := func(path string, doc func() any, apply func(*cli.Ctx) (any, error)) {
		a.Add(&cli.Command{Path: path, Summary: "Fake: " + path, Mutates: true, Run: func(c *cli.Ctx, args []string) error {
			fs := c.Flags(path, "")
			_ = fs.String("mode", "", "any text")
			if err := cli.Parse(fs, args, true); err != nil {
				return err
			}
			if !c.Opts.Apply {
				return c.Emit(doc(), nil)
			}
			if !c.Elevated {
				return cli.ErrNeedAdmin
			}
			out, err := apply(c)
			if err != nil {
				return err
			}
			return c.Emit(out, nil)
		}})
	}
	applied := func(n int, session string) (any, error) {
		p := plan(n)
		p.Applied, p.Session = true, session
		return p, nil
	}
	two := func() any { return plan(2) }

	add("fake change", two, func(c *cli.Ctx) (any, error) {
		for i := range 3 {
			c.UI.Progress("Changing", i+1, 3)
			time.Sleep(200 * time.Millisecond)
		}
		return applied(2, "fake-1")
	})
	add("fake nothing", func() any { return plan(0) }, func(*cli.Ctx) (any, error) { return applied(0, "") })
	add("declined", two, func(*cli.Ctx) (any, error) { return nil, errors.New("must not run") })
	add("fake fail", two, func(c *cli.Ctx) (any, error) {
		c.UI.Info("changes recorded in rollback session %s — undo with: cs2opt rollback %s --apply", "fake-2", "fake-2")
		return nil, errors.New("the second change was refused by Windows")
	})
	add("fake slow", two, func(c *cli.Ctx) (any, error) {
		for i := range 600 {
			c.UI.Progress("Waiting", i, 600)
			select {
			case <-c.Done():
				return nil, cli.ErrCancelled
			case <-time.After(100 * time.Millisecond):
			}
		}
		return applied(2, "fake-3")
	})
	add("windows cleanup", func() any {
		return map[string]any{"categories": []map[string]any{{"id": "temp", "title": "Temporary files", "files": 12, "bytes": 34567890}}}
	}, func(*cli.Ctx) (any, error) { return map[string]any{"deletedFiles": 12}, nil })
	add("windows profile apply", func() any {
		return map[string]any{"title": "Fake profile", "costs": []string{"No printing"}, "irreversible": 1, "changes": []map[string]any{
			{"target": "DiagTrack", "from": "Automatic", "to": "Disabled", "step": "Services"},
			{"target": "Spooler", "from": "Automatic", "to": "Disabled", "step": "Services", "note": "no printer"},
			{"target": "Microsoft.BingNews", "from": "installed", "to": "removed", "step": "Apps", "irreversible": true}}}
	}, func(*cli.Ctx) (any, error) { return applied(3, "fake-4") })
	add("network nic tune", two, func(*cli.Ctx) (any, error) {
		st := func(ms float64) map[string]any { return map[string]any{"sent": 30, "received": 30, "p50Ms": ms} }
		return map[string]any{"change": "adapter", "outcome": "ok", "message": "The adapter keeps the new values.", "rollbackSession": "fake-5", "appliedChanges": 2,
			"effect": map[string]any{"verdict": "worse", "summary": "1.1.1.1 answers 9.0 ms later than before.", "recommendedRollback": "rollback fake-5", "targets": []map[string]any{
				{"label": "cloudflare", "kind": "host", "before": st(11), "after": st(20), "deltaMs": 9, "noiseMs": 2, "verdict": "worse"},
				{"label": "gateway", "kind": "gateway", "before": st(1), "after": map[string]any{"sent": 30, "received": 0, "p50Ms": 0}, "deltaMs": nil, "noiseMs": nil, "verdict": "not measured", "reason": "no answer after the change"}}}}, nil
	})

	// A new picture waits for "keep" and goes back without it.
	var mu sync.Mutex
	var keep chan struct{}
	add("display mode set", two, func(c *cli.Ctx) (any, error) {
		mu.Lock()
		keep = make(chan struct{})
		kept := keep
		mu.Unlock()
		for left := 6; left > 0; left-- {
			c.UI.Live(map[string]any{"waitingForConfirm": true, "secondsLeft": left, "keepCommand": "display mode keep", "what": "The display mode is now 1280x960"})
			select {
			case <-kept:
				return applied(2, "fake-6")
			case <-c.Done():
				return nil, cli.ErrCancelled
			case <-time.After(time.Second):
			}
		}
		return map[string]any{"title": "Display mode", "changes": plan(2).Changes, "applied": true, "kept": false, "reverted": true, "reason": "nobody confirmed it", "rollbackSession": "fake-7"}, nil
	})
	a.Add(&cli.Command{Path: "display mode keep", Summary: "Fake: keep", Run: func(c *cli.Ctx, _ []string) error {
		mu.Lock()
		defer mu.Unlock()
		if keep == nil {
			return errors.New("nothing waits")
		}
		close(keep)
		keep = nil
		return c.Emit(map[string]bool{"sent": true}, nil)
	}})
	a.Add(&cli.Command{Path: "rollback", Summary: "Fake: undo", Mutates: true, Run: func(c *cli.Ctx, args []string) error {
		if !c.Opts.Apply {
			p := plan(2)
			p.Title = "Undo " + strings.Join(args, " ")
			return c.Emit(p, nil)
		}
		return c.Emit([]journal.RollbackResult{{Seq: 2, Target: "Value2", OK: true}, {Seq: 1, Target: "Value1", OK: true}}, nil)
	}})
	a.Add(&cli.Command{Path: "fake read", Summary: "Fake: reads for a long time", Run: func(c *cli.Ctx, _ []string) error {
		for i := range 100 {
			c.UI.Progress("Reading", i, 100)
			if !sleepOr(c, 100*time.Millisecond) {
				return cli.ErrCancelled
			}
		}
		return c.Emit(map[string]any{"rows": []map[string]any{{"name": "<img src=x onerror=alert(1)>", "sizeBytes": 2048}}}, nil)
	}})
	a.Add(Commands(a)...)
	return a
}

func sleepOr(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
