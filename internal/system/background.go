package system

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/win/winsvc"
)

const backgroundUsage = "Software of other companies that starts with Windows, with the memory and processor time it uses now.\n" +
	"No profile switches these off: only what you name with --disable changes, and a rollback switches it on again.\n" +
	"  cs2opt windows background                                        list\n" +
	"  cs2opt windows background --disable \"service:AnyDesk\"            preview\n" +
	"  cs2opt windows background --disable \"AnyDesk; Spotify\" --apply   by name, several with a semicolon\n" +
	"Anti-cheat, drivers, security, VPN, backup and update programs are refused."

// Startup tasks of Store apps. State is a StartupTaskState: 2 is on, 1 is
// "off by the user", which is what Settings > Apps > Startup writes. Microsoft
// does not document the key, so no profile uses it.
const (
	storeStartupKey = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\SystemAppData`
	storeOff        = 1
	storeOn         = 2
)

// BackgroundItem is a program that starts with Windows.
type BackgroundItem struct {
	Key       string  `json:"key"`  // for --disable
	Type      string  `json:"type"` // service, startup or store
	Name      string  `json:"name"`
	Title     string  `json:"title"`
	Program   string  `json:"program,omitempty"`
	Processes int     `json:"processes"`
	Memory    uint64  `json:"memoryBytes"`
	CPU       float64 `json:"cpuPercent"` // average share of one core since the program started
	Keep      string  `json:"keep"`       // why it cannot be switched off here; empty: it can

	startup StartupEntry
	service winsvc.Service
}

// BackgroundReport is the result of `windows background`.
type BackgroundReport struct {
	Items []BackgroundItem `json:"items"`
	Free  int              `json:"canSwitchOff"`
}

func (r BackgroundReport) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, x := range r.Items {
		rows = append(rows, []string{x.Key, x.Title, fmt.Sprint(x.Processes), fmt.Sprint(x.Memory), fmt.Sprintf("%.1f", x.CPU), x.Keep, x.Program})
	}
	return []string{"key", "title", "processes", "memoryBytes", "cpuPercent", "keep", "program"}, rows
}

// backgroundKeep lists what must stay on, matched at the start of a word in the
// name, the title and the path.
var backgroundKeep = []struct {
	why string
	re  *regexp.Regexp
}{
	{"anti-cheat", keepWords(`faceit|steam client service|steamservice|easyanticheat|easy anti-cheat|eaanticheat|battleye|beservice|vgc\b|vgk\b|vgtray|vanguard|esea\b`)},
	{"driver, sound or cooling", keepWords(`nvidia|nvdisplay|nvcontainer|nvbroadcast|amd|radeon|realtek|rtk|igfx|igcc|intel\(r\) graphics|audio|nahimic|sonic studio|dolby|dts|waves|synaptics|elan|thunderbolt|nzxt|fan ?control|l-connect`)},
	{"security or VPN", keepWords(`defender|securityhealth|bitdefender|kaspersky|avast|avg|eset|egui|norton|malwarebytes|mbam|mcafee|sophos|webroot|trend micro|avira|f-secure|panda security|comodo|360safe|360tray|huorong|hipstray|g data|drweb|zonealarm|totalav|emsisoft|ahnlab|nordvpn|protonvpn|proton vpn|windscribe|mullvad|expressvpn|surfshark|wireguard|openvpn|tailscale|cloudflare|cisco|forti|globalprotect|zerotier`)},
	{"security updates", keepWords(`edgeupdate|microsoftedgeupdate|google ?updat|gupdate|mozilla ?maintenance|brave ?(?:elevation|update)|clicktorun`)},
	{"backup", keepWords(`acronis|macrium|veeam|backblaze`)},
}

func keepWords(words string) *regexp.Regexp { return regexp.MustCompile(`(?i)\b(?:` + words + `)`) }

var userFolder = regexp.MustCompile(`(?i)[a-z]:\\users\\[^\\"]+\\`)

// keepReason says why a program must stay on. The profile folder is left out:
// a Windows account called "Nvidia" keeps nothing on.
func keepReason(name, title, exe string) string {
	if g, ok := neverTouchServices[strings.ToUpper(name)]; ok {
		return "needed: " + g
	}
	if strings.Contains(strings.ToLower(exe), `\driverstore\`) {
		return "driver"
	}
	text := userFolder.ReplaceAllString(name+" "+title+" "+exe, `\`)
	for _, k := range backgroundKeep {
		if k.re.MatchString(text) {
			return k.why
		}
	}
	return ""
}

func windowsDir() string {
	if d := os.Getenv("SystemRoot"); d != "" {
		return d
	}
	return `C:\Windows`
}

// serviceExe returns the program of a service path, which has more forms than
// a command line: \??\C:\x.exe, \SystemRoot\x.exe, system32\x.exe.
func serviceExe(imagePath string) string {
	exe := ExtractExe(strings.TrimPrefix(imagePath, `\??\`))
	low := strings.ToLower(exe)
	switch {
	case strings.HasPrefix(low, `\systemroot\`):
		return windowsDir() + exe[len(`\systemroot`):]
	case strings.HasPrefix(low, `system32\`):
		return windowsDir() + `\` + exe
	}
	return exe
}

// partOfWindows tells programs of Windows from those of others. Driver
// packages bring their own programs into the Windows folder.
func partOfWindows(exe string) bool {
	return under(exe, windowsDir()) && !under(exe, windowsDir()+`\System32\DriverStore`)
}

func under(path, dir string) bool {
	return len(path) > len(dir) && path[len(dir)] == '\\' && strings.EqualFold(path[:len(dir)], dir)
}

func hasFolder(exe string) bool {
	return len(exe) > 3 && exe[1] == ':' && strings.Contains(exe[3:], `\`)
}

// use adds up some processes. The processor share counts from the start of the
// oldest one.
func (x *BackgroundItem) use(ps []RawProc, now time.Time) {
	var cpu, age float64
	for _, p := range ps {
		x.Processes++
		x.Memory += p.PrivateWS
		cpu += float64(p.CPU100ns) / 1e7
		if !p.Started.IsZero() {
			age = max(age, now.Sub(p.Started).Seconds())
		}
	}
	if age > 0 {
		x.CPU = 100 * cpu / age
	}
}

// inFolderOf returns the processes in the folder of a startup program or below
// it: Discord starts Update.exe, which starts app-1.0\Discord.exe.
func inFolderOf(exe string, ps []RawProc) []RawProc {
	if !hasFolder(exe) || partOfWindows(exe) {
		return nil
	}
	dir := filepath.Dir(exe)
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramData", "LOCALAPPDATA", "APPDATA"} {
		if strings.EqualFold(dir, os.Getenv(v)) {
			return nil // a program directly in a shared folder says nothing about its neighbours
		}
	}
	var out []RawProc
	for _, p := range ps {
		if p.Path != "" && under(p.Path, dir) {
			out = append(out, p)
		}
	}
	return out
}

// ReadBackground lists everything of other companies that starts with Windows.
func ReadBackground(c *cli.Ctx) ([]BackgroundItem, error) {
	ss, err := winsvc.Default.List()
	if err != nil {
		return nil, fmt.Errorf("service enumeration failed: %w", err)
	}
	ps, err := sampler.Snapshot()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := []BackgroundItem{}
	for _, s := range ss {
		if s.Start != winsvc.StartAuto && s.Start != winsvc.StartDelayed {
			continue
		}
		exe := serviceExe(s.ImagePath)
		if !hasFolder(exe) || partOfWindows(exe) {
			continue
		}
		x := BackgroundItem{Key: "service:" + s.Name, Type: "service", Name: s.Name, Title: s.DisplayName, Program: exe, Keep: keepReason(s.Name, s.DisplayName, exe), service: s}
		if x.Title == "" {
			x.Title = s.Name
		}
		if need := neededBy(s, ss); x.Keep == "" && need != "" {
			x.Keep = "needed by the service " + need
		}
		if s.PID != 0 {
			if i := slices.IndexFunc(ps, func(p RawProc) bool { return p.PID == s.PID }); i >= 0 {
				x.use(ps[i:i+1], now)
			}
		}
		out = append(out, x)
	}
	for _, e := range ReadStartup(c.Reg) {
		if !e.Enabled || e.ReadOnly {
			continue
		}
		x := BackgroundItem{Key: "startup:" + e.Source + ":" + e.Name, Type: "startup", Name: e.Name, Title: e.Name, Program: e.Target, Keep: keepReason(e.Name, "", e.Command), startup: e}
		if x.Keep == "" && partOfWindows(e.Target) {
			x.Keep = "part of Windows"
		}
		x.use(inFolderOf(e.Target, ps), now)
		out = append(out, x)
	}
	for _, t := range storeTasks(c.Reg) {
		out = append(out, BackgroundItem{Key: "store:" + t.pkg + `\` + t.id, Type: "store", Name: t.name, Title: t.name + " (Store app)", Keep: keepReason(t.name, "", "")})
	}
	slices.SortStableFunc(out, func(a, b BackgroundItem) int {
		if (a.Keep == "") != (b.Keep == "") {
			if a.Keep == "" {
				return -1
			}
			return 1
		}
		if a.Memory != b.Memory {
			if a.Memory > b.Memory {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return out, nil
}

// neededBy names a service that is switched on and depends on this one.
func neededBy(s winsvc.Service, all []winsvc.Service) string {
	for _, d := range s.Dependents {
		if o, ok := winsvc.Find(all, d); ok && o.Start != winsvc.StartDisabled {
			return o.Name
		}
	}
	return ""
}

type storeTask struct{ pkg, id, name string }

func storeTasks(reg core.Registry) []storeTask {
	var out []storeTask
	pkgs, _ := reg.Subkeys("HKCU", storeStartupKey)
	for _, p := range pkgs {
		ids, _ := reg.Subkeys("HKCU", storeStartupKey+`\`+p)
		for _, id := range ids {
			if v, err := reg.Get("HKCU", storeStartupKey+`\`+p+`\`+id, "State"); err == nil && v.Equal(core.Dword(storeOn)) {
				name, _, _ := strings.Cut(p, "_") // the rest is a hash of the publisher
				out = append(out, storeTask{p, id, name})
			}
		}
	}
	return out
}

func runBackground(c *cli.Ctx, args []string) error {
	fs := c.Flags("windows background", backgroundUsage)
	disable := fs.String("disable", "", "switch these off: keys or names from the list, with a semicolon in between")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	items, err := ReadBackground(c)
	if err != nil {
		return err
	}
	if *disable != "" {
		return disableBackground(c, items, *disable)
	}
	r := BackgroundReport{Items: items}
	for _, x := range items {
		if x.Keep == "" {
			r.Free++
		}
	}
	return c.Emit(r, func() {
		u := c.UI
		u.Header(fmt.Sprintf("Starts with Windows — %d you can switch off", r.Free))
		var free, kept [][]string
		for _, x := range items {
			use := []string{"-", "-"}
			if x.Processes > 0 {
				use = []string{fmt.Sprintf("%d MB", x.Memory>>20), fmt.Sprintf("%.1f %%", x.CPU)}
			}
			if x.Keep == "" {
				free = append(free, []string{x.Title, use[0], use[1], x.Key})
			} else {
				kept = append(kept, []string{x.Title, use[0], use[1], x.Keep})
			}
		}
		if len(free) > 0 {
			u.Table([]string{"PROGRAM", "RAM", "CPU", "KEY"}, free)
		}
		if len(kept) > 0 {
			u.Header("Stays on")
			u.Table([]string{"PROGRAM", "RAM", "CPU", "WHY"}, kept)
		}
		u.Info("CPU: average share of one core since the program started. Free memory alone does not raise FPS; a program that keeps the processor busy can cost some.")
		u.Info("switch off with: cs2opt windows background --disable \"KEY\"")
	})
}

// pickBackground finds what the user named. A name that fits nothing, or
// something that must stay, stops everything: a typing mistake must not lead to
// half of a list being switched off.
func pickBackground(items []BackgroundItem, wanted string) ([]BackgroundItem, error) {
	var out []BackgroundItem
	for _, w := range strings.Split(wanted, ";") {
		if w = strings.TrimSpace(w); w == "" {
			continue
		}
		n := 0
		for _, x := range items {
			if !strings.EqualFold(x.Key, w) && !strings.EqualFold(x.Name, w) {
				continue
			}
			n++
			if x.Keep != "" {
				return nil, fmt.Errorf("refusing to switch off %s: %s", x.Title, x.Keep)
			}
			if !slices.ContainsFunc(out, func(o BackgroundItem) bool { return o.Key == x.Key }) {
				out = append(out, x)
			}
		}
		if n == 0 {
			return nil, fmt.Errorf("%w: %q is not among the programs that start with Windows (see: cs2opt windows background)", cli.ErrUsage, w)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: --disable needs a name from the list", cli.ErrUsage)
	}
	return out, nil
}

func disableBackground(c *cli.Ctx, items []BackgroundItem, wanted string) error {
	picked, err := pickBackground(items, wanted)
	if err != nil {
		return err
	}
	plan := cli.Plan{Title: "Background programs", PerUserProfile: slices.ContainsFunc(picked, func(x BackgroundItem) bool { return x.Type != "service" })}
	for _, x := range picked {
		ch := cli.Change{Target: x.Title, From: "starts with Windows", To: "off", Note: "from the next sign-in; what runs now keeps running"}
		if x.Type == "service" {
			ch = cli.Change{Target: "service " + x.Name, From: x.service.Start, To: winsvc.StartDisabled, Note: x.Title + ": off after a restart. The program it belongs to may not work without it"}
		}
		plan.Changes = append(plan.Changes, ch)
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	var errs []error
	for _, x := range picked {
		if err := x.disable(c, ss); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", x.Title, err))
			continue
		}
		c.UI.OK("%s is off", x.Title)
	}
	return errors.Join(errs...)
}

func (x BackgroundItem) disable(c *cli.Ctx, ss *journal.Session) error {
	switch x.Type {
	case "service":
		before := svcState{Name: x.Name, Start: x.service.Start, Other: true}
		return ss.Do(c, kindService, "service "+x.Name, before, svcState{Name: x.Name, Start: winsvc.StartDisabled, Other: true}, func() error {
			return winsvc.Default.SetStart(x.Name, winsvc.StartDisabled)
		})
	case "startup":
		off := core.RegValue{Exists: true, Type: "BINARY", Bin: ApprovedBytes(false, time.Now())}
		_, err := journal.SetRegistry(c, ss, c.Reg, x.startup.hive, x.startup.approved, x.startup.Name, off)
		return err
	}
	_, err := journal.SetRegistry(c, ss, c.Reg, "HKCU", storeStartupKey+`\`+strings.TrimPrefix(x.Key, "store:"), "State", core.Dword(storeOff))
	return err
}

// validOther checks the journal entry of a service that `windows background`
// switched off: it can only go back to automatic, and never touches a service
// that this tool protects.
func validOther(s svcState) error {
	if s.Name == "" || strings.ContainsAny(s.Name, `\/`) {
		return fmt.Errorf("invalid service name %q", s.Name)
	}
	if why := keepReason(s.Name, "", ""); why != "" {
		return fmt.Errorf("service %s is protected (%s)", s.Name, why)
	}
	if s.Start != winsvc.StartAuto && s.Start != winsvc.StartDelayed {
		return fmt.Errorf("invalid start type %q", s.Start)
	}
	return nil
}

func revertOther(reg core.Registry, s svcState) error {
	path, err := reg.Get("HKLM", templateKey(s.Name), "ImagePath")
	if err != nil {
		return err
	}
	if !path.Exists {
		return nil // uninstalled since: nothing is left to switch on
	}
	if partOfWindows(serviceExe(path.Str)) {
		return fmt.Errorf("%s is a service of Windows now, not changed", s.Name)
	}
	return winsvc.Default.SetStart(s.Name, s.Start)
}
