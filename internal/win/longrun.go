package win

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// longStep is one external program that can run for minutes.
//
// core.ExecRunner starts children with CREATE_NO_WINDOW, so they have no
// part in our console and never see Ctrl+C themselves. Ctrl+C only cancels
// our context; the runner then terminates the direct child. Steps that must
// not be cut off run with a context that ignores the cancellation.
type longStep struct {
	Name string // "dism /RestoreHealth", also the journal target
	Exe  string
	Args []string
	// Uninterruptible steps are short or have no safe midpoint.
	Uninterruptible bool
}

// longResult is what is known after the program ended.
type longResult struct {
	Out       []byte
	ExitCode  int
	Cancelled bool
	Elapsed   time.Duration
	LogFile   string
	Progress  float64
	// Percent is false when the program printed no percentage.
	Percent bool
}

// runLong runs a step with live progress and a log file. It returns an error
// only when the program could not be started; a non-zero exit code and a
// cancellation are results.
func runLong(c *cli.Ctx, s longStep) (longResult, error) {
	var res longResult
	logw, logPath := openRunLog(c, s)
	if logw != nil {
		defer logw.Close()
		res.LogFile = logPath
	}
	start := time.Now()
	bar := newProgressLine(c, s.Name, start)
	var pmu sync.Mutex
	seen := func(text string) {
		if p, ok := LastPercent(text); ok {
			pmu.Lock()
			res.Progress, res.Percent = p, true
			pmu.Unlock()
			bar.Set(p)
		}
	}
	last := ""
	out := &lineStream{
		Line: func(l string) {
			seen(l)
			// Progress bars are redrawn many times: keep each text once.
			if l = strings.TrimRight(l, " \t"); l != "" && l != last && logw != nil {
				last = l
				fmt.Fprintf(logw, "%s  %s\n", time.Now().Format("15:04:05"), l)
			}
		},
		Partial: seen,
	}
	ctx := core.WithTimeout(c, core.TimeoutRepair)
	watch := make(chan struct{})
	if s.Uninterruptible {
		ctx = context.WithoutCancel(c)
		go func() {
			select {
			case <-c.Done():
				c.UI.Warn("%s cannot be stopped halfway: waiting for it to finish", s.Name)
			case <-watch:
			}
		}()
	}
	b, err := core.RunStreaming(ctx, c.Run, out, s.Exe, s.Args...)
	close(watch)
	out.Flush()
	bar.Stop()
	res.Out, res.Elapsed = b, time.Since(start)
	// The runner reports a terminated child as "exit 1": the context, not the
	// exit code, tells whether the user stopped it.
	res.Cancelled = err != nil && ctx.Err() != nil
	var ee *core.ExecError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		res.ExitCode = ee.ExitCode
	case res.Cancelled:
		res.ExitCode = -1
	case errors.Is(err, core.ErrNotFound):
		return res, fmt.Errorf("%s: %w — it ships with Windows; run cs2opt from a 64-bit terminal", s.Exe, err)
	default:
		return res, err
	}
	if logw != nil {
		end := fmt.Sprintf("exit code %d (0x%08X)", res.ExitCode, uint32(res.ExitCode))
		if res.Cancelled {
			end = "stopped by the user"
		}
		fmt.Fprintf(logw, "%s  -- %s after %s\n", time.Now().Format("15:04:05"), end, res.Elapsed.Round(time.Second))
	}
	return res, nil
}

// openRunLog creates Data\logs\<step>-<time>-<random>.log. The random name is
// created exclusively: the folder is user-writable while cs2opt is elevated,
// so a file planted at a guessable name must never be followed.
func openRunLog(c *cli.Ctx, s longStep) (*os.File, string) {
	dir, err := c.Paths.Sub("logs")
	if err != nil {
		c.UI.Warn("no run log: %v", err)
		return nil, ""
	}
	name := strings.NewReplacer(" ", "-", "/", "").Replace(strings.ToLower(s.Name))
	f, err := os.CreateTemp(dir, name+"-"+time.Now().Format("20060102-150405")+"-*.log")
	if err != nil {
		c.UI.Warn("no run log: %v", err)
		return nil, ""
	}
	fmt.Fprintf(f, "%s  %s %s\n", time.Now().Format(time.RFC3339), s.Exe, strings.Join(s.Args, " "))
	return f, f.Name()
}

// lineStream turns raw console output that arrives in arbitrary chunks into
// decoded lines. sfc.exe writes UTF-16LE, the others the OEM code page; both
// redraw progress with \r.
type lineStream struct {
	Line    func(string) // completed line (ended by \r or \n)
	Partial func(string) // unfinished line, for progress text without \r yet

	mode  int // 0 undecided, 1 bytes, 2 UTF-16LE
	carry []byte
	raw   []byte
	wide  []uint16
}

func (l *lineStream) Write(p []byte) (int, error) {
	l.feed(p, false)
	return len(p), nil
}

// Flush delivers what is left when the program ended.
func (l *lineStream) Flush() {
	l.feed(nil, true)
	l.endLine()
}

func (l *lineStream) feed(p []byte, final bool) {
	b := append(l.carry, p...)
	l.carry = nil
	if l.mode == 0 {
		// Two bytes decide: console text never starts with a NUL pair, and
		// the first characters of sfc.exe's output are ASCII (\r\n).
		if len(b) < 2 && !final {
			l.carry = b
			return
		}
		l.mode = 1
		if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
			l.mode, b = 2, b[2:]
		} else if len(b) >= 2 && b[0] != 0 && b[1] == 0 {
			l.mode = 2
		}
	}
	if l.mode == 1 {
		for _, x := range b {
			if x == '\r' || x == '\n' {
				l.endLine()
				continue
			}
			l.raw = append(l.raw, x)
		}
	} else {
		n := len(b) &^ 1
		if n < len(b) {
			l.carry = append([]byte(nil), b[n:]...)
		}
		for i := 0; i < n; i += 2 {
			x := uint16(b[i]) | uint16(b[i+1])<<8
			if x == '\r' || x == '\n' {
				l.endLine()
				continue
			}
			l.wide = append(l.wide, x)
		}
	}
	if l.Partial != nil {
		if t := l.pending(); t != "" {
			l.Partial(t)
		}
	}
}

func (l *lineStream) pending() string {
	if l.mode == 2 {
		return string(utf16.Decode(l.wide))
	}
	return decodeOEM(l.raw)
}

func (l *lineStream) endLine() {
	t := l.pending()
	l.raw, l.wide = nil, nil
	if t != "" && l.Line != nil {
		l.Line(t)
	}
}

func decodeOEM(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	return oemToString(b)
}

// progressLine shows percentage and elapsed time of one running step. On a
// terminal one line is redrawn; otherwise a line is printed for every tenth
// of progress and every few minutes, so a redirected log shows life too.
type progressLine struct {
	c     *cli.Ctx
	label string
	start time.Time
	tty   bool
	stop  chan struct{}
	done  chan struct{}

	mu    sync.Mutex
	pct   float64
	has   bool
	tenth int
}

const quietBeat = 2 * time.Minute

func newProgressLine(c *cli.Ctx, label string, start time.Time) *progressLine {
	p := &progressLine{c: c, label: label, start: start, stop: make(chan struct{}), done: make(chan struct{}),
		tty: c.UI.Err == io.Writer(os.Stderr) && core.IsTerminal(os.Stderr)}
	if c.UI.Quiet {
		close(p.done)
		return p
	}
	go p.loop()
	return p
}

func (p *progressLine) loop() {
	defer close(p.done)
	every := quietBeat
	if p.tty {
		every = 250 * time.Millisecond
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-p.stop:
			if p.tty {
				fmt.Fprint(p.c.UI.Err, "\r\x1b[2K")
			}
			return
		case <-t.C:
			if p.tty {
				fmt.Fprintf(p.c.UI.Err, "\r\x1b[2K%s", p.text())
			} else {
				p.c.UI.Info("%s", p.text())
			}
		}
	}
}

func (p *progressLine) text() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	el := time.Since(p.start).Round(time.Second)
	if !p.has {
		return fmt.Sprintf("%s: running, no percentage reported yet (%s elapsed, Ctrl+C to stop)", p.label, el)
	}
	const width = 24
	fill := min(int(p.pct*width/100), width)
	return fmt.Sprintf("%s %s%s %5.1f%% (%s elapsed)", p.label, strings.Repeat("█", fill), strings.Repeat("░", width-fill), p.pct, el)
}

// Set records a percentage.
func (p *progressLine) Set(v float64) {
	if p.c.UI.Sink != nil {
		p.c.UI.Sink(core.Event{Kind: "progress", Text: p.label, Done: int(v), Total: 100})
	}
	p.mu.Lock()
	p.pct, p.has = v, true
	tenth := int(v / 10)
	say := !p.tty && tenth > p.tenth
	if say {
		p.tenth = tenth
	}
	p.mu.Unlock()
	if say {
		p.c.UI.Info("%s", p.text())
	}
}

// Stop removes the line.
func (p *progressLine) Stop() {
	close(p.stop)
	<-p.done
}
