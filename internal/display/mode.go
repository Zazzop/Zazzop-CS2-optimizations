package display

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// Resolution is one resolution with everything Windows offers for it.
type Resolution struct {
	Size
	Aspect  string `json:"aspect"`
	RatesHz []int  `json:"ratesHz"`
	MaxHz   int    `json:"maxHz"`
}

// MonitorModes are the modes of one monitor.
type MonitorModes struct {
	Monitor     int          `json:"monitor"`
	Name        string       `json:"name"`
	Device      string       `json:"device"`
	Primary     bool         `json:"primary"`
	Current     Mode         `json:"current"`
	Native      Size         `json:"native"`
	MaxHz       int          `json:"maxHz"`          // at any resolution
	MaxHzNow    int          `json:"maxHzAtCurrent"` // at the current one
	Resolutions []Resolution `json:"resolutions"`
}

// ModeReport is the result of display mode.
type ModeReport struct {
	Monitors []MonitorModes `json:"monitors"`
	Notes    []string       `json:"notes"`
}

// CSV implements the table export.
func (r ModeReport) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, m := range r.Monitors {
		for _, x := range m.Resolutions {
			rows = append(rows, []string{strconv.Itoa(m.Monitor), m.Name, strconv.Itoa(x.Width), strconv.Itoa(x.Height), x.Aspect, strconv.Itoa(x.MaxHz), joinInts(x.RatesHz)})
		}
	}
	return []string{"monitor", "name", "width", "height", "aspect", "max_hz", "rates_hz"}, rows
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = strconv.Itoa(x)
	}
	return strings.Join(s, " ")
}

// Aspect names the shape of a resolution.
func Aspect(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	r := float64(w) / float64(h)
	for _, a := range []struct {
		name string
		r    float64
	}{{"5:4", 5. / 4}, {"4:3", 4. / 3}, {"3:2", 3. / 2}, {"16:10", 1.6}, {"16:9", 16. / 9}, {"21:9", 64. / 27}, {"21:9", 43. / 18}, {"32:9", 32. / 9}} {
		if math.Abs(r/a.r-1) < 0.01 {
			return a.name
		}
	}
	return fmt.Sprintf("%.2f:1", r)
}

const modeBits = 32 // CS2 and the Windows desktop use 32-bit colour

func resolutions(ms []Mode) []Resolution {
	seen := map[Size]bool{}
	var out []Resolution
	for _, m := range ms {
		s := Size{m.Width, m.Height}
		if seen[s] {
			continue
		}
		seen[s] = true
		if r := RefreshRates(ms, s.Width, s.Height); len(r) > 0 {
			out = append(out, Resolution{s, Aspect(s.Width, s.Height), r, r[len(r)-1]})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return a.Width*a.Height > b.Width*b.Height || a.Width*a.Height == b.Width*b.Height && a.Width > b.Width
	})
	return out
}

func monitorModes() ([]MonitorModes, []ScalingState, []Display, error) {
	ss, err := scalingStates()
	if err != nil {
		return nil, nil, nil, err
	}
	all, err := api.Displays()
	if err != nil {
		return nil, nil, nil, err
	}
	var out []MonitorModes
	var ds []Display
	for _, s := range ss {
		for _, d := range all {
			if !strings.EqualFold(d.Device, s.Device) {
				continue
			}
			m := MonitorModes{Monitor: s.Monitor, Name: s.Name, Device: s.Device, Primary: s.Primary, Current: d.Current, Native: s.Native, Resolutions: resolutions(d.Modes)}
			m.MaxHz, _ = MaxMode(d.Modes)
			if r := RefreshRates(d.Modes, d.Current.Width, d.Current.Height); len(r) > 0 {
				m.MaxHzNow = r[len(r)-1]
			}
			out, ds = append(out, m), append(ds, d)
		}
	}
	return out, ss, ds, nil
}

const customResolution = "A resolution that is not in the list needs a custom resolution: NVIDIA Control Panel › Change resolution › Customize, or AMD Software › Settings › Display › Custom Resolutions. This app does not create one: a mode the monitor cannot show may damage it, and some makers (ZOWIE) then end the warranty."

func runMode(c *cli.Ctx, args []string) error {
	fs := c.Flags("display mode", "Read-only. All resolutions Windows offers for each monitor, with the highest refresh rate of each.")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	ms, _, _, err := monitorModes()
	if err != nil {
		return err
	}
	rep := ModeReport{Monitors: ms, Notes: []string{customResolution}}
	return c.Emit(rep, func() {
		u := c.UI
		for _, m := range ms {
			title := fmt.Sprintf("Monitor %d: %s", m.Monitor, m.Name)
			if m.Primary {
				title += " (primary)"
			}
			u.Header(title)
			u.KV([][2]string{{"Now", m.Current.String()}, {"Highest here", fmt.Sprintf("%d Hz", m.MaxHzNow)}, {"Highest at any resolution", fmt.Sprintf("%d Hz", m.MaxHz)}})
			var rows [][]string
			for _, r := range m.Resolutions {
				rows = append(rows, []string{r.Size.String(), r.Aspect, strconv.Itoa(r.MaxHz), joinInts(r.RatesHz)})
			}
			u.Table([]string{"RESOLUTION", "SHAPE", "MAX HZ", "ALL HZ"}, rows)
		}
		u.Info("%s", customResolution)
	})
}

// ModeSetResult is the result of display mode set --apply.
type ModeSetResult struct {
	Monitor int    `json:"monitor"`
	Name    string `json:"name"`
	Wanted  Mode   `json:"wanted"`
	Now     Mode   `json:"now"`
	Outcome
	Notes []string `json:"notes,omitempty"`
}

// chooseMode checks a wish against the modes of the monitor. hz 0 = highest.
func chooseMode(ms []Mode, w, h, hz int) (Mode, error) {
	r := RefreshRates(ms, w, h)
	if len(r) == 0 {
		return Mode{}, fmt.Errorf("the monitor does not offer %dx%d (see cs2opt display mode). %s", w, h, customResolution)
	}
	if hz == 0 {
		hz = r[len(r)-1]
	}
	for _, x := range r {
		if x == hz {
			return Mode{Width: w, Height: h, RefreshHz: hz, BitsPerPixel: modeBits}, nil
		}
	}
	return Mode{}, fmt.Errorf("the monitor does not offer %d Hz at %dx%d; possible: %s", hz, w, h, joinInts(r))
}

func runModeSet(c *cli.Ctx, args []string) error {
	fs := c.Flags("display mode set", "Sets resolution and refresh rate of the Windows desktop.\nThe old mode comes back by itself when you do not confirm the new one (cs2opt display mode keep).")
	w := fs.Int("width", 0, "width in pixels (0 = as now)")
	h := fs.Int("height", 0, "height in pixels (0 = as now)")
	hz := fs.Int("refresh", 0, "refresh rate in Hz (0 = the highest for this resolution)")
	mon := fs.Int("monitor", 0, "monitor number from display mode (0 = primary)")
	wait := confirmFlag(fs)
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if (*w == 0) != (*h == 0) || *w < 0 || *h < 0 || *hz < 0 {
		return fmt.Errorf("%w: give --width and --height together, or none of them", cli.ErrUsage)
	}
	if err := checkConfirm(*wait); err != nil {
		return err
	}
	_, ss, ds, err := monitorModes()
	if err != nil {
		return err
	}
	m, err := pickMonitor(ss, *mon)
	if err != nil {
		return err
	}
	var d Display
	for _, x := range ds {
		if strings.EqualFold(x.Device, m.Device) {
			d = x
		}
	}
	if *w == 0 {
		*w, *h = d.Current.Width, d.Current.Height
	}
	want, err := chooseMode(d.Modes, *w, *h, *hz)
	if err != nil {
		return fmt.Errorf("%s: %w", m.Name, err)
	}
	before := modeState{d.Current.Width, d.Current.Height, d.Current.RefreshHz, d.Current.BitsPerPixel}
	after := modeState{want.Width, want.Height, want.RefreshHz, want.BitsPerPixel}
	plan := cli.Plan{Title: "Display mode of " + m.Name}
	if before != after {
		if err := cfg.SetMode(d.Device, want, Validate); err != nil {
			return fmt.Errorf("%s: %w", m.Name, err)
		}
		plan.Changes = []cli.Change{{Target: fmt.Sprintf("monitor %d: %s", m.Monitor, m.Name), From: d.Current.String(), To: want.String(),
			Note: "comes back by itself after " + wait.String() + " without your confirmation"}}
		plan.Warning = "The screen can go black for a moment, and open windows can move."
	}
	js, err := c.Gate(plan)
	if err != nil || js == nil {
		return err
	}
	res := ModeSetResult{Monitor: m.Monitor, Name: m.Name, Wanted: want}
	res.Outcome, err = guarded(c, js, "The display mode is now "+want.String(), "display mode keep", *wait, func() error {
		return js.Do(c, kindMode, m.path.MonitorPath, before, after, func() error { return cfg.SetMode(d.Device, want, Try) })
	}, func() error { return cfg.SetMode(d.Device, want, Save) })
	if err != nil {
		return err
	}
	if now, err := api.Displays(); err == nil {
		for _, x := range now {
			if strings.EqualFold(x.Device, d.Device) {
				res.Now = x.Current
			}
		}
	}
	if res.Kept && (res.Now.Width != want.Width || res.Now.Height != want.Height || res.Now.RefreshHz != want.RefreshHz) {
		res.Notes = append(res.Notes, "Windows now reports "+res.Now.String()+" instead of "+want.String())
	}
	if res.Kept && c.ForeignUserSID != "" {
		res.Notes = append(res.Notes, "Windows saves the mode for the account that gave the administrator rights. After the next sign-in the old mode can be back; then set it in Settings › System › Display.")
	}
	return c.Emit(res, func() { sayOutcome(c, res.Outcome, res.Notes) })
}

type modeState struct {
	Width     int `json:"width"`
	Height    int `json:"height"`
	RefreshHz int `json:"refreshHz"`
	Bits      int `json:"bpp"`
}

func (s modeState) valid() bool {
	return s.Width >= 320 && s.Width <= 16384 && s.Height >= 200 && s.Height <= 16384 && s.RefreshHz > 1 && s.RefreshHz <= 2000 && s.Bits >= 8 && s.Bits <= 64
}

type modeHandler struct{}

func (modeHandler) Validate(e *journal.Entry) error {
	var b, a modeState
	if err := errors.Join(json.Unmarshal(e.Before, &b), json.Unmarshal(e.After, &a)); err != nil {
		return err
	}
	if !monitorPathRe.MatchString(e.Target) {
		return fmt.Errorf("not a monitor: %q", e.Target)
	}
	if !b.valid() || !a.valid() {
		return errors.New("not a display mode")
	}
	return nil
}

func (modeHandler) Revert(_ context.Context, _ journal.Env, e *journal.Entry) error {
	var b modeState
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return err
	}
	p, err := findPath(e.Target)
	if err != nil {
		return err
	}
	return cfg.SetMode(p.Device, Mode{Width: b.Width, Height: b.Height, RefreshHz: b.RefreshHz, BitsPerPixel: b.Bits}, Save)
}

func (modeHandler) Current(_ context.Context, _ journal.Env, e *journal.Entry) (any, error) {
	p, err := findPath(e.Target)
	if err != nil {
		return nil, err
	}
	ds, err := api.Displays()
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		if strings.EqualFold(d.Device, p.Device) {
			return modeState{d.Current.Width, d.Current.Height, d.Current.RefreshHz, d.Current.BitsPerPixel}, nil
		}
	}
	return nil, errNoSuchMonitor
}

// MainMonitor is a short description of the primary monitor for other modules.
type MainMonitor struct {
	Name     string `json:"name"`
	Current  Mode   `json:"current"`
	Native   Size   `json:"native"`
	MaxHz    int    `json:"maxHz"`          // at any resolution
	MaxHzNow int    `json:"maxHzAtCurrent"` // at the current one
}

// Main describes the primary monitor. Read-only.
func Main() (MainMonitor, error) {
	ms, _, _, err := monitorModes()
	if err != nil {
		return MainMonitor{}, err
	}
	for _, m := range ms {
		if m.Primary || len(ms) == 1 {
			return MainMonitor{m.Name, m.Current, m.Native, m.MaxHz, m.MaxHzNow}, nil
		}
	}
	return MainMonitor{}, errNoDisplays
}
