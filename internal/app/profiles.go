package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

// Step is one sub-command of an optimisation profile.
type Step struct {
	Argv     []string `json:"argv"`
	Why      string   `json:"why"`
	Class    string   `json:"class"`
	Optional bool     `json:"optional"` // failure (e.g. CS2 not installed) does not abort
	// Adapt changes the arguments for this PC, or returns a reason to leave
	// the step out. A nil argv keeps the step as it is.
	Adapt func(e env) (argv []string, note, skip string) `json:"-"`
}

// env is what profiles adapt to. Every field may be unknown.
type env struct {
	HW *hw.Info
	// P1 is the 1% percentile FPS of the newest real, uncapped cs2.exe
	// capture on this PC (0 = none).
	P1    float64
	P1Ref string
}

// OptProfile is a whole-system profile composed only of class A/B steps.
// Opt-in items (power plan, HAGS, undervolt, blocker, DNS, priority) are
// intentionally absent: they must be measured individually.
type OptProfile struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Effects       []string `json:"expectedEffects"`
	Hardware      []string `json:"hardware"`
	Disadvantages []string `json:"disadvantages"`
	Evidence      string   `json:"evidence"`
	Rollback      string   `json:"rollback"`
	Steps         []Step   `json:"steps"`
	// CS2Steps change the game's own settings (launch options, cs2_video.txt).
	// They run only with --cs2-settings: those are the player's choices, and a
	// Windows optimisation must not rewrite them by itself.
	CS2Steps []Step `json:"cs2Steps,omitempty"`
	Custom   bool   `json:"custom,omitempty"`
}

const (
	profileRollback = "cs2opt optimize rollback --apply (the profile's own session; a Windows restore point is created too)"
	evidenceLink    = "docs/OPTIMIZATION_RESEARCH.md"
)

var (
	stepTweaks = Step{Argv: []string{"windows", "tweaks", "apply", "--profile", "safe", "--class", "A,B"}, Why: "safe registry tweaks, classes A/B only", Class: "A/B"}
	stepLaunch = Step{Argv: []string{"cs2", "launch", "set", "--clean"}, Why: "remove launch options that do nothing or do harm (-noreflex and -noantilag stay)", Class: "C", Optional: true}
	stepGame   = Step{Argv: []string{"gpu", "gamemode", "--enable"}, Why: "Game Mode on", Class: "C/A", Adapt: func(e env) ([]string, string, string) {
		if e.HW != nil && e.HW.CPU.DualCCDX3D {
			return nil, "required on this CPU: AMD's V-Cache driver parks the second CCD only in Game Mode (class A)", ""
		}
		return nil, "", ""
	}}
)

// reflexForPC avoids On+Boost where its cost outweighs the benefit.
func reflexForPC(e env) ([]string, string, string) {
	if e.HW == nil {
		return nil, "", ""
	}
	if e.HW.Laptop {
		return []string{"pro", "apply", "low-latency", "--reflex", "on"}, "laptop: Reflex On instead of On+Boost, because Boost holds GPU clocks up and adds heat", ""
	}
	if len(e.HW.GPUsByVendor(hw.VendorNVIDIA)) == 0 && e.HW.PrimaryGPU() != nil {
		return nil, "no NVIDIA GPU: the Reflex value has no effect here, the other settings still apply", ""
	}
	return nil, "", ""
}

// capBelowP1 derives the frame cap from this PC's own measurement only.
func capBelowP1(e env) ([]string, string, string) {
	if e.P1 < 60 {
		return nil, "no uncapped cs2.exe benchmark yet, so no frame cap is set: run 'cs2opt benchmark run' first to get one", ""
	}
	fps := int(e.P1/5) * 5
	return []string{"pro", "apply", "stable-frametime", "--fps-cap", fmt.Sprint(fps)},
		fmt.Sprintf("frame cap %d: just below the measured P1 of %.0f FPS (%s)", fps, e.P1, e.P1Ref), ""
}

var optProfiles = []OptProfile{
	{
		ID: "competitive", Title: "Balanced competitive (recommended)",
		Effects:       []string{"latency-critical settings correct (Reflex on, V-Sync off, fullscreen, highest refresh rate)", "harmful launch options and class A/B Windows settings fixed"},
		Hardware:      []string{"any; Game Mode matters most on dual-CCD Ryzen X3D", "Reflex needs an NVIDIA GPU"},
		Disadvantages: []string{"some image detail is reduced", "CS2 and Steam must be closed while it is applied"},
		Evidence:      "A/B, " + evidenceLink,
		Steps:         []Step{stepTweaks, stepGame},
		CS2Steps: []Step{stepLaunch,
			{Argv: []string{"pro", "apply", "balanced"}, Why: "Reflex on, V-Sync off, fullscreen, max refresh, sensible GPU load", Class: "A", Optional: true}},
	},
	{
		ID: "low-latency", Title: "Lowest input latency",
		Effects:       []string{"GPU kept below saturation, so frames do not queue", "network adapter power saving off (fewer wake-up delays)"},
		Hardware:      []string{"most useful when the GPU is the bottleneck", "Reflex needs an NVIDIA GPU; laptops get On instead of On+Boost"},
		Disadvantages: []string{"lower image quality", "Reflex On+Boost raises GPU power draw and heat", "the network adapter restarts once, which drops connections for a few seconds"},
		Evidence:      "A/B, " + evidenceLink,
		Steps: []Step{stepTweaks, stepGame,
			{Argv: []string{"network", "nic", "tune", "--profile", "latency"}, Why: "network adapter power saving / EEE off (class B)", Class: "B", Optional: true}},
		CS2Steps: []Step{stepLaunch,
			{Argv: []string{"pro", "apply", "low-latency"}, Why: "V-Sync off, fullscreen, GPU kept un-saturated", Class: "A/B", Optional: true, Adapt: reflexForPC}},
	},
	{
		ID: "max-fps", Title: "Maximum FPS",
		Effects:       []string{"highest average FPS when the GPU limits it", "little change when the CPU limits it (common at 4:3 low resolution)"},
		Hardware:      []string{"older or entry-level GPUs gain most", "with a fast GPU the CPU is usually the limit: check 'cs2opt benchmark analyze'"},
		Disadvantages: []string{"lowest image quality", "some player shadows are not drawn, which can hide information"},
		Evidence:      "A/B, " + evidenceLink,
		Steps:         []Step{stepTweaks, stepGame},
		CS2Steps: []Step{stepLaunch,
			{Argv: []string{"pro", "apply", "max-fps"}, Why: "cheapest GPU settings", Class: "B", Optional: true}},
	},
	{
		ID: "stable-frametime", Title: "Stable frametime",
		Effects:       []string{"more even frame pacing: a cap just below your measured 1% FPS removes the peaks", "lower average FPS by design"},
		Hardware:      []string{"useful when FPS varies a lot", "the cap comes from your own benchmark; without one no cap is set"},
		Disadvantages: []string{"average FPS is limited on purpose", "a cap can add a little latency compared with uncapped FPS"},
		Evidence:      "A/B, " + evidenceLink,
		Steps:         []Step{stepTweaks, stepGame},
		CS2Steps: []Step{stepLaunch,
			{Argv: []string{"pro", "apply", "stable-frametime"}, Why: "moderate settings, frame cap from your benchmark", Class: "B", Optional: true, Adapt: capBelowP1}},
	},
}

func init() {
	for i := range optProfiles {
		optProfiles[i].Rollback = profileRollback
	}
}

// customStepCommands are the commands a custom profile may run. Anything
// irreversible (debloat, cleanup, repair, device removal) is left out.
// So are display changes: each one waits for somebody who confirms the picture.
var customStepCommands = map[string]bool{
	"windows tweaks apply": true, "windows tweaks defaults": true, "gpu gamemode": true, "gpu hags": true, "gpu hwaccel": true,
	"cs2 launch set": true, "cs2 autoexec": true, "pro apply": true, "power set": true, "network nic tune": true, "network dns set": true,
	"system services": true, "system tasks": true, "system startup": true, "system usb": true,
	"network tcp reset": true, "cs2 config apply": true, "cs2 resolution set": true, "gpu nvidia-profile apply": true,
}

type customProfile struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Steps []struct {
		Run string `json:"run"` // command line without "cs2opt"
		Why string `json:"why"`
	} `json:"steps"`
}

var profileIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,40}$`)

func customDir(c *cli.Ctx) string { return filepath.Join(c.Paths.Data, "profiles", "optimize") }

// loadCustom reads and validates one custom profile file.
func loadCustom(a *cli.App, path string) (OptProfile, error) {
	var cp customProfile
	b, err := os.ReadFile(path)
	if err != nil {
		return OptProfile{}, err
	}
	if err := json.Unmarshal(b, &cp); err != nil {
		return OptProfile{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if !profileIDRe.MatchString(cp.ID) || !strings.EqualFold(cp.ID+".json", filepath.Base(path)) {
		return OptProfile{}, fmt.Errorf("%s: id %q must match the file name (lowercase letters, digits, '-')", filepath.Base(path), cp.ID)
	}
	if len(cp.Steps) == 0 {
		return OptProfile{}, fmt.Errorf("%s: no steps", filepath.Base(path))
	}
	p := OptProfile{ID: cp.ID, Title: cp.Title, Custom: true, Rollback: profileRollback, Evidence: "your own selection: measure before and after",
		Effects: []string{"not assessed: custom profile"}, Hardware: []string{"not assessed"}, Disadvantages: []string{"not assessed"}}
	for i, s := range cp.Steps {
		argv := strings.Fields(s.Run)
		if err := checkStep(a, argv); err != nil {
			return OptProfile{}, fmt.Errorf("%s: step %d: %w", filepath.Base(path), i+1, err)
		}
		p.Steps = append(p.Steps, Step{Argv: argv, Why: s.Why, Class: "custom", Optional: true})
	}
	return p, nil
}

func checkStep(a *cli.App, argv []string) error {
	if o, rest, err := cli.ParseGlobal(argv); err != nil {
		return err
	} else if len(rest) != len(argv) || o != (cli.Options{}) {
		return errors.New("global flags (--apply, --yes, --json, ...) are not allowed inside a profile")
	}
	cmd, _ := a.Resolve(argv)
	if cmd == nil {
		return fmt.Errorf("unknown command %q", strings.Join(argv, " "))
	}
	name := cmd.Path
	if cmd.AliasOf != "" {
		name = cmd.AliasOf
	}
	if !customStepCommands[name] {
		return fmt.Errorf("command %q is not allowed in a custom profile", name)
	}
	return nil
}

func allProfiles(c *cli.Ctx, a *cli.App) ([]OptProfile, []error) {
	out := append([]OptProfile(nil), optProfiles...)
	var errs []error
	files, _ := filepath.Glob(filepath.Join(customDir(c), "*.json"))
	sort.Strings(files)
	for _, f := range files {
		p, err := loadCustom(a, f)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, p)
	}
	return out, errs
}

// findOptProfile resolves an id; "balanced" is accepted for "competitive".
func findOptProfile(c *cli.Ctx, a *cli.App, id string) (OptProfile, error) {
	if strings.EqualFold(id, "balanced") {
		id = "competitive"
	}
	all, errs := allProfiles(c, a)
	var ids []string
	for _, p := range all {
		if strings.EqualFold(p.ID, id) {
			return p, nil
		}
		ids = append(ids, p.ID)
	}
	for _, e := range errs {
		c.UI.Warn("custom profile ignored: %v", e)
	}
	return OptProfile{}, fmt.Errorf("%w: unknown profile %q (available: %s)", cli.ErrUsage, id, strings.Join(ids, ", "))
}

func runProfiles(a *cli.App) func(c *cli.Ctx, args []string) error {
	return func(c *cli.Ctx, args []string) error {
		fs := c.Flags("optimize profiles", "Read-only. Custom profiles are JSON files in Data\\profiles\\optimize; create one with --new.")
		newID := fs.String("new", "", "create a custom profile file with this id")
		from := fs.String("from", "competitive", "profile to copy the steps from (with --new)")
		if err := cli.Parse(fs, args, true); err != nil {
			return err
		}
		if *newID != "" {
			return newCustom(c, a, *newID, *from)
		}
		all, errs := allProfiles(c, a)
		for _, e := range errs {
			c.UI.Warn("custom profile ignored: %v", e)
		}
		if fs.NArg() > 0 {
			p, err := findOptProfile(c, a, fs.Arg(0))
			if err != nil {
				return err
			}
			all = []OptProfile{p}
		}
		return c.Emit(all, func() {
			for _, p := range all {
				renderProfile(c, p)
			}
			c.UI.Info("preview a profile with: cs2opt optimize --profile <id>")
		})
	}
}

func renderProfile(c *cli.Ctx, p OptProfile) {
	c.UI.Header(p.Title + " (" + p.ID + ")")
	c.UI.KV([][2]string{
		{"Expected effects", strings.Join(p.Effects, "; ")},
		{"Hardware", strings.Join(p.Hardware, "; ")},
		{"Disadvantages", strings.Join(p.Disadvantages, "; ")},
		{"Evidence", p.Evidence},
		{"Rollback", p.Rollback},
	})
	for i, s := range append(append([]Step(nil), p.Steps...), p.CS2Steps...) {
		note := ""
		if i >= len(p.Steps) {
			note = c.UI.Dim(" (only with --cs2-settings)")
		}
		c.UI.Printf("  %d. %s %s %s%s\n", i+1, "cs2opt "+strings.Join(s.Argv, " "), c.UI.Dim("["+s.Class+"]"), s.Why, note)
	}
}

func newCustom(c *cli.Ctx, a *cli.App, id, from string) error {
	if !profileIDRe.MatchString(id) {
		return fmt.Errorf("%w: invalid profile id %q (lowercase letters, digits, '-')", cli.ErrUsage, id)
	}
	if _, err := findOptProfile(c, a, id); err == nil {
		return fmt.Errorf("%w: profile %q already exists", cli.ErrUsage, id)
	}
	src, err := findOptProfile(c, a, from)
	if err != nil {
		return err
	}
	var cp customProfile
	cp.ID, cp.Title = id, "Custom: "+id
	for _, s := range append(append([]Step(nil), src.Steps...), src.CS2Steps...) {
		cp.Steps = append(cp.Steps, struct {
			Run string `json:"run"`
			Why string `json:"why"`
		}{strings.Join(s.Argv, " "), s.Why})
	}
	if err := os.MkdirAll(customDir(c), 0o755); err != nil {
		return err
	}
	path := filepath.Join(customDir(c), id+".json")
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s exists but is not valid; fix or remove it first", path)
	}
	if err := core.WriteJSONFile(path, cp); err != nil {
		return err
	}
	c.UI.OK("created %s — edit it, then preview with: cs2opt optimize --profile %s", path, id)
	return c.Emit(map[string]string{"file": path}, nil)
}
