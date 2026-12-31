package engine

import (
	"flag"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	files "github.com/Zazzop/Zazzop-CS2-optimizations/engine"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// profiles maps the names of the app to the profiles of the engine.
var profiles = []struct{ id, engine, title string }{
	{"safe", "SafeCompetitive", "Safe Optimization"},
	{"performance", "AggressiveCompetitive", "Performance Optimization"},
	{"aggressive", "ExtremeExperimental", "Aggressive Optimization"},
}

func profileIDs() string {
	var ids []string
	for _, p := range profiles {
		ids = append(ids, p.id)
	}
	return strings.Join(ids, ", ")
}

// Profile is one Windows profile.
type Profile struct {
	ID            string   `json:"id"`
	EngineProfile string   `json:"engineProfile"`
	Title         string   `json:"title"`
	Summary       string   `json:"summary"`
	Tier          string   `json:"tier"`
	Costs         []string `json:"costs"`
	AppCosts      []string `json:"appCosts"` // only with --remove-apps
	Steps         []string `json:"steps"`
	RemovesApps   bool     `json:"removesApps"`
}

// readProfile takes texts and steps from the engine's own profile files.
func readProfile(id string) (Profile, error) {
	for _, p := range profiles {
		if p.id != id {
			continue
		}
		m, err := readData(path.Join("profiles", p.engine, "profile.psd1"))
		if err != nil {
			return Profile{}, err
		}
		summary, _ := m["Summary"].(string)
		tier, _ := m["Tier"].(string)
		out := Profile{ID: id, EngineProfile: p.engine, Title: p.title, Summary: appWords(summary), Tier: tier, Costs: []string{}, AppCosts: []string{}, Steps: texts(m["Steps"])}
		for _, x := range texts(m["Costs"]) {
			if appCost.MatchString(x) {
				out.AppCosts = append(out.AppCosts, appWords(x))
			} else {
				out.Costs = append(out.Costs, appWords(x))
			}
		}
		out.RemovesApps = slices.Contains(out.Steps, appsStep)
		return out, nil
	}
	return Profile{}, fmt.Errorf("%w: unknown profile %q, there are: %s", cli.ErrUsage, id, profileIDs())
}

// appWords replaces names from the script version: profiles, scripts and
// switches. A text must not send anybody to a file the app does not have.
func appWords(s string) string { return appNames().Replace(s) }

var appNames = sync.OnceValue(func() *strings.Replacer {
	r := []string{"Safe Competitive", "Safe", "Aggressive Competitive", "Performance", "Extreme Experimental", "Aggressive",
		`scripts\Restore.ps1`, "cs2opt rollback", "only after Restore", "only after a rollback", "until Restore", "until a rollback",
		"run Restore without -BackupFile", "run: cs2opt rollback --all", "Run Restore", "Run the rollback", "undone with Restore", "undone with a rollback", "used by Restore", "used for a rollback", "Run Preview to see", "Preview the profile again to see", ", see SECURITY.md", "",
		`scripts\HealthCheck.ps1`, "cs2opt windows healthcheck", "off from Aggressive on", "off from Performance on", "off from Extreme on", "off in Aggressive"}
	for _, o := range options {
		if o.engine != "" {
			r = append(r, "-"+o.engine, "--"+o.Name)
		}
	}
	return strings.NewReplacer(r...)
})

// appsStep cannot be undone, so it only runs when it is asked for by name.
const appsStep = "Apps"

// appCost finds the costs of that step in the list of a profile.
var appCost = regexp.MustCompile(`(?i)\b(apps?|Clock|Game Bar|Paint)\b.*\bremoved\b|removed built-in apps`)

// Option is a switch of "windows profile apply".
type Option struct {
	Name    string   `json:"name"`
	Summary string   `json:"summary"`
	Type    string   `json:"type"` // switch, list or choice
	Values  []string `json:"values,omitempty"`

	engine string // name in the engine; empty: the app handles it itself
}

var options = []Option{
	{Name: "remove-apps", Type: "switch", Summary: "Also remove built-in apps. This cannot be undone: only Microsoft Store brings them back"},
	{Name: "keep-printer", Type: "switch", Summary: "Keep printing and scanning although no printer is installed now", engine: "KeepPrinter"},
	{Name: "keep-bluetooth", Type: "switch", Summary: "Keep Bluetooth although no adapter is found now", engine: "KeepBluetooth"},
	{Name: "keep-wifi", Type: "switch", Summary: "Keep Wi-Fi although no adapter is found now", engine: "KeepWifi"},
	{Name: "keep-onedrive", Type: "switch", Summary: "Keep OneDrive (Safe always keeps it)", engine: "KeepOneDrive"},
	{Name: "keep-startup", Type: "list", Summary: "Startup programs to leave on, names or parts of names with commas in between", engine: "KeepStartup"},
	{Name: "keep-service", Type: "list", Summary: "Services to leave alone, short names with commas in between", engine: "KeepService"},
	{Name: "defender-exclusion", Type: "switch", Summary: "Exclude the CS2 folder from Defender scans. Malware could hide there; it can only shorten loading", engine: "DefenderExclusion"},
	{Name: "hags", Type: "switch", Summary: "Turn on hardware-accelerated GPU scheduling. Helps or hurts depending on card and driver: measure it", engine: "Hags"},
	{Name: "qos-dscp", Type: "switch", Summary: "Mark CS2 traffic for your router. Does nothing unless the router gives marked traffic priority", engine: "QosDscp"},
	{Name: "no-fullscreen-optimizations", Type: "switch", Summary: "Turn fullscreen optimizations off for cs2.exe. No gain was measured in CS2", engine: "NoFullscreenOptimizations"},
	{Name: "reset-tcp", Type: "switch", Summary: "Put TCP settings that other tools changed back to the Windows defaults", engine: "ResetTcp"},
	{Name: "prefer-wifi-5ghz", Type: "switch", Summary: "Let the Wi-Fi adapter prefer the 5 GHz band", engine: "PreferWifi5GHz"},
	{Name: "power-profile", Type: "choice", Summary: "Power plan to use instead of the one that fits the CPU", engine: "PowerProfile",
		Values: []string{"Auto", "LowLatency", "MaxPerformance", "Balanced", "AmdX3D", "IntelHybrid", "WindowsBalanced", "None"}},
	{Name: "power-plan-on-laptop", Type: "switch", Summary: "Use a power plan on a laptop as well. It replaces the tuning of the maker while plugged in", engine: "PowerPlanOnLaptop"},
	{Name: "reset-cpu-tweaks", Type: "switch", Summary: "Put CPU settings that other tools changed back to the Windows defaults", engine: "ResetCpuTweaks"},
}

// optionFlags defines a flag per option and returns a function that collects
// the ones that were given, with the names the engine knows.
func optionFlags(fs *flag.FlagSet) func() (map[string]any, error) {
	on := map[string]*bool{}
	text := map[string]*string{}
	for _, o := range options {
		if o.Type == "switch" {
			on[o.Name] = fs.Bool(o.Name, false, o.Summary)
		} else {
			usage := o.Summary
			if len(o.Values) > 0 {
				usage += ": " + strings.Join(o.Values, ", ")
			}
			text[o.Name] = fs.String(o.Name, "", usage)
		}
	}
	return func() (map[string]any, error) {
		out := map[string]any{}
		for _, o := range options {
			if o.engine == "" {
				continue
			}
			if o.Type == "switch" {
				if *on[o.Name] {
					out[o.engine] = true
				}
				continue
			}
			v := strings.TrimSpace(*text[o.Name])
			if v == "" {
				continue
			}
			if len(o.Values) > 0 {
				i := slices.IndexFunc(o.Values, func(x string) bool { return strings.EqualFold(x, v) })
				if i < 0 {
					return nil, fmt.Errorf("%w: --%s takes one of: %s", cli.ErrUsage, o.Name, strings.Join(o.Values, ", "))
				}
				v = o.Values[i]
			}
			out[o.engine] = v
		}
		return out, nil
	}
}

// ProfileList is the result of `windows profile list`.
type ProfileList struct {
	Profiles    []Profile      `json:"profiles"`
	Options     []Option       `json:"options"`
	Recommended Recommendation `json:"recommended"`
}

func (l ProfileList) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, p := range l.Profiles {
		rows = append(rows, []string{p.ID, p.Title, p.Summary, strings.Join(p.Steps, " "), strings.Join(p.Costs, "; ")})
	}
	return []string{"id", "title", "summary", "steps", "costs"}, rows
}

func runProfileList(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("windows profile list", "Read-only. Start with a preview: cs2opt windows profile apply --profile safe"), args, false); err != nil {
		return err
	}
	l := ProfileList{Options: options, Recommended: recommend(readMachine(c.Reg))}
	for _, p := range profiles {
		x, err := readProfile(p.id)
		if err != nil {
			return err
		}
		l.Profiles = append(l.Profiles, x)
	}
	return c.Emit(l, func() {
		for _, p := range l.Profiles {
			title := p.Title + " (--profile " + p.ID + ")"
			if p.ID == l.Recommended.ID {
				title += ", recommended"
			}
			c.UI.Header(title)
			c.UI.Println("  " + p.Summary)
			c.UI.Println("  Steps: " + strings.Join(p.Steps, ", "))
			c.UI.Println("  Costs:")
			for _, x := range p.Costs {
				c.UI.Println("    - " + x)
			}
			c.UI.Println("  Only with --remove-apps, and not undoable:")
			for _, x := range p.AppCosts {
				c.UI.Println("    - " + x)
			}
		}
		c.UI.Println()
		c.UI.Info("recommended here: %s. %s", l.Recommended.ID, l.Recommended.Reason)
	})
}

// engineVersion is the VERSION file of the engine.
func engineVersion() string {
	b, _ := files.Files.ReadFile("VERSION")
	return strings.TrimSpace(string(b))
}
