package system

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// fakeDesk is a desktop where Spotify ignores the request to close and Dropbox
// does not close at all. The game runs for three looks.
type fakeDesk struct {
	procs  []core.Proc
	calls  []string
	noGame bool
	left   int
}

func (f *fakeDesk) drop(pid uint32) {
	f.procs = slices.DeleteFunc(f.procs, func(p core.Proc) bool { return p.PID == pid })
}

func (f *fakeDesk) Close(pids []uint32) {
	f.calls = append(f.calls, fmt.Sprint("close ", pids))
	for _, p := range pids {
		if p == 30 {
			f.drop(p)
		}
	}
}

func (f *fakeDesk) Kill(pid uint32, exe string) error {
	f.calls = append(f.calls, fmt.Sprint("kill ", exe, " ", pid))
	f.drop(pid)
	return nil
}

func (f *fakeDesk) Start(file, args string) error {
	f.calls = append(f.calls, strings.TrimSpace("start "+file+" "+args))
	switch {
	case args == "/shutdown":
		f.drop(10)
	case strings.HasPrefix(file, "steam:"):
		if f.noGame {
			return errors.New("no Steam")
		}
		f.left = 3
	}
	return nil
}

func (f *fakeDesk) list() ([]core.Proc, error) {
	out := slices.Clone(f.procs)
	if f.left > 0 {
		f.left--
		out = append(out, core.Proc{PID: 99, Name: "cs2.exe"})
	}
	return out, nil
}

func sessionCtx(t *testing.T) (*cli.TestCtx, *fakeDesk) {
	t.Helper()
	t.Setenv("SystemRoot", `C:\Windows`)
	f := &fakeDesk{}
	var ps fixedSampler
	for _, p := range []RawProc{
		{PID: 10, Name: "OneDrive.exe", Path: `C:\X\OneDrive.exe`}, {PID: 20, Name: "Spotify.exe", Path: `C:\X\Spotify.exe`}, {PID: 21, Name: "Spotify.exe", Path: `C:\X\Spotify.exe`},
		{PID: 30, Name: "ms-teams.exe", Path: `C:\Program Files\WindowsApps\MSTeams_1\ms-teams.exe`}, {PID: 40, Name: "Dropbox.exe", Path: `C:\X\Dropbox.exe`},
		{PID: 50, Name: "chrome.exe", Path: `C:\X\chrome.exe`}, {PID: 60, Name: "Widgets.exe", Path: `C:\Windows\SystemApps\Widgets.exe`},
	} {
		p.Access, p.PrivateWS = true, 10<<20
		ps = append(ps, p)
		f.procs = append(f.procs, core.Proc{PID: p.PID, Name: p.Name})
	}
	oldDesk, oldNap, oldLister, oldSampler := desk, sessionNap, processLister, sampler
	desk, processLister, sampler = f, f.list, ps
	sessionNap = func(c *cli.Ctx, _ time.Duration) error { return c.Err() }
	t.Cleanup(func() { desk, sessionNap, processLister, sampler = oldDesk, oldNap, oldLister, oldSampler })
	tc := newCtx(t, false)
	tc.Opts.JSON = true
	return tc, f
}

func TestGameSessionListsOnly(t *testing.T) {
	tc, f := sessionCtx(t)
	if err := runGameSession(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	if out := tc.Stdout.String(); !strings.Contains(out, "Spotify") || strings.Contains(out, "chrome") || strings.Contains(out, "Widgets") || len(f.calls) != 0 {
		t.Errorf("%s\n%v", out, f.calls)
	}
	// Without a console and without --yes nothing is closed either.
	if err := runGameSession(tc.Ctx, []string{"--start"}); !errors.Is(err, cli.ErrCancelled) || len(f.calls) != 0 {
		t.Errorf("%v %v", err, f.calls)
	}
}

func TestGameSession(t *testing.T) {
	tc, f := sessionCtx(t)
	tc.Opts.Yes = true
	if err := runGameSession(tc.Ctx, []string{"--start"}); err != nil {
		t.Fatal(err)
	}
	want := []string{`start C:\X\OneDrive.exe /shutdown`, "close [40]", "close [30]", "close [20 21]", "kill Spotify 20", "kill Spotify 21",
		"start steam://rungameid/730", `start C:\X\OneDrive.exe /background`, `start C:\X\Spotify.exe`}
	if !slices.Equal(f.calls, want) {
		t.Errorf("got  %q\nwant %q", f.calls, want)
	}
	for _, s := range []string{`"started": true`, `"still-running"`, `"not-reopened"`, `"reopened"`} {
		if !strings.Contains(tc.Stdout.String(), s) {
			t.Errorf("%s is missing in %s", s, tc.Stdout.String())
		}
	}
}

func TestGameSessionReopensWhenTheGameDoesNotStart(t *testing.T) {
	tc, f := sessionCtx(t)
	tc.Opts.Yes, f.noGame = true, true
	if err := runGameSession(tc.Ctx, []string{"--start", "--close", "Spotify.exe"}); err == nil {
		t.Error("no error")
	}
	if last := f.calls[len(f.calls)-1]; last != `start C:\X\Spotify.exe` {
		t.Errorf("Spotify was not opened again: %q", f.calls)
	}
}

func TestGameSessionRefuses(t *testing.T) {
	tc, f := sessionCtx(t)
	tc.Opts.Yes = true
	for _, bad := range []string{"steam", "steamwebhelper.exe", "cs2", "explorer", "FACEITClient", "Spotify;vgc", " ; "} {
		if err := runGameSession(tc.Ctx, []string{"--start", "--close", bad}); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	tc.Elevated = true
	if err := runGameSession(tc.Ctx, []string{"--start"}); err == nil || len(f.calls) != 0 {
		t.Errorf("as administrator: %v %v", err, f.calls)
	}
}
