package bench

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/live"
)

func init() { live.Register(live.Source{Name: "benchmark", Run: runFPSSource}) }

// csvTail reads the CSV PresentMon is still writing. PresentMon opens it for
// shared reading and its buffer is a few KB, so at the frame rates of CS2 new
// rows arrive several times a second. Reading it costs the game nothing.
type csvTail struct {
	path   string
	off    int64
	rest   []byte
	header *frameHeader
}

// next returns the average FPS of the frames written since the last call, for
// the swap chain with the most of them. ok is false when there are too few.
func (t *csvTail) next() (fps float64, frames int, ok bool) {
	f, err := os.Open(t.path)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	if _, err := f.Seek(t.off, io.SeekStart); err != nil {
		return 0, 0, false
	}
	b, err := io.ReadAll(io.LimitReader(f, 16<<20))
	if err != nil || len(b) == 0 {
		return 0, 0, false
	}
	t.off += int64(len(b))
	b = append(t.rest, b...)
	end := bytes.LastIndexByte(b, '\n') + 1
	t.rest = append([]byte(nil), b[end:]...) // the line that is still being written
	b = b[:end]
	if t.header == nil {
		b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
		h, err := findHeader(b)
		if err != nil {
			return 0, 0, false
		}
		t.header, b = h, h.rows
	}
	type chain struct {
		n  int
		ms float64
	}
	chains := map[string]*chain{}
	r := csv.NewReader(bytes.NewReader(b))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rec) < t.header.width || !realFrameTypes[t.header.field(rec, "type")] {
			continue
		}
		ms := t.header.frameTime(rec)
		if !(ms > 0) {
			continue
		}
		k := t.header.field(rec, "swap")
		if chains[k] == nil {
			chains[k] = &chain{}
		}
		chains[k].n++
		chains[k].ms += ms
	}
	best := &chain{}
	for _, x := range chains {
		if x.n > best.n {
			best = x
		}
	}
	if best.n < 2 || best.ms <= 0 {
		return 0, best.n, false
	}
	return float64(best.n) * 1000 / best.ms, best.n, true
}

// LiveSample is what a running capture tells the window every second.
type LiveSample struct {
	Phase    string   `json:"phase"` // pause (between runs, Seconds long), waiting (the --delay), recording, finishing
	Run      int      `json:"run"`
	Runs     int      `json:"runs"`
	ElapsedS float64  `json:"elapsedS"` // of the recording
	Seconds  int      `json:"seconds"`  // length of the recording
	FPS      *float64 `json:"fps"`      // average of the last second, read from PresentMon; null = no frame yet
	Frames   int      `json:"frames"`   // recorded so far
	Note     string   `json:"note,omitempty"`
}

// liveEvery is shortened in tests.
var liveEvery = time.Second

// watchCapture reports a running capture until stop is called.
func watchCapture(c *cli.Ctx, csvPath string, run, runs, seconds, delay int) (stop func()) {
	ctx, cancel := context.WithCancel(c)
	done := make(chan struct{})
	started := time.Now()
	label := fmt.Sprintf("run %d/%d", run, runs)
	go func() {
		defer close(done)
		t := time.NewTicker(liveEvery)
		defer t.Stop()
		tail := &csvTail{path: csvPath}
		frames, last := 0, time.Time{}
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			s := LiveSample{Phase: "waiting", Run: run, Runs: runs, Seconds: seconds}
			if at := time.Since(started).Seconds() - float64(delay); at >= 0 {
				s.Phase, s.ElapsedS = "recording", math.Round(min(at, float64(seconds))*10)/10
				if at > float64(seconds) {
					s.Phase = "finishing"
				}
			}
			fps, n, ok := tail.next()
			frames += n
			s.Frames = frames
			switch {
			case ok:
				v := math.Round(fps*10) / 10
				s.FPS, last = &v, time.Now()
			case s.Phase == "recording" && s.ElapsedS > 3 && time.Since(last) > 3*time.Second:
				s.Note = "PresentMon sees no frames: is the game in the foreground and past the loading screen?"
			}
			c.UI.Live(s)
			if c.UI.Sink != nil { // a console already shows the spinner on this line
				c.UI.Progress(label, int(s.ElapsedS), seconds)
			}
		}
	}()
	return func() { cancel(); <-done }
}

// fpsNote is the key under which the dashboard finds why there is no FPS value.
const fpsNote = "game.fps"

// runFPSSource gives the dashboard the FPS of a capture that is running now,
// also one that another process of this tool started (the elevated helper, or
// 'benchmark start'). Without a capture nobody can know the FPS from outside
// the game, and the note says so.
func runFPSSource(ctx context.Context, c *cli.Ctx, update func(func(*live.Snapshot))) {
	var tail *csvTail
	last := time.Time{}
	t := time.NewTicker(liveEvery)
	defer t.Stop()
	for {
		path := runningCapture(c)
		switch {
		case path == "":
			tail = nil
		case tail == nil || tail.path != path:
			tail = &csvTail{path: path}
			tail.next() // skip what was recorded before the window opened
		}
		note := "shown only while a benchmark records"
		if tail != nil {
			if fps, _, ok := tail.next(); ok {
				last = time.Now()
				v := math.Round(fps*10) / 10
				update(func(s *live.Snapshot) { s.Game.FPS = &v; delete(s.Notes, fpsNote) })
			}
			note = "a benchmark records, but no frames arrive"
		}
		if tail == nil || time.Since(last) > 3*liveEvery {
			update(func(s *live.Snapshot) { s.Game.FPS = nil; s.Notes[fpsNote] = note })
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// runningCapture is the CSV of the newest session that has no result yet and
// whose file changed in the last minute (an older one was interrupted).
func runningCapture(c *cli.Ctx) string {
	ents, err := os.ReadDir(benchRoot(c))
	if err != nil {
		return ""
	}
	newest := ""
	for _, e := range ents {
		if e.IsDir() && idRe.MatchString(e.Name()) && e.Name() > newest {
			newest = e.Name()
		}
	}
	if newest == "" {
		return ""
	}
	dir := filepath.Join(benchRoot(c), newest)
	if fileExists(filepath.Join(dir, "summary.json")) {
		return ""
	}
	p := filepath.Join(dir, "presentmon.csv")
	f, err := os.Open(p) // the folder entry of an open file is out of date, the handle is not
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || time.Since(st.ModTime()) > time.Minute {
		return ""
	}
	return p
}

// notRunning is the early answer of every capture command: everything that is
// missing at once, not one thing after the other.
func notRunning(c *cli.Ctx, process string) error {
	msg := process + " is not running — start CS2 (load a map) first, or use --process NAME for another game"
	var also []string
	_, _, err := Locate(c)
	if err != nil {
		also = append(also, err.Error())
	}
	if ok, why := accessText(c); !ok {
		also = append(also, "PresentMon "+why)
	}
	if len(also) > 0 {
		msg += ". Also missing: " + strings.Join(also, "; ")
	}
	if errors.Is(err, ErrNoPresentMon) {
		return missing{msg, err}
	}
	return errors.New(msg)
}

type missing struct {
	text string
	err  error
}

func (m missing) Error() string { return m.text }
func (m missing) Unwrap() error { return m.err }
