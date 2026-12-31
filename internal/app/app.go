// Package app wires every module's commands into one CLI application.
package app

import (
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/bench"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cs2"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/display"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/engine"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/gpu"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/netx"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/power"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/system"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/webui"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/win"
)

// modules lists every feature package's command set.
var modules = []func() []*cli.Command{
	cs2.Commands, netx.Commands, hw.Commands, gpu.Commands, power.Commands,
	bench.Commands, display.Commands, win.Commands, system.Commands, engine.Commands,
}

func init() {
	// Cross-module hooks (kept as function values to avoid import cycles).
	cs2.MaxRefreshAtFunc = display.MaxRefreshAt
	cs2.GPUVendorFunc = func(c *cli.Ctx) (string, error) {
		in, err := hw.Detect(c)
		if err != nil {
			return "", err
		}
		if g := in.PrimaryGPU(); g != nil {
			return g.Vendor, nil
		}
		return "", nil
	}
	HardwareSummary = func(c *cli.Ctx) (any, error) { return hw.Detect(c) }
}

// Build assembles the application.
func Build() *cli.App {
	a := cli.NewApp()
	a.Group("scan", "One-shot system + CS2 scan with prioritised recommendations")
	a.Group("cs2", "CS2 settings, config library, launch options, resolution, autoexec, GSI")
	a.Group("benchmark", "Measured frame times: record, import, history, compare, report")
	a.Group("pro", "Competitive profiles (low latency, max FPS, stable frametime, balanced)")
	a.Group("display", "Monitors, resolution, refresh rate, black bars or stretched, ZOWIE setups")
	a.Group("gpu", "Graphics card, driver, NVIDIA settings for CS2, bottleneck, undervolt assistant")
	a.Group("power", "Power plan analysis and opt-in switching")
	a.Group("network", "Ping, monitor, servers, bufferbloat, DNS, TCP, MTU, adapter, background traffic")
	a.Group("windows", "Tweaks, debloat, cleanup, restore point, SFC/DISM, devices, updates")
	a.Group("system", "Startup, scheduled tasks, services, processes, USB")
	a.Group("hardware", "What is in this PC, and which profile and options fit it")
	a.Group("health", "System health check")
	a.Group("recommend", "Evidence-ranked optimisation recommendations")
	a.Group("report", "Export a full report (JSON) of the current system state")
	a.Group("rollback", "Undo any change this tool made")
	a.Group("tools", "Helper tools (PresentMon) status and download")
	a.Group("optimize", "Measure, apply, verify, keep or roll back: profiles and selected recommendations")
	a.Group("ui", "The app window: dashboard and all modules")
	a.Group("menu", "Interactive menu in the terminal")
	a.Group("version", "Show version and build information")
	a.Group("doctor", "Self-check of cs2opt: folders, settings, history, backups, tools")
	a.Group("data", "cs2opt's own history and settings: status, check, export, import, backup, restore")

	a.Add(&cli.Command{Path: "version", Summary: "Show version, commit, build time and toolchain", Run: runVersion},
		&cli.Command{Path: "doctor", Summary: "Check cs2opt itself: folders, settings, history, backups, helper tools", Run: runDoctor})
	a.Add(&cli.Command{Path: "menu", Summary: "Interactive menu in the terminal", Hidden: true, Run: func(c *cli.Ctx, _ []string) error {
		a.RunMenu(c)
		return nil
	}})
	a.Add(dataCommands()...)
	a.Add(rollbackCommands()...)
	a.Add(analysisCommands(a)...)
	a.Add(optimizeCommands(a)...)
	for _, m := range modules {
		a.Add(m()...)
	}

	a.Add(webui.Commands(a)...)

	addAliases(a)

	a.Banner = hw.Banner
	a.Menu = []cli.MenuItem{
		{Title: "CS2 Optimization", Prefixes: []string{"cs2", "display"}},
		{Title: "FPS Benchmark", Prefixes: []string{"benchmark", "tools"}},
		{Title: "GPU & Performance", Prefixes: []string{"gpu", "power"}},
		{Title: "Network Optimization", Prefixes: []string{"network"}},
		{Title: "Windows Optimization", Prefixes: []string{"windows"}},
		{Title: "System Control", Prefixes: []string{"system"}},
		{Title: "Driver & Hardware Analysis", Prefixes: []string{"hardware", "gpu driver", "windows chipset"}},
		{Title: "Pro Configurations", Prefixes: []string{"pro", "optimize"}},
		{Title: "System Health Check", Prefixes: []string{"health", "scan", "doctor"}},
		{Title: "Optimization Recommendations", Prefixes: []string{"recommend"}},
		{Title: "Before/After Comparison", Prefixes: []string{"benchmark compare", "benchmark list", "benchmark show"}},
		{Title: "Restore & Rollback", Prefixes: []string{"rollback", "windows restorepoint"}},
		{Title: "Export Reports", Prefixes: []string{"report", "data"}},
	}
	return a
}

// addAliases registers alternative command names. The canonical names of
// v1.0.0 stay as they are.
func addAliases(a *cli.App) {
	for _, x := range [][2]string{
		{"optimize recommend", "recommend"},
		{"report generate", "report"},
		{"windows services", "system services"},
		{"windows startup", "system startup"},
		{"windows tasks", "system tasks"},
		{"windows processes", "system processes"},
		{"network adapter", "network nic"},
	} {
		a.Alias(x[0], x[1])
	}
}

func runVersion(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("version", ""), args, false); err != nil {
		return err
	}
	b := core.BuildInfo()
	return c.Emit(b, func() {
		c.UI.Println("cs2opt " + b.Version)
		state := ""
		if b.Modified {
			state = " (modified source tree)"
		}
		c.UI.KV([][2]string{{"Commit", orText(b.Commit, "unknown") + state}, {"Commit time", orText(b.BuildTime, "unknown")},
			{"Toolchain", b.Go + " " + b.Platform}})
		for _, d := range b.Deps {
			c.UI.KV([][2]string{{"Dependency", d.Path + " " + d.Version}})
		}
	})
}
