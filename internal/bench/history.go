package bench

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/store"
)

// HistoryPoint is one session in the trend. A value that was not measured is null.
type HistoryPoint struct {
	ID          string    `json:"id"`
	Time        time.Time `json:"time"`
	Label       string    `json:"label,omitempty"`
	Group       string    `json:"group,omitempty"`
	Run         int       `json:"run,omitempty"`
	Source      string    `json:"source"`
	Process     string    `json:"process"`
	Seconds     *float64  `json:"seconds"`
	AvgFPS      *float64  `json:"avgFps"`
	P1FPS       *float64  `json:"p1Fps"`
	P01FPS      *float64  `json:"p01Fps"`
	Low1FPS     *float64  `json:"low1AvgFps"`
	Low01FPS    *float64  `json:"low01AvgFps"`
	StdMs       *float64  `json:"frameTimeStdMs"`
	Consistency *float64  `json:"consistencyPct"`
	CPUPct      *float64  `json:"cpuUtilAvgPct"`
	GPUPct      *float64  `json:"gpuUtilAvgPct"`
	RAMUsedMB   *float64  `json:"memUsedAvgMb"`
	Bottleneck  string    `json:"bottleneck"`
	App         string    `json:"app,omitempty"`
	CS2Build    string    `json:"cs2Build,omitempty"`
	GPU         string    `json:"gpu,omitempty"`
	Driver      string    `json:"driver,omitempty"`
	Windows     string    `json:"windows,omitempty"`
	Resolution  string    `json:"resolution,omitempty"`
}

// HistoryEvent is something that may explain a step in the trend.
type HistoryEvent struct {
	Time  time.Time `json:"time"`
	Kind  string    `json:"kind"` // optimization, change, update
	ID    string    `json:"id,omitempty"`
	Title string    `json:"title"`
	State string    `json:"state,omitempty"`
	// Before is the first session measured after the event, "" = none yet.
	Before string `json:"beforeSession,omitempty"`
}

// History is the result of benchmark history, oldest first.
type History struct {
	Sessions []HistoryPoint `json:"sessions"`
	Events   []HistoryEvent `json:"events"`
	Notes    []string       `json:"notes"`
}

func (h History) CSV() ([]string, [][]string) {
	f := func(v *float64) string {
		if v == nil {
			return ""
		}
		return strconvF(*v, 2)
	}
	var rows [][]string
	for _, p := range h.Sessions {
		rows = append(rows, []string{p.Time.Format(time.RFC3339), p.ID, p.Label, p.Source, f(p.AvgFPS), f(p.P1FPS), f(p.P01FPS), f(p.Low1FPS), f(p.Low01FPS), f(p.StdMs), f(p.Consistency),
			f(p.CPUPct), f(p.GPUPct), f(p.RAMUsedMB), p.Bottleneck, p.App, p.CS2Build, p.Driver, p.Resolution})
	}
	return []string{"time", "id", "label", "source", "avg_fps", "p1_fps", "p0.1_fps", "low1_avg_fps", "low0.1_avg_fps", "frametime_std_ms", "consistency_pct",
		"cpu_util_pct", "gpu_util_pct", "mem_used_mb", "bottleneck", "app", "cs2_build", "gpu_driver", "resolution"}, rows
}

// measuredValue is nil for NaN and 0: a stored null reads back as 0.
func measuredValue(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v == 0 {
		return nil
	}
	v = math.Round(v*100) / 100
	return &v
}

func historyPoint(s *Summary) HistoryPoint {
	m := s.Metrics
	p := HistoryPoint{ID: s.ID, Time: s.Started, Label: s.Label, Group: s.Group, Run: s.Run, Source: s.Source, Process: s.Process, Bottleneck: m.Bottleneck,
		Seconds: measuredValue(m.DurationS), AvgFPS: measuredValue(m.AvgFPS), P1FPS: measuredValue(m.P1FPS), P01FPS: measuredValue(m.P01FPS),
		Low1FPS: measuredValue(m.Low1AvgFPS), Low01FPS: measuredValue(m.Low01AvgFPS), StdMs: measuredValue(m.FrameTimeStd), Consistency: measuredValue(m.Consistency)}
	if t := s.Telemetry; t != nil {
		p.CPUPct, p.GPUPct, p.RAMUsedMB = measuredValue(t.CPUUtilAvg), measuredValue(t.GPUUtilAvg), measuredValue(t.MemUsedAvg)
	}
	if e := s.Env; e != nil {
		p.App, p.CS2Build, p.GPU, p.Driver, p.Windows, p.Resolution = e.App, e.CS2Build, e.GPU, e.Driver, e.Windows, e.Resolution
	}
	return p
}

func runHistory(c *cli.Ctx, args []string) error {
	fs := c.Flags("benchmark history", "Every session in time order, with the updates and the changes of this tool in between.")
	label := fs.String("label", "", "only runs with this label")
	process := fs.String("process", "cs2.exe", "only captures of this program, \"\" for all")
	limit := fs.Int("limit", 200, "the newest N sessions, 0 = all")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	ss, err := ListSummaries(c)
	if err != nil {
		return err
	}
	ss = slices.DeleteFunc(ss, func(s *Summary) bool {
		return (*label != "" && !strings.EqualFold(s.Label, *label)) || (*process != "" && !strings.EqualFold(s.Process, *process))
	})
	slices.SortStableFunc(ss, func(a, b *Summary) int { return a.Started.Compare(b.Started) })
	if *limit > 0 && len(ss) > *limit {
		ss = ss[len(ss)-*limit:]
	}
	h := History{Sessions: []HistoryPoint{}, Events: []HistoryEvent{}, Notes: []string{}}
	for _, s := range ss {
		h.Sessions = append(h.Sessions, historyPoint(s))
	}
	if len(ss) > 0 {
		h.addEvents(c)
	}
	return c.Emit(h, func() { renderHistory(c, h) })
}

func (h *History) addEvents(c *cli.Ctx) {
	h.addUpdates()
	inCycle, err := h.addCycles(c)
	if err != nil {
		h.Notes = append(h.Notes, "the optimisation cycles could not be read: "+err.Error())
	}
	if err := h.addJournal(c, inCycle); errors.Is(err, journal.ErrNotReadable) {
		h.Notes = append(h.Notes, "single changes of this tool are not in the list: "+err.Error())
	} else if err != nil {
		h.Notes = append(h.Notes, "the rollback journal could not be read: "+err.Error())
	}
	first := h.Sessions[0].Time
	h.Events = slices.DeleteFunc(h.Events, func(e HistoryEvent) bool { return e.Time.Before(first) })
	slices.SortStableFunc(h.Events, func(a, b HistoryEvent) int { return a.Time.Compare(b.Time) })
	for i, e := range h.Events {
		if k := slices.IndexFunc(h.Sessions, func(p HistoryPoint) bool { return !p.Time.Before(e.Time) }); k >= 0 {
			h.Events[i].Before = h.Sessions[k].ID
		}
	}
}

// addUpdates finds what the sessions themselves recorded: a new CS2 build, GPU
// driver, Windows build or version of this tool since the session before.
func (h *History) addUpdates() {
	fields := []struct {
		name string
		get  func(HistoryPoint) string
	}{
		{"CS2 build", func(p HistoryPoint) string { return p.CS2Build }},
		{"graphics card", func(p HistoryPoint) string { return p.GPU }},
		{"graphics driver", func(p HistoryPoint) string { return p.Driver }},
		{"Windows build", func(p HistoryPoint) string { return p.Windows }},
		{"cs2opt", func(p HistoryPoint) string { return p.App }},
	}
	for _, f := range fields {
		last := ""
		for _, p := range h.Sessions {
			v := f.get(p)
			if v != "" && last != "" && v != last {
				h.Events = append(h.Events, HistoryEvent{Time: p.Time, Kind: "update", Title: fmt.Sprintf("%s %s → %s", f.name, last, v)})
			}
			if v != "" {
				last = v
			}
		}
	}
}

// addCycles adds the applied sets of 'cs2opt optimize'. It returns the
// journal sessions they belong to.
func (h *History) addCycles(c *cli.Ctx) (map[string]bool, error) {
	in := map[string]bool{}
	st, err := c.History()
	if err != nil {
		return in, err
	}
	rs, _, err := st.List(store.KindOptimization)
	if err != nil {
		return in, err
	}
	// The newest record of a cycle is its current state.
	type cycle struct {
		ID, Profile, State, Advice, RollbackSession string
		Selected                                    []string
		AppliedAt                                   time.Time
	}
	seen := map[string]bool{}
	for i := len(rs) - 1; i >= 0; i-- {
		var cy cycle
		if rs[i].Type != "cycle" || rs[i].Decode(&cy) != nil || seen[cy.ID] {
			continue
		}
		seen[cy.ID], in[cy.RollbackSession] = true, true
		title := "optimisation profile " + cy.Profile
		if cy.Profile == "" {
			title = fmt.Sprintf("%d optimisations: %s", len(cy.Selected), strings.Join(cy.Selected, ", "))
		}
		state := cy.State
		if cy.Advice != "" && state == "verified" {
			state += ": " + cy.Advice
		}
		h.Events = append(h.Events, HistoryEvent{Time: cy.AppliedAt, Kind: "optimization", ID: cy.ID, Title: title, State: state})
	}
	return in, nil
}

func (h *History) addJournal(c *cli.Ctx, inCycle map[string]bool) error {
	st, err := c.Journal()
	if err != nil {
		return err
	}
	ss, _, err := st.AllSessions()
	if err != nil {
		return err
	}
	for _, s := range ss {
		if inCycle[s.ID] || len(s.Entries) == 0 {
			continue
		}
		back := 0
		for _, e := range s.Entries {
			if e.State == journal.Reverted {
				back++
			}
		}
		e := HistoryEvent{Time: s.Created, Kind: "change", ID: s.ID, Title: s.Command, State: "applied"}
		if back == len(s.Entries) {
			e.State = "rolled back"
		} else if back > 0 {
			e.State = "partly rolled back"
		}
		h.Events = append(h.Events, e)
	}
	return nil
}

func renderHistory(c *cli.Ctx, h History) {
	u := c.UI
	u.Header("Benchmark history")
	if len(h.Sessions) == 0 {
		u.Info("no benchmarks yet — run 'cs2opt benchmark run --label baseline --runs 5'")
		return
	}
	f := func(v *float64, prec int) string {
		if v == nil {
			return "-"
		}
		return strconvF(*v, prec)
	}
	var rows [][]string
	event := func(id string) {
		for _, e := range h.Events {
			if e.Before == id {
				rows = append(rows, []string{e.Time.Local().Format("2006-01-02 15:04"), "· " + e.Title, "", "", "", "", e.State})
			}
		}
	}
	for _, p := range h.Sessions {
		event(p.ID)
		name := p.Label
		if name == "" {
			name = p.ID
		}
		if p.Run > 0 {
			name += fmt.Sprintf(" #%d", p.Run)
		}
		rows = append(rows, []string{p.Time.Local().Format("2006-01-02 15:04"), name, f(p.AvgFPS, 1), f(p.P1FPS, 1), f(p.P01FPS, 1), f(p.Consistency, 1), p.Bottleneck})
	}
	event("")
	u.Table([]string{"TIME", "RUN / CHANGE", "AVG FPS", "P1", "P0.1", "EVEN %", "LIMIT / STATE"}, rows)
	for _, n := range h.Notes {
		u.Info("%s", n)
	}
}
