package engine

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// checksCSV lists checks as rows.
func checksCSV(lists ...[]Check) ([]string, [][]string) {
	var rows [][]string
	for _, l := range lists {
		for _, x := range l {
			rows = append(rows, []string{x.Check, x.Status, x.Detail})
		}
	}
	return []string{"check", "status", "detail"}, rows
}

func printChecks(c *cli.Ctx, title string, checks []Check) {
	c.UI.Header(title)
	color := map[string]func(string) string{"ok": c.UI.Green, "warn": c.UI.Yellow, "fail": c.UI.Red, "skip": c.UI.Dim}
	var rows [][]string
	for _, x := range checks {
		paint := color[x.Status]
		if paint == nil {
			paint = c.UI.Dim
		}
		rows = append(rows, []string{paint(x.Status), x.Check, x.Detail})
	}
	c.UI.Table([]string{"STATUS", "CHECK", "DETAIL"}, rows)
}

// cleanChecks replaces words that only make sense in the script version.
func cleanChecks(cs []Check) []Check {
	cs = orEmpty(cs)
	for i := range cs {
		cs[i].Detail = appWords(cs[i].Detail)
	}
	return cs
}

func noteRights(c *cli.Ctx) {
	if !c.Elevated {
		c.UI.Info("some checks need administrator rights and are marked as skipped")
	}
}

// Faceit is the result of `windows faceit`.
type Faceit struct {
	Created       string  `json:"created"`
	Elevated      bool    `json:"elevated"`
	RulesReviewed string  `json:"rulesReviewed"`
	Verdict       string  `json:"verdict"` // pass, fail or incomplete
	Checks        []Check `json:"checks"`
}

func (r Faceit) CSV() ([]string, [][]string) { return checksCSV(r.Checks) }

func runFaceit(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("windows faceit", "Read-only. The rules come from the support articles of FACEIT; this tool is not affiliated with FACEIT."), args, false); err != nil {
		return err
	}
	c.UI.Info("checking the requirements of FACEIT Anti-Cheat")
	var r Faceit
	if err := Call(c, Request{Call: "faceit"}, &r); err != nil {
		return err
	}
	r.Checks = cleanChecks(r.Checks)
	return c.Emit(r, func() {
		printChecks(c, "FACEIT readiness: "+r.Verdict, r.Checks)
		c.UI.Info("rules last reviewed on %s, see support.faceit.com for changes", r.RulesReviewed)
		noteRights(c)
	})
}

// Health is the result of `windows healthcheck`.
type Health struct {
	Created  string  `json:"created"`
	Elevated bool    `json:"elevated"`
	LastBoot string  `json:"lastBoot"`
	Verdict  string  `json:"verdict"` // healthy or problems
	Faceit   []Check `json:"faceit"`
	System   []Check `json:"system"`
}

func (r Health) CSV() ([]string, [][]string) { return checksCSV(r.Faceit, r.System) }

func runHealth(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("windows healthcheck", "Read-only. Run it after a change and a restart: it finds what a change broke and what Windows put back."), args, false); err != nil {
		return err
	}
	c.UI.Info("checking services, network, audio, devices, updates and errors since the last start")
	var r Health
	if err := Call(c, Request{Call: "health"}, &r); err != nil {
		return err
	}
	r.Faceit, r.System = cleanChecks(r.Faceit), cleanChecks(r.System)
	return c.Emit(r, func() {
		printChecks(c, "FACEIT readiness", r.Faceit)
		printChecks(c, "System: "+r.Verdict+", started "+r.LastBoot, r.System)
		noteRights(c)
	})
}

// Audit is the result of `windows audit`. It holds no computer, user or
// domain name, address or serial number, so it can be shared.
type Audit struct {
	Created   string `json:"created"`
	Elevated  bool   `json:"elevated"`
	OtherUser bool   `json:"otherUser"` // runs as another account than the one at the desktop
	System    struct {
		Processes       int     `json:"processes"`
		Svchost         int     `json:"svchost"`
		RunningServices int     `json:"runningServices"`
		RAMUsedGB       float64 `json:"ramUsedGB"`
		RAMTotalGB      float64 `json:"ramTotalGB"`
		UptimeMinutes   int     `json:"uptimeMinutes"`
		// As Windows measured the last start; null when it has no record of it.
		BootMs       *int     `json:"bootMs"`
		LogonSeconds *float64 `json:"logonSeconds"` // from sign-in to desktop
		TopProcesses []struct {
			Name string `json:"name"`
			MB   int    `json:"mb"`
		} `json:"topProcesses"`
	} `json:"system"`
	Hardware map[string]bool `json:"hardware"`
	GPUs     []struct {
		Name          string `json:"name"`
		Vendor        string `json:"vendor"`
		DriverVersion string `json:"driverVersion"`
		DriverDate    string `json:"driverDate"`
	} `json:"gpus"`
	// GPUAdvice: what to set in the driver, for the makers `gpu nvidia-profile` does not cover.
	GPUAdvice []struct {
		Vendor string `json:"vendor"`
		Level  string `json:"level"` // Recommended, Optional or Experimental
		Title  string `json:"title"`
		Text   string `json:"text"`
		Source string `json:"source"`
	} `json:"gpuAdvice"`
	Power *struct { // null when it could not be read
		ActiveName    string `json:"activeName"`
		Mode          string `json:"mode"`
		ModernStandby bool   `json:"modernStandby"`
		PolicyLocked  bool   `json:"policyLocked"`
		PCores        int    `json:"pCores"`
		ECores        int    `json:"eCores"`
		Fitting       struct {
			Name string `json:"name"`
			Why  string `json:"why"`
		} `json:"fitting"`
		Values []struct {
			Setting   string `json:"setting"`
			Meaning   string `json:"meaning"`
			PluggedIn *int64 `json:"pluggedIn"`
			Battery   *int64 `json:"battery"`
			Balanced  *int64 `json:"balanced"` // the value of the Windows plan Balanced
		} `json:"values"`
	} `json:"power"`
	Displays []struct {
		Display      int `json:"display"`
		Width        int `json:"width"`
		Height       int `json:"height"`
		RefreshHz    int `json:"refreshHz"`
		MaxRefreshHz int `json:"maxRefreshHz"`
	} `json:"displays"`
	Startup struct {
		Apps      []string `json:"apps"`
		StoreApps []string `json:"storeApps"`
	} `json:"startup"`
	Network []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Status      string `json:"status"`
		LinkSpeed   string `json:"linkSpeed"`
		Settings    []struct {
			Keyword string `json:"keyword"`
			Name    string `json:"name"`
			Value   string `json:"value"`
		} `json:"settings"`
	} `json:"network"`
	Settings []Check `json:"settings"`
	Faceit   []Check `json:"faceit"`
	Verdict  string  `json:"verdict"`
}

func (r Audit) CSV() ([]string, [][]string) { return checksCSV(r.Settings, r.Faceit) }

func runAudit(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("windows audit", "Read-only. The report holds no names, addresses or serial numbers of this PC."), args, false); err != nil {
		return err
	}
	c.UI.Info("collecting the report")
	var r Audit
	if err := Call(c, Request{Call: "audit"}, &r); err != nil {
		return err
	}
	r.Settings, r.Faceit = cleanChecks(r.Settings), cleanChecks(r.Faceit)
	r.System.TopProcesses, r.GPUs, r.Displays, r.Network = orEmpty(r.System.TopProcesses), orEmpty(r.GPUs), orEmpty(r.Displays), orEmpty(r.Network)
	r.Startup.Apps, r.Startup.StoreApps = orEmpty(r.Startup.Apps), orEmpty(r.Startup.StoreApps)
	r.GPUAdvice = orEmpty(r.GPUAdvice)
	if r.Power != nil {
		r.Power.Values, r.Power.Fitting.Why = orEmpty(r.Power.Values), appWords(r.Power.Fitting.Why)
	}
	for i := range r.Network {
		r.Network[i].Settings = orEmpty(r.Network[i].Settings)
	}
	return c.Emit(r, func() {
		s := r.System
		c.UI.Header("Windows audit")
		start := "not recorded by Windows"
		if s.BootMs != nil {
			start = fmt.Sprintf("%.1f s", float64(*s.BootMs)/1000)
		}
		if s.LogonSeconds != nil {
			start += fmt.Sprintf(", %.1f s from sign-in to desktop", *s.LogonSeconds)
		}
		c.UI.KV([][2]string{
			{"Last start", start},
			{"Processes", fmt.Sprintf("%d (%d svchost), %d services running", s.Processes, s.Svchost, s.RunningServices)},
			{"RAM in use", fmt.Sprintf("%.1f of %.1f GB", s.RAMUsedGB, s.RAMTotalGB)},
			{"Startup apps", fmt.Sprintf("%d, and %d Store apps", len(r.Startup.Apps), len(r.Startup.StoreApps))},
		})
		var rows [][]string
		for _, p := range s.TopProcesses {
			rows = append(rows, []string{p.Name, fmt.Sprintf("%d MB", p.MB)})
		}
		c.UI.Table([]string{"PROCESS", "RAM"}, rows)
		if p := r.Power; p != nil {
			c.UI.Header("Power plan: " + p.ActiveName)
			num := func(v *int64) string {
				if v == nil {
					return "-"
				}
				return fmt.Sprint(*v)
			}
			var rows [][]string
			for _, v := range p.Values {
				rows = append(rows, []string{v.Setting, num(v.PluggedIn), num(v.Battery), num(v.Balanced), v.Meaning})
			}
			c.UI.Table([]string{"SETTING", "PLUGGED IN", "BATTERY", "BALANCED", "MEANING"}, rows)
			c.UI.Printf("  fitting power profile: %s (%s)\n", p.Fitting.Name, p.Fitting.Why)
			if p.PolicyLocked {
				c.UI.Warn("a policy chooses the power plan on this PC")
			}
		}
		if len(r.GPUAdvice) > 0 {
			c.UI.Header("Graphics driver: set it yourself, this tool does not")
			for _, x := range r.GPUAdvice {
				c.UI.Printf("  %s, %s: %s\n      %s\n", x.Vendor, strings.ToLower(x.Level), x.Title, x.Text)
			}
		}
		printChecks(c, "Settings", r.Settings)
		printChecks(c, "FACEIT readiness: "+r.Verdict, r.Faceit)
		noteRights(c)
	})
}

const explainUsage = "Read-only. Shows only what a profile changes; --all adds everything it leaves alone.\n" +
	"  cs2opt windows explain                       services, tasks and apps that a profile changes\n" +
	"  cs2opt windows explain --show services --all every service of this PC, with the reason"

// Actions says what each profile does: leave, keep (there is a reason, see
// why), disable, remove, or off (is off already).
type Actions struct {
	Safe        string `json:"safe"`
	Performance string `json:"performance"`
	Aggressive  string `json:"aggressive"`
}

func (a Actions) touched() bool {
	return slices.ContainsFunc([]string{a.Safe, a.Performance, a.Aggressive}, func(s string) bool { return s != "leave" && s != "keep" })
}

// ExplainRow is one service, scheduled task or app.
type ExplainRow struct {
	Name     string   `json:"name"`
	Title    string   `json:"title,omitempty"`
	Category string   `json:"category"`
	State    string   `json:"state,omitempty"`
	Start    string   `json:"start,omitempty"`
	Actions  Actions  `json:"actions"`
	Why      string   `json:"why"`
	NeededBy []string `json:"neededBy,omitempty"`
}

// Feature is an installed Windows feature. No profile removes one.
type Feature struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Advice string `json:"advice"`
	Note   string `json:"note"`
}

// Explain is the result of `windows explain`.
type Explain struct {
	Services []ExplainRow `json:"services"`
	Tasks    []ExplainRow `json:"tasks"`
	Apps     []ExplainRow `json:"apps"`
	Features []Feature    `json:"features"`
}

func (r Explain) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, l := range []struct {
		kind string
		rows []ExplainRow
	}{{"service", r.Services}, {"task", r.Tasks}, {"app", r.Apps}} {
		for _, x := range l.rows {
			rows = append(rows, []string{l.kind, x.Name, x.Title, x.Category, x.State, x.Actions.Safe, x.Actions.Performance, x.Actions.Aggressive, x.Why})
		}
	}
	return []string{"kind", "name", "title", "category", "state", "safe", "performance", "aggressive", "why"}, rows
}

type explainRow struct {
	Name, Title, Category, Kind, State, Start, Why string
	Safe, Aggressive, Extreme                      string
	NeededBy                                       []string
}

type explainAnswer struct {
	Services, Tasks, Apps []explainRow
	Features              []Feature
}

func runExplain(c *cli.Ctx, args []string) error {
	fs := c.Flags("windows explain", explainUsage)
	show := fs.String("show", "", "only one part: services, tasks, apps or features")
	all := fs.Bool("all", false, "also what no profile changes")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	parts := []string{"services", "tasks", "apps", "features"}
	if *show != "" {
		if !slices.Contains(parts, strings.ToLower(*show)) {
			return fmt.Errorf("%w: --show takes one of: %s", cli.ErrUsage, strings.Join(parts, ", "))
		}
		parts = []string{strings.ToLower(*show)}
	}
	c.UI.Info("reading %s", strings.Join(parts, ", "))
	var a explainAnswer
	if err := Call(c, Request{Call: "explain", Show: parts}, &a); err != nil {
		return err
	}
	// The window reads JSON and has its own filter: it gets every row.
	keepAll := *all || c.Opts.JSON
	r := Explain{Services: []ExplainRow{}, Tasks: []ExplainRow{}, Apps: []ExplainRow{}, Features: orEmpty(a.Features)}
	for _, l := range []struct {
		to   *[]ExplainRow
		from []explainRow
	}{{&r.Services, a.Services}, {&r.Tasks, a.Tasks}, {&r.Apps, a.Apps}} {
		for _, x := range l.from {
			row := ExplainRow{Name: x.Name, Title: x.Title, Category: cmp.Or(x.Category, x.Kind), State: x.State, Start: x.Start, Why: appWords(x.Why), NeededBy: x.NeededBy,
				Actions: Actions{strings.ToLower(x.Safe), strings.ToLower(x.Aggressive), strings.ToLower(x.Extreme)}}
			if keepAll || row.Actions.touched() {
				*l.to = append(*l.to, row)
			}
		}
	}
	return c.Emit(r, func() {
		for _, l := range []struct {
			title string
			rows  []ExplainRow
		}{{"Services", r.Services}, {"Scheduled tasks", r.Tasks}, {"Apps", r.Apps}} {
			if len(l.rows) == 0 {
				continue
			}
			c.UI.Header(l.title)
			var rows [][]string
			for _, x := range l.rows {
				rows = append(rows, []string{x.Name, x.Category, x.Actions.Safe, x.Actions.Performance, x.Actions.Aggressive, x.Why})
			}
			c.UI.Table([]string{"NAME", "CATEGORY", "SAFE", "PERFORMANCE", "AGGRESSIVE", "WHY"}, rows)
		}
		if len(r.Features) > 0 {
			c.UI.Header("Windows features (report only)")
			var rows [][]string
			for _, x := range r.Features {
				rows = append(rows, []string{x.Name, x.Kind, x.Advice, x.Note})
			}
			c.UI.Table([]string{"NAME", "KIND", "ADVICE", "NOTE"}, rows)
		}
		if !keepAll {
			c.UI.Info("only what a profile changes; --all lists the rest as well")
		}
	})
}
