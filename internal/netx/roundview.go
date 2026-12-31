package netx

import (
	"fmt"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// roundView shows a running probe series: as live events for a front end and
// as redrawn graph lines or a progress bar in a terminal.
type roundView struct {
	c       *cli.Ctx
	targets []Target
	label   string
	total   int // 0 = until cancelled
	width   int
	graph   bool
	drawn   int
}

func newRoundView(c *cli.Ctx, targets []Target, title, label string, total, width int) *roundView {
	v := &roundView{c: c, targets: targets, label: label, total: total, width: width, graph: sys.Terminal(c)}
	if v.graph {
		c.UI.Header(title)
	}
	return v
}

func (v *roundView) round(round int, series [][]Sample, events []MonitorEvent) {
	e := liveRound(v.targets, series, round, v.total)
	e.Events = events
	v.c.UI.Live(e)
	if !v.graph {
		progress(v.c, v.label, round+1, v.total)
		return
	}
	lines := renderPlotFrame(v.targets, series, v.width)
	if v.drawn > 0 {
		fmt.Fprintf(v.c.UI.Out, "\x1b[%dA", v.drawn)
	}
	for _, l := range lines {
		fmt.Fprintf(v.c.UI.Out, "\r\x1b[2K%s\n", l)
	}
	v.drawn = len(lines)
}

// end leaves the line of a progress bar that was stopped early.
func (v *roundView) end() {
	if !v.graph && v.total > 0 && v.c.Err() != nil && !v.c.Opts.JSON && errTerminal() {
		fmt.Fprintln(v.c.UI.Err)
	}
}

// progress reports to a front end always, and to the console unless --json
// was asked for.
func progress(c *cli.Ctx, label string, done, total int) {
	if c.UI.Sink == nil && (c.Opts.JSON || c.UI.Quiet) {
		return
	}
	c.UI.Progress(label, done, total)
}
