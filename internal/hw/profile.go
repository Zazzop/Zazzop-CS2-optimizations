package hw

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/display"
)

// Which optimisation profile and which options fit this PC. Every rule comes
// from docs/OPTIMIZATION_RESEARCH.md and names its evidence class. No rule
// knows a single PC, and no FPS number is promised.

// Tier is a rough class of a graphics card, from its model name only.
type Tier string

// The tiers.
const (
	TierIntegrated Tier = "integrated"
	TierEntry      Tier = "entry"
	TierMid        Tier = "mid"
	TierHigh       Tier = "high"
	TierUnknown    Tier = "unknown"
)

var (
	nvModelRe  = regexp.MustCompile(`(?i)\b(?:RTX|GTX|GT)\s*(\d{3,4})`)
	amdModelRe = regexp.MustCompile(`(?i)\bRX\s*(\d{3,4})`)
	arcModelRe = regexp.MustCompile(`(?i)\bArc(?:\(TM\))?\s*([AB])(\d)\d\d`)
)

// TierOf reads the tier out of the model name: the class digit of the maker
// (RTX 3070 → 7, RX 7600 → 6). Old generations are one step lower than their
// name says. Workstation cards and unknown names give TierUnknown.
func TierOf(g GPU) Tier {
	if g.Integrated {
		return TierIntegrated
	}
	class, old := 0, false
	if m := nvModelRe.FindStringSubmatch(g.Name); m != nil && !strings.Contains(strings.ToUpper(g.Name), "QUADRO") {
		n, _ := strconv.Atoi(m[1])
		class, old = n/10%10, n < 2000 // GTX 1000, 1600 and before
	} else if m := amdModelRe.FindStringSubmatch(g.Name); m != nil {
		n, _ := strconv.Atoi(m[1])
		switch {
		case n < 1000: // RX 400, 500
			class, old = 5, true
		case n >= 9000: // RX 9070: named like NVIDIA's
			class = n / 10 % 10
		default: // RX 5700, 6800, 7600
			class, old = n/100%10, n < 6000
		}
	} else if m := arcModelRe.FindStringSubmatch(g.Name); m != nil {
		class = map[string]int{"3": 3, "5": 6, "7": 6}[m[2]]
	}
	step := 0
	switch {
	case class == 0:
		return TierUnknown
	case class >= 7:
		step = 2
	case class == 6:
		step = 1
	}
	if old && step > 0 {
		step--
	}
	return []Tier{TierEntry, TierMid, TierHigh}[step]
}

// Fact is one thing about the PC that matters for CS2.
type Fact struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Value   string `json:"value"`
	Meaning string `json:"meaning"`
}

// ProfileChoice is a profile of cs2opt optimize.
type ProfileChoice struct {
	ID      string `json:"id"`
	Why     string `json:"why"`
	Command string `json:"command"` // without "cs2opt" and --apply
}

// Option is one setting that fits or does not fit this hardware.
type Option struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Fit: "do", "try" (measure before and after), "leave" or "avoid".
	Fit     string       `json:"fit"`
	Why     string       `json:"why"`
	Class   advice.Class `json:"class"`
	Command string       `json:"command,omitempty"`
}

// PCProfile is the result of hardware profile.
type PCProfile struct {
	Summary  string          `json:"summary"`
	Laptop   bool            `json:"laptop"`
	GPU      string          `json:"gpu"`
	GPUTier  Tier            `json:"gpuTier"`
	Facts    []Fact          `json:"facts"`
	Profile  ProfileChoice   `json:"profile"`
	Later    []ProfileChoice `json:"alternatives"`
	Options  []Option        `json:"options"`
	Unknown  []string        `json:"unknown"`
	Measured bool            `json:"measured"` // always false: this is derived from the parts, not measured
	Notes    []string        `json:"notes"`
}

// CSV implements the table export.
func (p PCProfile) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, o := range p.Options {
		rows = append(rows, []string{o.ID, o.Title, o.Fit, string(o.Class), o.Command, o.Why})
	}
	return []string{"id", "option", "fit", "class", "command", "why"}, rows
}

// intelHybrid works out performance and efficiency cores. With Hyper-Threading
// only the performance cores have a second thread; Core Ultra desktop CPUs have
// none, so there the name has to do.
func intelHybrid(c CPU) (perf, eff int, ok bool) {
	if c.Vendor != "Intel" {
		return 0, 0, false
	}
	if c.Threads > c.Cores && c.Threads < 2*c.Cores {
		perf = c.Threads - c.Cores
		return perf, c.Cores - perf, true
	}
	return 0, 0, c.Threads == c.Cores && strings.Contains(strings.ToUpper(c.Name), "ULTRA")
}

// BuildProfile judges the parts (pure). mon may be nil.
func BuildProfile(in *Info, mon *display.MainMonitor) PCProfile {
	p := PCProfile{Laptop: in.Laptop, GPUTier: TierUnknown, Facts: []Fact{}, Options: []Option{}, Unknown: []string{}, Later: []ProfileChoice{},
		Notes: []string{"This comes from the parts of the PC, not from a measurement. Measure before and after: cs2opt benchmark run."}}
	fact := func(id, title, value, meaning string) { p.Facts = append(p.Facts, Fact{id, title, value, meaning}) }
	opt := func(id, title, fit, why string, class advice.Class, cmd string) {
		p.Options = append(p.Options, Option{id, title, fit, why, class, cmd})
	}
	unknown := func(s string) { p.Unknown = append(p.Unknown, s) }

	// The card CS2 should run on.
	var gpu *GPU
	for i := range in.GPUs {
		if g := &in.GPUs[i]; !g.Virtual && (gpu == nil || gpu.Integrated && !g.Integrated || gpu.Integrated == g.Integrated && g.VRAMBytes > gpu.VRAMBytes) {
			gpu = g
		}
	}
	if gpu != nil {
		p.GPU, p.GPUTier = gpu.Name, TierOf(*gpu)
	} else {
		unknown("no graphics card found")
	}

	cpu := in.CPU
	perf, eff, hybridCPU := intelHybrid(cpu)
	split := cpu.X3DLayout == X3DOneOf2 || cpu.X3DLayout == X3DUnknown
	switch {
	case cpu.X3DLayout != X3DNone:
		fact("cpu", "Processor", cpu.Name, "3D V-Cache: "+cpu.X3DLayout.note())
	case hybridCPU && eff > 0:
		fact("cpu", "Processor", cpu.Name, fmt.Sprintf("%d fast and %d efficiency cores (worked out from cores and threads). Windows 11 puts the game on the fast ones by itself.", perf, eff))
	case hybridCPU:
		fact("cpu", "Processor", cpu.Name, "Fast and efficiency cores. Windows 11 puts the game on the fast ones by itself.")
	case cpu.Name == "":
		unknown("the processor could not be read")
	default:
		fact("cpu", "Processor", cpu.Name, fmt.Sprintf("%d cores, no special handling needed.", cpu.Cores))
	}

	switch p.GPUTier {
	case TierHigh:
		fact("gpu", "Graphics card", p.GPU, "Fast. At a low resolution such as 1024x768 the processor is usually the limit, not this card.")
	case TierMid:
		fact("gpu", "Graphics card", p.GPU, "Middle class. Which part is the limit depends on resolution and settings: measure it.")
	case TierEntry:
		fact("gpu", "Graphics card", p.GPU, "Entry level or older. Lower video settings help here.")
	case TierIntegrated:
		fact("gpu", "Graphics", p.GPU, "Integrated graphics use the memory of the PC: they are usually the limit, and memory speed counts.")
	default:
		if gpu != nil {
			fact("gpu", "Graphics card", p.GPU, "The name does not tell how fast it is in games: measure what the limit is.")
		}
	}

	mem := in.Memory
	if mem.TotalBytes > 0 {
		v := fmt.Sprintf("%.0f GB %s", float64(mem.TotalBytes)/(1<<30), mem.Type)
		if mem.ConfigMTs > 0 {
			v += fmt.Sprintf("-%d", mem.ConfigMTs)
		}
		m := "Memory speed counts in CS2 when the processor is the limit."
		switch mem.Channels {
		case 1:
			v, m = v+", one channel", "Only one channel: the processor gets half of the possible bandwidth."
		case 2:
			v += ", two channels"
		default:
			unknown("the number of memory channels")
		}
		fact("memory", "Memory", v, m)
	} else {
		unknown("the memory could not be read")
	}
	if mon != nil && mon.MaxHz > 0 {
		fact("monitor", "Main monitor", fmt.Sprintf("%s, %s, up to %d Hz", mon.Name, mon.Current, mon.MaxHz), "The refresh rate has to be set in Windows and in CS2.")
	} else {
		unknown("the monitor could not be read")
	}

	// ---- the profile
	const run = "optimize --profile "
	switch {
	case p.GPUTier == TierEntry || p.GPUTier == TierIntegrated:
		p.Profile = ProfileChoice{"max-fps", "The graphics are likely the limit, and this profile takes load off them.", run + "max-fps"}
		p.Later = append(p.Later, ProfileChoice{"competitive", "If gpu bottleneck says CPU-bound: lower video settings bring nothing then.", run + "competitive"})
	default:
		why := "The balanced choice. "
		switch {
		case p.GPUTier == TierHigh && cpu.X3D:
			why += "Processor and graphics card are both strong for CS2, so there is no need to give up picture quality."
		case p.GPUTier == TierHigh:
			why += "The graphics card is strong, so lower video settings are not expected to bring much."
		default:
			why += "It fits as long as nobody has measured what the limit is."
		}
		p.Profile = ProfileChoice{"competitive", why, run + "competitive"}
		p.Later = append(p.Later, ProfileChoice{"low-latency", "If gpu bottleneck says GPU-bound: it keeps the card below full load.", run + "low-latency"})
	}
	p.Later = append(p.Later, ProfileChoice{"stable-frametime", "For better 1% lows with varying FPS: the frame limit comes from your own benchmark, so run one first.", run + "stable-frametime"})

	// ---- options
	opt("measure", "Find the limit first", "do", "Everything else depends on whether processor or graphics card is the limit. Run it while you play.", advice.ClassProven, "gpu bottleneck")
	if split {
		opt("gamemode", "Game Mode on", "do", "This processor needs it: AMD's driver puts CS2 on the part with the V-Cache only in Game Mode.", advice.ClassProven, "gpu gamemode --enable")
	} else {
		opt("gamemode", "Game Mode on", "leave", "On by default, no measured effect on this kind of processor.", advice.ClassNeutral, "gpu gamemode")
	}
	const oneTest = "In one CS2 test (7800X3D) Balanced and High performance were equal."
	switch {
	case split:
		opt("power-plan", "High performance power plan", "avoid", "It keeps all cores awake, so CS2 can land on the part without V-Cache. Stay on Balanced.", advice.ClassHardware, "power show")
	case in.Laptop:
		opt("power-plan", "High performance power plan", "avoid", "More heat in a laptop can lower the clocks. Use the maker's performance mode and the power adapter.", advice.ClassHardware, "power show")
	case in.ModernStandby != nil && *in.ModernStandby:
		opt("power-plan", "High performance power plan", "leave", "This PC uses Modern Standby, which only allows plans made from Balanced.", advice.ClassHardware, "power show")
	default:
		opt("power-plan", "High performance power plan", "try", oneTest+" Measure it, or leave it.", advice.ClassNeutral, "power set --plan high")
	}
	if hybridCPU {
		opt("affinity", "Pinning CS2 to the fast cores", "avoid", "Windows 11 already does it (Thread Director). A fixed choice often makes it worse.", advice.ClassNeutral, "")
	}
	switch {
	case mem.Channels == 1 && in.Laptop:
		opt("memory-channels", "Second memory module", "do", "One channel halves the memory bandwidth, and CS2 feels that when the processor is the limit. Check if the laptop has a free slot.", advice.ClassProven, "hardware analyze")
	case mem.Channels == 1:
		opt("memory-channels", "Second memory module, or the right slots", "do", "One channel halves the memory bandwidth, and CS2 feels that when the processor is the limit. Two modules belong in slots A2 and B2.", advice.ClassProven, "hardware analyze")
	}
	switch mem.XMP {
	case "likely-off", "possibly-off":
		opt("xmp", "XMP / EXPO in the BIOS", "do", mem.XMPNote, advice.ClassHardware, "hardware analyze")
	case "likely-on":
		opt("xmp", "XMP / EXPO in the BIOS", "leave", "It looks switched on already.", advice.ClassHardware, "hardware analyze")
	}
	if gpu != nil {
		if in.Hybrid {
			opt("gpu-preference", "CS2 on the fast graphics chip", "do", "This PC has two graphics chips, and Windows may choose the slow one.", advice.ClassHardware, "gpu hwaccel --gpu-pref high")
		}
		switch gpu.Vendor {
		case VendorNVIDIA:
			opt("nvidia-driver", "NVIDIA driver settings for CS2", "try", "Look at what the driver uses now. V-Sync and frame limits there override the game.", advice.ClassHardware, "gpu nvidia-profile read")
			if in.Laptop {
				opt("reflex-boost", "Reflex 'Enabled + Boost'", "avoid", "Boost holds the clock up and adds heat. Use 'Enabled' in a laptop.", advice.ClassHardware, "")
			} else {
				opt("undervolt", "Lower power limit or clock cap", "try", "Less heat and noise. It does not raise FPS by itself. Benchmark before and after.", advice.ClassHardware, "gpu undervolt --recommend")
			}
		case VendorAMD:
			opt("anti-lag", "Anti-Lag 2 in CS2", "try", "AMD's counterpart to Reflex, a setting in CS2. One 2026 test: about 4 % more average FPS without it, equal 1% lows; latency was not measured.", advice.ClassExperimental, "")
		}
		opt("hags", "Hardware-accelerated GPU scheduling", "try", "No measured effect in CS2. Change it only if you measure.", advice.ClassNeutral, "gpu hags")
	}
	if mon != nil && mon.MaxHzNow > 0 {
		if mon.Current.RefreshHz < mon.MaxHzNow-1 {
			opt("refresh", "Full refresh rate", "do", fmt.Sprintf("The monitor runs at %d Hz and can do %d Hz at this resolution.", mon.Current.RefreshHz, mon.MaxHzNow), advice.ClassProven,
				fmt.Sprintf("display mode set --refresh %d", mon.MaxHzNow))
		} else {
			opt("refresh", "Full refresh rate", "leave", fmt.Sprintf("Set already: %d Hz at %s.", mon.Current.RefreshHz, display.Size{Width: mon.Current.Width, Height: mon.Current.Height}), advice.ClassProven, "display mode")
		}
		opt("resolution", "4:3 resolution, black bars or stretched", "try", "A matter of taste. A lower resolution brings FPS only when the graphics card is the limit.", advice.ClassHardware, "display profiles")
	}
	kind := "Desktop"
	if in.Laptop {
		kind = "Laptop"
	}
	p.Summary = strings.TrimSuffix(fmt.Sprintf("%s with %s and %s", kind, orNA(cpu.Name), orNA(p.GPU)), " and n/a") + ": start with the profile \"" + p.Profile.ID + "\"."
	return p
}

// mainMonitor is swapped in tests.
var mainMonitor = display.Main

func runProfile(c *cli.Ctx, args []string) error {
	fs := c.Flags("hardware profile", "Read-only. Which optimisation profile and which options fit the parts of this PC, and why.")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	sp := c.UI.Spin("detecting hardware")
	in, err := Detect(c)
	sp.Stop()
	if err != nil {
		return err
	}
	var mon *display.MainMonitor
	if m, err := mainMonitor(); err == nil {
		mon = &m
	} else {
		c.Log.Debug("monitor", "err", err.Error())
	}
	p := BuildProfile(in, mon)
	return c.Emit(p, func() {
		u := c.UI
		u.Header("Hardware profile")
		u.Printf("  %s\n", p.Summary)
		// Lines, because a table would cut off the reasons.
		for _, f := range p.Facts {
			u.Printf("  %s: %s. %s\n", f.Title, f.Value, f.Meaning)
		}
		u.Header("Profile: " + p.Profile.ID)
		u.Printf("  %s  →  cs2opt %s\n", p.Profile.Why, p.Profile.Command)
		for _, l := range p.Later {
			u.Printf("  %s: %s\n", l.ID, l.Why)
		}
		for _, g := range [][2]string{{"do", "Do"}, {"try", "Try, and measure before and after"}, {"leave", "Leave as it is"}, {"avoid", "Avoid"}} {
			title := false
			for _, o := range p.Options {
				if o.Fit != g[0] {
					continue
				}
				if !title {
					u.Header(g[1])
					title = true
				}
				cmd := ""
				if o.Command != "" {
					cmd = "  →  cs2opt " + o.Command
				}
				u.Printf("  %s (class %s): %s%s\n", o.Title, o.Class, o.Why, cmd)
			}
		}
		for _, x := range p.Unknown {
			u.Warn("not known: %s", x)
		}
		for _, n := range p.Notes {
			u.Info("%s", n)
		}
	})
}
