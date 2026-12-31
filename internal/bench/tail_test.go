package bench

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/live"
)

const tailHeader = "\xEF\xBB\xBFApplication,SwapChainAddress,MsBetweenPresents,MsUntilDisplayed\n"

// SYNTHETIC rows, written the way PresentMon's buffer empties: not at line ends.
func TestTailReadsAGrowingFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "presentmon.csv")
	add := func(s string) {
		f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(s); err != nil {
			t.Fatal(err)
		}
	}
	tail := &csvTail{path: p}
	if _, _, ok := tail.next(); ok {
		t.Error("no file yet")
	}
	add(tailHeader[:20])
	if _, _, ok := tail.next(); ok {
		t.Error("half a header")
	}
	add(tailHeader[20:] + strings.Repeat("cs2.exe,0x1,2.0,3\n", 10) + "cs2.exe,0x2,50,3\ncs2.exe,0x1,2")
	if fps, n, ok := tail.next(); !ok || n != 10 || fps != 500 {
		t.Errorf("first part: %v FPS of %d frames, %v", fps, n, ok)
	}
	add(".5,3\n" + strings.Repeat("cs2.exe,0x1,2.5,3\n", 3))
	if fps, n, ok := tail.next(); !ok || n != 4 || fps != 400 {
		t.Errorf("the cut line belongs to the second part: %v FPS of %d frames, %v", fps, n, ok)
	}
	if _, _, ok := tail.next(); ok {
		t.Error("nothing new must not repeat the old value")
	}
}

func TestBenchmarkRunSendsLiveFPS(t *testing.T) {
	tc := setupRun(t)
	tc.Elevated = true
	old := liveEvery
	liveEvery = 10 * time.Millisecond
	defer func() { liveEvery = old }()
	write := presentMonRunner
	snap := live.Snapshot{Notes: map[string]string{}}
	var mu sync.Mutex
	presentMonRunner = func(c *cli.Ctx, exe string, args []string) error {
		for i, a := range args {
			if a != "--output_file" {
				continue
			}
			f, err := os.Create(args[i+1])
			if err != nil {
				return err
			}
			defer f.Close()
			fmt.Fprint(f, tailHeader)
			// The dashboard runs in another process than the elevated capture.
			ctx, cancel := context.WithCancel(context.Background())
			ended := make(chan struct{})
			go func() {
				defer close(ended)
				runFPSSource(ctx, tc.Ctx, func(g func(*live.Snapshot)) { mu.Lock(); defer mu.Unlock(); g(&snap) })
			}()
			for range 30 {
				fmt.Fprint(f, strings.Repeat("cs2.exe,0x1,2.5,3\n", 4))
				time.Sleep(8 * time.Millisecond)
			}
			mu.Lock()
			if snap.Game.FPS == nil || *snap.Game.FPS != 400 {
				t.Errorf("dashboard FPS = %v, notes %v", snap.Game.FPS, snap.Notes)
			}
			mu.Unlock()
			cancel()
			<-ended
			f.Close()
			return write(c, exe, args)
		}
		return errors.New("no --output_file")
	}
	var got []LiveSample
	tc.UI.Sink = func(e core.Event) {
		if s, ok := e.Data.(LiveSample); ok {
			mu.Lock()
			got = append(got, s)
			mu.Unlock()
		}
	}
	if err := runBenchmark(tc.Ctx, []string{"--duration", "5", "--delay", "0", "--no-telemetry"}); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, s := range got {
		if s.FPS != nil {
			seen++
			if math.Abs(*s.FPS-400) > 0.01 || s.Phase != "recording" || s.Run != 1 || s.Seconds != 5 {
				t.Errorf("%+v", s)
			}
		}
	}
	if seen == 0 {
		t.Errorf("no FPS in %d live samples", len(got))
	}
	// Nothing records now: no value, and the reason.
	snap = live.Snapshot{Notes: map[string]string{}}
	ctx, cancel := context.WithCancel(context.Background())
	runFPSSource(ctx, tc.Ctx, func(g func(*live.Snapshot)) { g(&snap); cancel() })
	if snap.Game.FPS != nil || !strings.Contains(snap.Notes[fpsNote], "only while a benchmark records") {
		t.Errorf("%+v", snap)
	}
}

func TestCS2IsMissedFirst(t *testing.T) {
	tc := setupRun(t)
	processLister = func() ([]core.Proc, error) { return nil, nil }
	err := runBenchmark(tc.Ctx, []string{"--duration", "5"})
	if err == nil || errors.Is(err, cli.ErrNeedAdmin) || !strings.HasPrefix(err.Error(), "cs2.exe is not running") || !strings.Contains(err.Error(), "Performance Log Users") {
		t.Errorf("err = %v", err)
	}
}
