package bench

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cs2"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/steam"
)

// Env is what else was true on the PC when a run was captured, so that a later
// comparison can name every difference and not only the one being tested.
// Everything comes from the registry, Steam's manifest and cs2_video.txt: no
// WMI, and no handle to the game.
type Env struct {
	Boot       time.Time `json:"boot"`
	UptimeMin  int       `json:"uptimeMin"`
	Windows    string    `json:"windows,omitempty"`
	GPU        string    `json:"gpu,omitempty"`
	Driver     string    `json:"driver,omitempty"`
	CS2Build   string    `json:"cs2Build,omitempty"`
	Resolution string    `json:"resolution,omitempty"` // from cs2_video.txt
	RefreshHz  string    `json:"refreshHz,omitempty"`
	HAGS       string    `json:"hags,omitempty"` // on, off, "" = Windows default
	PowerPlan  string    `json:"powerPlan,omitempty"`
	App        string    `json:"app,omitempty"` // version of this tool
	Launch     *string   `json:"launchOptions,omitempty"`
	FPSMax     string    `json:"fpsMax,omitempty"`
	Reflex     string    `json:"reflex,omitempty"` // off, on, on + boost
}

// sinceBoot is swapped in tests.
var sinceBoot = durationSinceBoot

// readGame is swapped in tests.
var readGame = cs2.ReadGameFacts

func readEnv(c *cli.Ctx, now time.Time) *Env { return envWith(c, readGame(c), now) }

func envWith(c *cli.Ctx, game cs2.GameFacts, now time.Time) *Env {
	up := sinceBoot()
	e := &Env{App: core.Version, FPSMax: game.FPSMax, Reflex: map[string]string{"0": "off", "1": "on", "2": "on + boost"}[game.Reflex], Boot: now.Add(-up).Round(time.Second), UptimeMin: int(up.Minutes())}
	get := func(path, name string) string {
		v, err := c.Reg.Get("HKLM", path, name)
		switch {
		case err != nil || !v.Exists:
			return ""
		case v.Type == "DWORD":
			return fmt.Sprint(v.Num)
		}
		return v.Str
	}
	const nt = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	if b := get(nt, "CurrentBuildNumber"); b != "" {
		e.Windows = b + "." + get(nt, "UBR")
	}
	e.HAGS = map[string]string{"2": "on", "1": "off"}[get(`SYSTEM\CurrentControlSet\Control\GraphicsDrivers`, "HwSchMode")]
	e.PowerPlan = strings.ToLower(get(`SYSTEM\CurrentControlSet\Control\Power\User\PowerSchemes`, "ActivePowerScheme"))
	if g := (&hw.Info{GPUs: hw.QuickGPUs(c.Reg)}).PrimaryGPU(); g != nil {
		e.GPU, e.Driver = g.Name, g.VendorVersion
		if e.Driver == "" {
			e.Driver = g.DriverVersion
		}
	}
	if game.Video != nil {
		e.Launch = &game.LaunchOptions
		if w, h := game.Video["setting.defaultres"], game.Video["setting.defaultresheight"]; w != "" && h != "" {
			e.Resolution = w + "x" + h
		}
		e.RefreshHz = game.Video["setting.refreshrate_numerator"]
	}
	if in, _ := steam.Detect(c.Reg, c.Cfg.SteamPath); in != nil {
		e.CS2Build = in.BuildID
	}
	return e
}

const unknownFact = "\x00"

// envDifferences names every recorded fact that is not the same on both sides.
func envDifferences(a, b []*Summary) []string {
	fields := []struct {
		name string
		get  func(*Env) string
	}{
		{"Windows build", func(e *Env) string { return e.Windows }},
		{"GPU", func(e *Env) string { return e.GPU }},
		{"driver", func(e *Env) string { return e.Driver }},
		{"CS2 build", func(e *Env) string { return e.CS2Build }},
		{"resolution", func(e *Env) string { return e.Resolution }},
		{"refresh rate", func(e *Env) string { return e.RefreshHz }},
		{"HAGS", func(e *Env) string { return e.HAGS }},
		{"power plan", func(e *Env) string { return e.PowerPlan }},
		{"fps_max", func(e *Env) string { return e.FPSMax }},
		{"Reflex", func(e *Env) string { return e.Reflex }},
		{"launch options", func(e *Env) string {
			if e.Launch == nil {
				return unknownFact
			}
			return strings.TrimSpace(*e.Launch)
		}},
	}
	values := func(ss []*Summary, get func(*Env) string) string {
		seen := map[string]bool{}
		for _, s := range ss {
			if s.Env == nil {
				return "" // unknown on this side: nothing to compare
			}
			v := get(s.Env)
			if v == unknownFact {
				return ""
			}
			if v == "" {
				v = "not set"
			}
			seen[v] = true
		}
		l := keys(seen)
		sort.Strings(l)
		return strings.Join(l, " and ")
	}
	var out []string
	for _, f := range fields {
		va, vb := values(a, f.get), values(b, f.get)
		if va != "" && vb != "" && va != vb {
			out = append(out, fmt.Sprintf("%s %s → %s", f.name, va, vb))
		}
	}
	return out
}

// splitBoots groups runs by the boot they were captured in, oldest first. Runs
// without that information (imports, files of version 1.0.0) are left out.
func splitBoots(ss []*Summary) [][]*Summary {
	l := make([]*Summary, 0, len(ss))
	for _, s := range ss {
		if s.Env != nil && !s.Env.Boot.IsZero() {
			l = append(l, s)
		}
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].Env.Boot.Before(l[j].Env.Boot) })
	var out [][]*Summary
	for _, s := range l {
		n := len(out)
		// The boot time is computed from the clock, which Windows may correct.
		if n > 0 && math.Abs(s.Env.Boot.Sub(out[n-1][0].Env.Boot).Minutes()) < 2 {
			out[n-1] = append(out[n-1], s)
		} else {
			out = append(out, []*Summary{s})
		}
	}
	return out
}
