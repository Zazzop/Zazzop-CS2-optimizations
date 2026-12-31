package display

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/gpu/nvapi"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// The control panel texts follow the makers' own help pages, read on 2026-12-31:
// nvidia.com/content/Control-Panel-Help (Adjust Desktop Size and Position),
// amd.com support article DH3-019, intel.com support articles 000100754 and
// 000058312.
const (
	kindScaling = "display-scaling"
	kindMode    = "display-mode"

	nvidiaPath = "NVIDIA Control Panel › Display › Adjust desktop size and position (or NVIDIA App › System › Displays): choose the scaling, 'Perform scaling on: GPU' and 'Override the scaling mode set by games and programs'"
	amdPath    = "AMD Software › Settings (gear) › Display › GPU Scaling and Scaling Mode"
	intelPath  = "Intel Graphics Software › Display: Scaling Mode 'GPU Scaling', then Scaling Method (older: Intel Graphics Command Center › Display › Scale, visible only at a resolution below the monitor's own)"
)

func init() {
	journal.Register(kindScaling, scalingHandler{})
	journal.Register(kindMode, modeHandler{})
}

// Size is a resolution.
type Size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (s Size) String() string { return fmt.Sprintf("%dx%d", s.Width, s.Height) }
func (s Size) known() bool    { return s.Width > 0 && s.Height > 0 }

// sameAspect allows one pixel of rounding, as in 1366x768.
func (s Size) sameAspect(o Size) bool {
	return math.Abs(float64(s.Width)*float64(o.Height)/float64(o.Width)-float64(s.Height)) <= 1
}

// Scaling is DISPLAYCONFIG_SCALING:
// learn.microsoft.com/windows/win32/api/wingdi/ne-wingdi-displayconfig_scaling
type Scaling uint32

// The documented values.
const (
	ScalingIdentity  Scaling = 1
	ScalingCentered  Scaling = 2
	ScalingStretched Scaling = 3
	ScalingAspect    Scaling = 4
	ScalingCustom    Scaling = 5
	ScalingPreferred Scaling = 128
)

func (s Scaling) String() string {
	switch s {
	case ScalingIdentity:
		return "none"
	case ScalingCentered:
		return "centered"
	case ScalingStretched:
		return "stretched"
	case ScalingAspect:
		return "black-bars"
	case ScalingCustom:
		return "vendor"
	case ScalingPreferred:
		return "default"
	}
	return "unknown (" + strconv.Itoa(int(s)) + ")"
}

// scalingModes are the words of --mode.
var scalingModes = map[string]Scaling{"black-bars": ScalingAspect, "stretched": ScalingStretched, "centered": ScalingCentered, "default": ScalingPreferred}

// Phase of a display change.
type Phase int

// Check only, change until the next restart, change for good.
const (
	Validate Phase = iota
	Try
	Save
)

func (p Phase) String() string { return [...]string{"check", "try", "save"}[p] }

// Path is one active connection from the GPU to a monitor.
type Path struct {
	Device      string // \\.\DISPLAY1
	MonitorPath string // stays the same after a restart, unlike Device
	Name        string
	Connector   string
	Active      Size // what Windows draws
	Signal      Size // what goes over the cable
	Native      Size // what the monitor prefers
	RefreshHz   float64
	Scaling     Scaling
	Rotated     bool
}

// configAPI is the part of Windows that changes displays (faked in tests).
type configAPI interface {
	Paths() ([]Path, error)
	SetScaling(monitorPath string, s Scaling, ph Phase) error
	SetMode(device string, m Mode, ph Phase) error
}

// Swapped in tests.
var (
	cfg        configAPI = winAPI{}
	nvidiaMode           = nvapi.DisplayScaling
)

// connectorName translates DISPLAYCONFIG_VIDEO_OUTPUT_TECHNOLOGY.
func connectorName(t uint32) string {
	switch t {
	case 0:
		return "VGA"
	case 4:
		return "DVI"
	case 5:
		return "HDMI"
	case 6, 11, 13, 0x80000000:
		return "built-in"
	case 10:
		return "DisplayPort"
	case 18:
		return "USB-C / USB4"
	case 15, 17:
		return "wireless or virtual"
	}
	return ""
}

// NVIDIA's names of NV_SCALING (nvapi.h) and what they do with a picture of
// another shape.
var nvidiaScalings = map[nvapi.ScalingMode]struct{ name, result string }{
	1: {"Balanced - Full screen", "stretched"}, 2: {"Force GPU - Full screen", "stretched"},
	3: {"Force GPU - Centered / No scaling", "centered"}, 7: {"Balanced - Centered / No scaling", "centered"},
	5: {"Force GPU - Aspect ratio", "black-bars"}, 6: {"Balanced - Aspect ratio", "black-bars"},
	8: {"Force GPU - Integer scaling", "centered"}, 255: {"Customized", ""},
}

// ScalingState describes one monitor.
type ScalingState struct {
	Monitor   int     `json:"monitor"` // for --monitor
	Name      string  `json:"name"`
	Device    string  `json:"device"`
	Adapter   string  `json:"adapter,omitempty"`
	Connector string  `json:"connector,omitempty"`
	Primary   bool    `json:"primary"`
	Active    Size    `json:"active"`
	Signal    Size    `json:"signal"`
	Native    Size    `json:"native"`
	RefreshHz float64 `json:"refreshHz"`
	// Mode is Windows' setting in the words of --mode, "none" while nothing
	// has to be scaled, or "vendor".
	Mode string `json:"mode"`
	// ScaledBy is nobody, gpu, monitor or unknown.
	ScaledBy string `json:"scaledBy"`
	// Result is native, full, black-bars, stretched, centered or unknown.
	Result      string `json:"result"`
	Explanation string `json:"explanation"`
	// NVIDIA is the setting of NVIDIA's driver for this monitor.
	// NVIDIAResult is what it does with another shape, for example 4:3.
	NVIDIA       string `json:"nvidiaSetting,omitempty"`
	NVIDIAResult string `json:"nvidiaResult,omitempty"`
	ControlPanel string `json:"controlPanel,omitempty"`

	path Path
}

// ScalingReport is the result of display scaling.
type ScalingReport struct {
	Monitors []ScalingState `json:"monitors"`
	Notes    []string       `json:"notes"`
}

// CSV implements the table export.
func (r ScalingReport) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, m := range r.Monitors {
		rows = append(rows, []string{strconv.Itoa(m.Monitor), m.Name, m.Device, m.Active.String(), m.Signal.String(), m.Native.String(), m.Mode, m.ScaledBy, m.Result, m.NVIDIA})
	}
	return []string{"monitor", "name", "device", "active", "signal", "native", "mode", "scaled_by", "result", "nvidia_setting"}, rows
}

// describe works out what the user sees (pure).
func describe(p Path) (by, result, why string) {
	active, native := p.Active, p.Native
	if p.Rotated {
		active.Width, active.Height = active.Height, active.Width
	}
	if !active.known() || !p.Signal.known() || !native.known() {
		return "unknown", "unknown", "Windows does not report all sizes for this monitor."
	}
	switch {
	case active == p.Signal && p.Signal == native:
		return "nobody", "native", fmt.Sprintf("The desktop runs at the monitor's own resolution %s: nothing has to be scaled.", native)
	case active == p.Signal:
		if active.sameAspect(native) {
			return "monitor", "full", fmt.Sprintf("The GPU sends %s and the monitor scales it to %s. Both have the same shape, so the picture fills the screen.", p.Signal, native)
		}
		return "monitor", "unknown", fmt.Sprintf("The GPU sends %s and the monitor scales it itself. Black bars or a stretched picture: the monitor's own menu decides that, Windows cannot see it.", p.Signal)
	case p.Signal != native:
		return "gpu", "unknown", fmt.Sprintf("The GPU scales %s to %s, and the monitor scales that to %s.", active, p.Signal, native)
	}
	pre := fmt.Sprintf("The GPU scales %s to %s", active, native)
	switch p.Scaling {
	case ScalingCentered:
		return "gpu", "centered", fmt.Sprintf("The GPU shows %s unscaled in the middle, with black on all sides.", active)
	case ScalingAspect, ScalingStretched:
		if active.sameAspect(native) {
			return "gpu", "full", pre + ". Both have the same shape, so the picture fills the screen."
		}
		if p.Scaling == ScalingAspect {
			return "gpu", "black-bars", pre + " and keeps the shape: black bars."
		}
		return "gpu", "stretched", pre + " and stretches it over the whole screen."
	}
	return "gpu", "unknown", pre + " with a setting of the graphics driver that Windows cannot describe."
}

func controlPanel(adapter string) string {
	up := strings.ToUpper(adapter)
	switch {
	case strings.Contains(up, "NVIDIA"):
		return nvidiaPath
	case strings.Contains(up, "AMD") || strings.Contains(up, "RADEON"):
		return amdPath
	case strings.Contains(up, "INTEL"):
		return intelPath
	}
	return ""
}

// scalingStates lists the active monitors in the order of display analyze.
func scalingStates() ([]ScalingState, error) {
	ps, err := cfg.Paths()
	if err != nil {
		return nil, err
	}
	ds, err := api.Displays()
	if err != nil {
		return nil, err
	}
	rank := map[string]int{}
	for i, d := range ds {
		rank[strings.ToUpper(d.Device)] = i
	}
	var out []ScalingState
	for i, d := range ds {
		for _, p := range ps {
			if rank[strings.ToUpper(p.Device)] != i || !strings.EqualFold(p.Device, d.Device) {
				continue
			}
			s := ScalingState{Monitor: len(out) + 1, Name: p.Name, Device: p.Device, Adapter: d.Adapter, Connector: p.Connector, Primary: d.Primary,
				Active: p.Active, Signal: p.Signal, Native: p.Native, RefreshHz: p.RefreshHz, Mode: p.Scaling.String(), ControlPanel: controlPanel(d.Adapter), path: p}
			if s.Name == "" {
				s.Name = p.Connector + " display " + PnPCode(d.MonitorID)
			}
			s.ScaledBy, s.Result, s.Explanation = describe(p)
			if strings.Contains(strings.ToUpper(d.Adapter), "NVIDIA") {
				if m, err := nvidiaMode(p.Device); err == nil {
					if n, ok := nvidiaScalings[m]; ok {
						s.NVIDIA, s.NVIDIAResult = n.name, n.result
					}
				}
			}
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, errNoDisplays
	}
	return out, nil
}

// pickMonitor returns monitor n, or the primary one for 0.
func pickMonitor(ms []ScalingState, n int) (ScalingState, error) {
	for _, m := range ms {
		if m.Monitor == n || n == 0 && (m.Primary || len(ms) == 1) {
			return m, nil
		}
	}
	return ScalingState{}, fmt.Errorf("%w: there is no monitor %d (1 to %d; see cs2opt display scaling)", cli.ErrUsage, n, len(ms))
}

func runScaling(c *cli.Ctx, args []string) error {
	fs := c.Flags("display scaling", "Read-only. Shows who scales the picture (GPU or monitor) and if a 4:3 resolution gives black bars or a stretched picture.")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	ms, err := scalingStates()
	if err != nil {
		return err
	}
	rep := ScalingReport{Monitors: ms, Notes: []string{
		"Windows reports the scaling of the picture you see now. While the desktop runs at the monitor's own resolution nothing is scaled, so a game with 4:3 can look different.",
		"A graphics driver can override Windows (NVIDIA: 'Override the scaling mode set by games and programs'). If a game does not look as set here, use the control panel path.",
	}}
	return c.Emit(rep, func() {
		u := c.UI
		for _, m := range ms {
			title := fmt.Sprintf("Monitor %d: %s", m.Monitor, m.Name)
			if m.Primary {
				title += " (primary)"
			}
			u.Header(title)
			kv := [][2]string{{"Resolution now", fmt.Sprintf("%s @ %g Hz", m.Active, m.RefreshHz)}, {"Signal to monitor", m.Signal.String()}, {"Monitor's own", m.Native.String()},
				{"Scaled by", m.ScaledBy}, {"Windows setting", m.Mode}, {"Result", m.Result}}
			if m.NVIDIA != "" {
				kv = append(kv, [2]string{"NVIDIA setting", m.NVIDIA})
			}
			u.KV(kv)
			u.Info("%s", m.Explanation)
		}
		for _, n := range rep.Notes {
			u.Info("%s", n)
		}
	})
}

// ScalingSetResult is the result of display scaling set --apply.
type ScalingSetResult struct {
	Monitor int    `json:"monitor"`
	Name    string `json:"name"`
	Mode    string `json:"mode"`
	Outcome
	// Confirmed: Windows reports the new scaling. False while the desktop runs
	// at the monitor's own resolution, because then nothing is scaled.
	Confirmed bool         `json:"confirmedByWindows"`
	Now       ScalingState `json:"now"`
	Notes     []string     `json:"notes,omitempty"`
}

func runScalingSet(c *cli.Ctx, args []string) error {
	fs := c.Flags("display scaling set", "Sets how a resolution of another shape is shown, for example 1024x768 on a 16:9 monitor.\nThe old setting comes back by itself when you do not confirm the new one (cs2opt display scaling keep).")
	mode := fs.String("mode", "", "black-bars, stretched, centered or default (the driver decides)")
	mon := fs.Int("monitor", 0, "monitor number from display scaling (0 = primary)")
	wait := confirmFlag(fs)
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	want, ok := scalingModes[strings.ToLower(*mode)]
	if !ok {
		return fmt.Errorf("%w: --mode must be black-bars, stretched, centered or default", cli.ErrUsage)
	}
	if err := checkConfirm(*wait); err != nil {
		return err
	}
	ms, err := scalingStates()
	if err != nil {
		return err
	}
	m, err := pickMonitor(ms, *mon)
	if err != nil {
		return err
	}
	if m.path.Scaling == ScalingCustom {
		return fmt.Errorf("%s: %w. Change it here instead: %s", m.Name, errVendorScaling, m.ControlPanel)
	}
	if err := cfg.SetScaling(m.path.MonitorPath, want, Validate); err != nil {
		return fmt.Errorf("Windows cannot set this scaling on %s (%w). Set it here instead: %s", m.Name, err, m.ControlPanel)
	}
	plan := cli.Plan{Title: "Scaling of " + m.Name}
	// At the monitor's own resolution Windows always says "none", so there is
	// no way to know that the setting is already right.
	scaled := m.Active != m.Native
	if !scaled || m.path.Scaling != want {
		note := "comes back by itself after " + wait.String() + " without your confirmation"
		if !scaled {
			note += "; visible only at another resolution than " + m.Native.String()
		}
		plan.Changes = []cli.Change{{Target: fmt.Sprintf("monitor %d: %s", m.Monitor, m.Name), From: m.path.Scaling.String(), To: want.String(), Note: note}}
		plan.Warning = "The screen can go black for a moment. If the graphics driver has its own setting, it wins over Windows; then use: " + m.ControlPanel
		if m.ControlPanel == "" {
			plan.Warning = "The screen can go black for a moment."
		}
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	res := ScalingSetResult{Monitor: m.Monitor, Name: m.Name, Mode: want.String()}
	res.Outcome, err = guarded(c, ss, "The scaling is now "+want.String(), "display scaling keep", *wait, func() error {
		return ss.Do(c, kindScaling, m.path.MonitorPath, scalingState{m.path.Scaling}, scalingState{want}, func() error {
			if err := cfg.SetScaling(m.path.MonitorPath, want, Try); err != nil {
				return err
			}
			p, err := findPath(m.path.MonitorPath)
			if err != nil {
				return err
			}
			if p.Active != p.Native && want != ScalingPreferred {
				if p.Scaling != want {
					return fmt.Errorf("the graphics driver took the command but kept its own scaling (%s). Set it here: %s", p.Scaling, m.ControlPanel)
				}
				res.Confirmed = true
			}
			return nil
		})
	}, func() error { return cfg.SetScaling(m.path.MonitorPath, want, Save) })
	if err != nil {
		return err
	}
	if now, err := scalingStates(); err == nil {
		if res.Now, err = pickMonitor(now, m.Monitor); err != nil {
			res.Notes = append(res.Notes, "the monitor list changed in the meantime")
		}
	}
	if res.Kept && !res.Confirmed {
		res.Notes = append(res.Notes, "Windows saved the setting but cannot show it while nothing is scaled. Check it in the game: with a 4:3 resolution you should see "+want.String()+". If not, the driver's own setting wins: "+m.ControlPanel)
	}
	return c.Emit(res, func() { sayOutcome(c, res.Outcome, res.Notes) })
}

func sayOutcome(c *cli.Ctx, o Outcome, notes []string) {
	if o.Kept {
		c.UI.OK("saved (%s). Undo: cs2opt rollback", o.Reason)
	} else {
		c.UI.Warn("the old setting is back: %s", o.Reason)
	}
	for _, n := range notes {
		c.UI.Info("%s", n)
	}
}

// ---------------------------------------------------------------- journal

// monitorPathRe is a device interface path of class GUID_DEVINTERFACE_MONITOR.
var monitorPathRe = regexp.MustCompile(`(?i)^\\\\\?\\DISPLAY#[\w.&-]{1,64}#[\w.&-]{1,128}#\{e6f07b5f-ee97-4a90-b076-33f57bf4eaa7\}$`)

func findPath(monitorPath string) (Path, error) {
	ps, err := cfg.Paths()
	if err != nil {
		return Path{}, err
	}
	for _, p := range ps {
		if strings.EqualFold(p.MonitorPath, monitorPath) {
			return p, nil
		}
	}
	return Path{}, errNoSuchMonitor
}

type scalingState struct {
	Scaling Scaling `json:"scaling"`
}

type scalingHandler struct{}

func (scalingHandler) Validate(e *journal.Entry) error {
	var b, a scalingState
	if err := errors.Join(json.Unmarshal(e.Before, &b), json.Unmarshal(e.After, &a)); err != nil {
		return err
	}
	if !monitorPathRe.MatchString(e.Target) {
		return fmt.Errorf("not a monitor: %q", e.Target)
	}
	for _, s := range []Scaling{b.Scaling, a.Scaling} {
		if s < ScalingIdentity || s > ScalingAspect && s != ScalingPreferred {
			return fmt.Errorf("not a scaling Windows can set: %d", s)
		}
	}
	return nil
}

func (scalingHandler) Revert(_ context.Context, _ journal.Env, e *journal.Entry) error {
	var b scalingState
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return err
	}
	return cfg.SetScaling(e.Target, b.Scaling, Save)
}

func (scalingHandler) Current(_ context.Context, _ journal.Env, e *journal.Entry) (any, error) {
	p, err := findPath(e.Target)
	return scalingState{p.Scaling}, err
}
