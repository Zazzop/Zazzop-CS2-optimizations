package display

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// A wrong display mode can leave the user with a black screen and no way to
// click anything. So every display change is first made for some seconds only,
// and becomes permanent when somebody confirms that the picture is fine. The
// confirmation may come from another process: in the app window the change runs
// in a hidden elevated process, and the window itself runs `display ... keep`.

const (
	defaultConfirm = 15 * time.Second
	minConfirm     = 5 * time.Second
	maxConfirm     = 2 * time.Minute
)

// gate is the connection to the process that confirms.
type gate interface {
	Kept() bool // somebody confirmed
	Ack()       // tell them that the change is saved
	Close()
}

// Swapped in tests.
var (
	newGate   = openGate
	sendKeep  = signalKeep
	pollEvery = 100 * time.Millisecond
)

var errGateBusy = errors.New("another display change is waiting for its confirmation; confirm it or wait until it goes back")

// Waiting is the live event while a change waits for its confirmation.
type Waiting struct {
	WaitingForConfirm bool   `json:"waitingForConfirm"`
	SecondsLeft       int    `json:"secondsLeft"`
	KeepCommand       string `json:"keepCommand"`
	What              string `json:"what"`
}

// Outcome is how a guarded change ended.
type Outcome struct {
	Kept     bool   `json:"kept"`
	Reverted bool   `json:"reverted"`
	Reason   string `json:"reason"`
}

func confirmFlag(fs *flag.FlagSet) *time.Duration {
	return fs.Duration("confirm-timeout", defaultConfirm, "how long to wait for your confirmation before the old setting comes back (5s to 2m)")
}

func checkConfirm(d time.Duration) error {
	if d < minConfirm || d > maxConfirm {
		return fmt.Errorf("%w: --confirm-timeout must be between %v and %v", cli.ErrUsage, minConfirm, maxConfirm)
	}
	return nil
}

// guarded runs try (which records its change in ss), waits for the
// confirmation and then runs save, or takes everything back.
func guarded(c *cli.Ctx, ss *journal.Session, what, keepCmd string, timeout time.Duration, try, save func() error) (Outcome, error) {
	g, err := newGate()
	if err != nil {
		return Outcome{Reason: "nothing changed"}, err
	}
	defer g.Close()
	mark := ss.Mark()
	back := func(reason string, cause error) (Outcome, error) {
		// Not cancellable: Ctrl+C is one of the reasons to come here.
		for _, r := range ss.RollbackSince(context.WithoutCancel(c.Context), mark) {
			if !r.OK {
				return Outcome{Reason: reason}, errors.Join(cause, fmt.Errorf("the old display setting could not be restored: %s. Press Win+Ctrl+Shift+B or restart the PC: the change was not saved", r.Error))
			}
		}
		return Outcome{Reverted: true, Reason: reason}, cause
	}
	if err := try(); err != nil {
		return back("the change failed", err)
	}
	kept, why, enter := waitForKeep(c, g, what, keepCmd, timeout)
	if !kept {
		o, err := back(why, nil)
		if enter != nil {
			// The prompt still reads the keyboard. Let it have its line, or it
			// takes the next answer the user types in the menu.
			c.UI.Warn("The old setting is back. Press Enter to go on.")
			select {
			case <-enter:
			case <-c.Done():
			}
		}
		return o, err
	}
	if err := save(); err != nil {
		return back("the change could not be saved", err)
	}
	g.Ack()
	return Outcome{Kept: true, Reason: why}, nil
}

// waitForKeep returns enter when a terminal prompt is still open.
func waitForKeep(c *cli.Ctx, g gate, what, keepCmd string, timeout time.Duration) (kept bool, why string, enter <-chan string) {
	var answer chan string
	if c.UI.Interactive && !c.Opts.JSON {
		answer = make(chan string, 1)
		go func() {
			line, _ := c.UI.In.ReadString('\n')
			answer <- strings.ToLower(strings.TrimSpace(line))
		}()
		c.UI.Warn("%s. Is the picture fine? Type y and Enter to keep it; it goes back by itself in %d seconds.", what, int(timeout.Seconds()))
	} else {
		c.UI.Warn("%s. It goes back by itself in %d seconds, unless you confirm with: cs2opt %s", what, int(timeout.Seconds()), keepCmd)
	}
	end := time.Now().Add(timeout)
	t := time.NewTicker(pollEvery)
	defer t.Stop()
	last := -1
	for {
		if g.Kept() {
			return true, "confirmed", nil
		}
		left := time.Until(end)
		if left <= 0 {
			return false, "not confirmed in time", answer
		}
		if s := int((left + time.Second - 1) / time.Second); s != last {
			last = s
			c.UI.Live(Waiting{WaitingForConfirm: true, SecondsLeft: s, KeepCommand: keepCmd, What: what})
		}
		select {
		case <-c.Done():
			return false, "cancelled", nil
		case a := <-answer:
			if a == "y" || a == "yes" || a == "e" || a == "evet" {
				return true, "confirmed", nil
			}
			return false, "you did not want to keep it", nil
		case <-t.C:
		}
	}
}

// KeepResult answers display scaling keep and display mode keep.
type KeepResult struct {
	Kept   bool   `json:"kept"`
	Reason string `json:"reason"`
}

func runKeep(path string) func(*cli.Ctx, []string) error {
	return func(c *cli.Ctx, args []string) error {
		fs := c.Flags(path, "Confirms a display change that is waiting right now, so that it is kept. Changes nothing when none is waiting.")
		if err := cli.Parse(fs, args, false); err != nil {
			return err
		}
		r, err := sendKeep(c)
		if err != nil {
			return err
		}
		return c.Emit(r, func() {
			if r.Kept {
				c.UI.OK("%s", r.Reason)
			} else {
				c.UI.Warn("%s", r.Reason)
			}
		})
	}
}
