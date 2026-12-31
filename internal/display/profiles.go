package display

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// ZOWIE's own pages, read on 2026-12-31.
const (
	srcBars    = "https://zowie.benq.com/en-us/knowledge/monitor/black-bars.html"
	srcDyAcFAQ = "https://zowie.benq.com/en-us/support/products/monitor/xl2546k/faq.html"
)

// ZowieModel is one monitor with the data from its product page.
type ZowieModel struct {
	Model  string `json:"model"`
	MaxHz  int    `json:"maxHz"`
	DyAc   string `json:"dyac"` // "" = none
	Source string `json:"source"`
}

// zowieModels: every line is from a product page of ZOWIE. All of them have a
// 1920x1080 panel. XL2411K and XL2540K are from the comparison table there.
var zowieModels = []ZowieModel{
	{"XL2411K", 144, "DyAc", "https://zowie.benq.com/en-ap/monitor/xl2546k.html"},
	{"XL2540K", 240, "", "https://zowie.benq.com/en-ap/monitor/xl2546k.html"},
	{"XL2546K", 240, "DyAc+", "https://zowie.benq.com/en-ap/monitor/xl2546k.html"},
	{"XL2546X", 240, "DyAc 2", "https://zowie.benq.com/en-ap/monitor/xl2546x.html"},
	{"XL2546X+", 280, "DyAc 2", "https://zowie.benq.com/en-us/monitor/xl2546x-plus.html"},
	{"XL2566K", 360, "DyAc+", "https://zowie.benq.com/en-ap/monitor/xl2566k.html"},
	{"XL2566X+", 400, "DyAc 2", "https://zowie.benq.com/en-us/monitor/xl2566x-plus.html"},
	{"XL2586X", 540, "DyAc 2", "https://zowie.benq.com/en-ap/monitor/xl2586x.html"},
	{"XL2586X+", 600, "DyAc 2", "https://zowie.benq.com/en-us/monitor/xl2586x-plus.html"},
}

// Step is one thing to do.
type Step struct {
	Title string `json:"title"`
	// Command is a cs2opt command line without "cs2opt" and without --apply.
	Command string `json:"command,omitempty"`
	// SetByHand: no program can do this. Where says how.
	SetByHand bool     `json:"setByHand"`
	Where     string   `json:"where,omitempty"`
	Why       string   `json:"why,omitempty"`
	Optional  bool     `json:"optional,omitempty"`
	Sources   []string `json:"sources,omitempty"`
}

// MonitorProfile is a setup for competitive play.
type MonitorProfile struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	// Fits says if the connected monitor can do it; Reason says why.
	Fits   bool   `json:"fits"`
	Reason string `json:"reason"`
	Steps  []Step `json:"steps,omitempty"`

	size    Size   // zero = the monitor's own resolution
	scaling string // word of display scaling set
	zowie   bool
}

func monitorProfiles() []MonitorProfile {
	return []MonitorProfile{
		{ID: "black-bars-1024x768", Title: "1024x768 with black bars", Summary: "4:3, fewest pixels; the picture keeps its shape", size: Size{1024, 768}, scaling: "black-bars"},
		{ID: "black-bars-1280x960", Title: "1280x960 with black bars", Summary: "4:3, sharper than 1024x768; the picture keeps its shape", size: Size{1280, 960}, scaling: "black-bars"},
		{ID: "stretched-1024x768", Title: "1024x768 stretched", Summary: "4:3 pulled over the whole screen: players look wider, and move faster over the screen", size: Size{1024, 768}, scaling: "stretched"},
		{ID: "stretched-1280x960", Title: "1280x960 stretched", Summary: "4:3 pulled over the whole screen: players look wider, and move faster over the screen", size: Size{1280, 960}, scaling: "stretched"},
		{ID: "native", Title: "The monitor's own resolution", Summary: "Sharp picture and the widest view; the most work for the graphics card"},
		{ID: "zowie", Title: "ZOWIE monitor menu", Summary: "Checklist for the menu of a ZOWIE monitor: DyAc, Black eQualizer, Color Vibrance", zowie: true},
	}
}

// MonitorGuess is what the EDID tells about the connected monitor.
type MonitorGuess struct {
	Monitor int    `json:"monitor"`
	Name    string `json:"name"`
	Zowie   bool   `json:"zowie"`
	MaxHz   int    `json:"maxHz"`
	// Possible are the known ZOWIE models with this highest refresh rate. The
	// EDID of these monitors names only the series ("ZOWIE XL LCD").
	Possible []ZowieModel `json:"possibleModels,omitempty"`
	Note     string       `json:"note"`
}

func guessMonitor(m MonitorModes, d Display) MonitorGuess {
	g := MonitorGuess{Monitor: m.Monitor, Name: m.Name, MaxHz: m.MaxHz}
	up := strings.ToUpper(m.Name + " " + d.Model)
	g.Zowie = strings.Contains(up, "ZOWIE")
	if !g.Zowie {
		g.Note = "This is not a ZOWIE monitor (it calls itself \"" + m.Name + "\"). The ZOWIE checklist does not apply."
		if d.Maker == "BNQ" {
			g.Note = "This is a BenQ monitor, but it does not call itself ZOWIE. The ZOWIE checklist may not apply."
		}
		return g
	}
	for _, z := range zowieModels {
		named := strings.Contains(up+" ", z.Model+" ")
		if named {
			g.Possible = []ZowieModel{z}
			break
		}
		if z.MaxHz == m.MaxHz {
			g.Possible = append(g.Possible, z)
		}
	}
	switch len(g.Possible) {
	case 0:
		g.Note = fmt.Sprintf("A ZOWIE monitor. Its highest rate here is %d Hz, which fits none of the known models: check cable, input and driver, and the model name on its back.", m.MaxHz)
	default:
		var n []string
		for _, z := range g.Possible {
			n = append(n, z.Model)
		}
		g.Note = fmt.Sprintf("A ZOWIE monitor with up to %d Hz: %s fits. The model name is on its back.", m.MaxHz, strings.Join(n, " or "))
	}
	return g
}

// fill works out the steps for one monitor (pure).
func (p MonitorProfile) fill(m MonitorModes, s ScalingState, g MonitorGuess) MonitorProfile {
	if p.zowie {
		p.Fits, p.Reason, p.Steps = g.Zowie, g.Note, zowieSteps(m, g)
		return p
	}
	size := p.size
	if !size.known() {
		size = m.Native
	}
	var hz int
	for _, r := range m.Resolutions {
		if r.Size == size {
			hz = r.MaxHz
		}
	}
	switch {
	case hz == 0:
		p.Reason = fmt.Sprintf("%s does not offer %s. %s", m.Name, size, customResolution)
	case hz < m.MaxHz:
		p.Fits, p.Reason = true, fmt.Sprintf("%s offers %s with at most %d Hz (%d Hz at other resolutions).", m.Name, size, hz, m.MaxHz)
	default:
		p.Fits, p.Reason = true, fmt.Sprintf("%s offers %s with %d Hz, its highest rate.", m.Name, size, hz)
	}
	if p.Fits && size.sameAspect(m.Native) && p.scaling != "" {
		p.Fits, p.Reason = false, fmt.Sprintf("%s has the same shape as %s: there would be no difference.", m.Name, size)
	}
	mon := " --monitor " + strconv.Itoa(m.Monitor)
	if m.Current.RefreshHz < m.MaxHzNow {
		p.Steps = append(p.Steps, Step{Title: fmt.Sprintf("Windows desktop: %d Hz", m.MaxHzNow), Command: fmt.Sprintf("display mode set --refresh %d%s", m.MaxHzNow, mon),
			Why: fmt.Sprintf("The desktop runs at %d Hz now.", m.Current.RefreshHz)})
	}
	if p.scaling != "" {
		why := "Decides how the smaller picture fills the screen."
		if s.NVIDIAResult != "" {
			why += " NVIDIA's own setting for this monitor gives: " + s.NVIDIAResult + "."
		}
		p.Steps = append(p.Steps, Step{Title: "Scaling: " + p.scaling, Command: "display scaling set --mode " + p.scaling + mon, Why: why})
	}
	cs2 := fmt.Sprintf("cs2 resolution set --width %d --height %d --mode fullscreen", size.Width, size.Height)
	p.Steps = append(p.Steps, Step{Title: "CS2: " + size.String() + ", fullscreen", Command: cs2, Why: "Only exclusive fullscreen changes the signal to the monitor. CS2 must be closed."})
	if p.scaling != "" {
		menu, panel := "Aspect", "Aspect ratio"
		if p.scaling == "stretched" {
			menu, panel = "Full", "Full-screen"
		}
		if s.ControlPanel != "" {
			p.Steps = append(p.Steps, Step{Title: "If the game looks different: the driver's own setting", SetByHand: true, Optional: true, Where: s.ControlPanel + ". Choose: " + panel,
				Why: "The driver's setting wins over Windows."})
		}
		if g.Zowie {
			p.Steps = append(p.Steps, Step{Title: "Or let the monitor scale", SetByHand: true, Optional: true, Where: "Driver: perform scaling on Display. Monitor menu › Display › Display Mode: " + menu,
				Why: "Another way to the same picture.", Sources: []string{srcBars}})
		}
	}
	return p
}

func zowieSteps(m MonitorModes, g MonitorGuess) []Step {
	steps := []Step{}
	if m.Current.RefreshHz < m.MaxHzNow {
		steps = append(steps, Step{Title: fmt.Sprintf("Windows desktop: %d Hz", m.MaxHzNow), Command: fmt.Sprintf("display mode set --refresh %d --monitor %d", m.MaxHzNow, m.Monitor),
			Why: fmt.Sprintf("The desktop runs at %d Hz now.", m.Current.RefreshHz)})
	}
	dyac := Step{Title: "DyAc: try it on", SetByHand: true, Where: "Monitor menu: DyAc, DyAc+ or DyAc 2 (name depends on the model)",
		Why:     "Shows moving things with less blur by switching the backlight. Needs at least 100 Hz, and turns variable refresh rate (G-SYNC, FreeSync) off. Whether you like it is a matter of taste.",
		Sources: []string{srcDyAcFAQ}}
	none := len(g.Possible) > 0
	for _, z := range g.Possible {
		none = none && z.DyAc == ""
	}
	if none {
		dyac.Title, dyac.Optional = "DyAc: this model has none", true
	}
	return append(steps, dyac,
		Step{Title: "Black eQualizer: only as high as you need", SetByHand: true, Where: "Monitor menu: Black eQualizer", Why: "Makes dark places brighter without changing bright ones. Too much looks washed out.", Sources: modelSources(g)},
		Step{Title: "Color Vibrance: as you like", SetByHand: true, Where: "Monitor menu: Color Vibrance", Why: "Stronger or weaker colours. Taste, no effect on speed.", Sources: modelSources(g)},
		Step{Title: "No custom resolution or overclock without need", SetByHand: true, Optional: true, Where: "NVIDIA Control Panel or AMD Software",
			Why: "ZOWIE warns that a custom resolution or refresh rate may damage the monitor and end the warranty.", Sources: []string{srcDyAcFAQ}})
}

func modelSources(g MonitorGuess) []string {
	var out []string
	for _, z := range g.Possible {
		out = append(out, z.Source)
	}
	return out
}

// ProfileReport is the result of display profiles and display profile show.
type ProfileReport struct {
	Monitor  *MonitorGuess    `json:"monitor"` // nil: no monitor could be read
	Profiles []MonitorProfile `json:"profiles"`
	Notes    []string         `json:"notes"`
}

func profileReport(c *cli.Ctx, monitor int) (ProfileReport, error) {
	ms, ss, ds, err := monitorModes()
	if err != nil {
		return ProfileReport{}, err
	}
	var ids []MonitorID
	if err := core.PowerShellJSON(c, c.Run, wmiScript, &ids); err != nil {
		c.Log.Debug("WmiMonitorID failed", "err", err.Error())
	}
	Attach(ds, ids)
	s, err := pickMonitor(ss, monitor)
	if err != nil {
		return ProfileReport{}, err
	}
	rep := ProfileReport{Notes: []string{"Steps marked \"set by hand\" are in the monitor's or the driver's own menu. No program can set or check them.",
		"No profile promises more FPS: measure it with cs2opt bench."}}
	for i, m := range ms {
		if m.Monitor != s.Monitor {
			continue
		}
		g := guessMonitor(m, ds[i])
		rep.Monitor = &g
		for _, p := range monitorProfiles() {
			rep.Profiles = append(rep.Profiles, p.fill(m, s, g))
		}
	}
	return rep, nil
}

func runProfiles(c *cli.Ctx, args []string) error {
	fs := c.Flags("display profiles", "Read-only. Setups for competitive play, and whether the connected monitor can do them.")
	mon := fs.Int("monitor", 0, "monitor number from display scaling (0 = primary)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	rep, err := profileReport(c, *mon)
	if err != nil {
		return err
	}
	for i := range rep.Profiles {
		rep.Profiles[i].Steps = nil // display profile show has them
	}
	return c.Emit(rep, func() {
		u := c.UI
		u.Header("Display profiles")
		if rep.Monitor != nil {
			u.Info("%s", rep.Monitor.Note)
		}
		var rows [][]string
		for _, p := range rep.Profiles {
			fit := u.Green("yes")
			if !p.Fits {
				fit = u.Yellow("no")
			}
			rows = append(rows, []string{p.ID, p.Title, fit, p.Reason})
		}
		u.Table([]string{"ID", "PROFILE", "FITS", "WHY"}, rows)
		u.Info("steps: cs2opt display profile show <id>")
	})
}

func runProfileShow(c *cli.Ctx, args []string) error {
	fs := c.Flags("display profile show", "Read-only. The steps of one profile for the connected monitor.\nUsage: cs2opt display profile show <id>")
	mon := fs.Int("monitor", 0, "monitor number from display scaling (0 = primary)")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("%w: give one profile id (see cs2opt display profiles)", cli.ErrUsage)
	}
	rep, err := profileReport(c, *mon)
	if err != nil {
		return err
	}
	var ids []string
	for _, p := range rep.Profiles {
		ids = append(ids, p.ID)
		if !strings.EqualFold(p.ID, fs.Arg(0)) {
			continue
		}
		rep.Profiles = []MonitorProfile{p}
		return c.Emit(rep, func() {
			u := c.UI
			u.Header(p.Title)
			u.Info("%s", p.Summary)
			if p.Fits {
				u.OK("%s", p.Reason)
			} else {
				u.Warn("%s", p.Reason)
			}
			for i, s := range p.Steps {
				title := s.Title
				if s.Optional {
					title += " (optional)"
				}
				u.Printf("\n%d. %s\n", i+1, u.Bold(title))
				if s.Command != "" {
					u.Printf("   cs2opt %s --apply\n", s.Command)
				}
				if s.SetByHand {
					u.Printf("   %s %s\n", u.Yellow("[set by hand]"), s.Where)
				}
				if s.Why != "" {
					u.Printf("   %s\n", u.Dim(s.Why))
				}
			}
			for _, n := range rep.Notes {
				u.Info("%s", n)
			}
		})
	}
	return fmt.Errorf("%w: no profile %q; known: %s", cli.ErrUsage, fs.Arg(0), strings.Join(ids, ", "))
}
