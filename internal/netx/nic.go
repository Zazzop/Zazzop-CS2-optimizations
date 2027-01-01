package netx

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// NIC advanced properties are identified by RegistryKeyword only: display
// names and values are localized by the driver (Turkish on the test PC).
// Standardized "*" keywords: docs/research/network.md §7.2 and
// https://learn.microsoft.com/en-us/windows-hardware/drivers/network/enumeration-keywords

// Tune groups. Only documented switches are part of the default profile.
const (
	tuneEEE     = "eee"     // IEEE 802.3az, documented by Microsoft, Intel and Dell
	tunePower   = "power"   // documented Windows device power saving
	tuneVendor  = "vendor"  // vendor power saving without public documentation: --vendor-power-saving
	tuneIM      = "im"      // --experimental-interrupt-moderation
	tuneDefault = "default" // back to the driver default: --repair
)

// kwInfo classifies one keyword.
type kwInfo struct {
	Group   string
	Class   advice.Class
	Tune    string // one of the groups above, "" = report only
	Desired string // value for the latency profile; "" for tuneDefault
	Note    string
}

const (
	noteVendor  = "vendor power saving on the running link. The vendor publishes no measurements and no description, so it is opt-in"
	noteOffload = "work the adapter takes over from the CPU. Microsoft advises to leave it on; the driver default is right"
)

var nicCatalog = map[string]kwInfo{
	// Energy-Efficient Ethernet: Intel documents "a small amount of network
	// latency" when a sleeping link wakes up. Microseconds, and only when both
	// ends of the cable use it.
	"*EEE":                 {"energy saving", advice.ClassHardware, tuneEEE, "0", "Energy-Efficient Ethernet (802.3az): waking the link adds microseconds; a known cause of link drops with some chips and switches"},
	"EEE":                  {"energy saving", advice.ClassHardware, tuneEEE, "0", "Energy-Efficient Ethernet (802.3az) under a vendor name"},
	"EEELinkAdvertisement": {"energy saving", advice.ClassHardware, tuneEEE, "0", "Energy-Efficient Ethernet (802.3az), Intel's name"},
	// Vendor modes.
	"AdvancedEEE":            {"vendor energy saving", advice.ClassExperimental, tuneVendor, "0", "Realtek: " + noteVendor},
	"EnableGreenEthernet":    {"vendor energy saving", advice.ClassExperimental, tuneVendor, "0", "Realtek: " + noteVendor},
	"GreenEthernet":          {"vendor energy saving", advice.ClassExperimental, tuneVendor, "0", "ASIX and others: " + noteVendor},
	"GigaLite":               {"vendor energy saving", advice.ClassExperimental, tuneVendor, "0", "Realtek: " + noteVendor},
	"PowerSavingMode":        {"vendor energy saving", advice.ClassExperimental, tuneVendor, "0", "Realtek: " + noteVendor},
	"AutoDisableGigabit":     {"vendor energy saving", advice.ClassExperimental, tuneVendor, "0", "Realtek: " + noteVendor},
	"ULPMode":                {"vendor energy saving", advice.ClassExperimental, tuneVendor, "0", "Intel: works only while the cable is unplugged, so it cannot change a match"},
	"SipsEnabled":            {"vendor energy saving", advice.ClassExperimental, tuneVendor, "0", "Intel: " + noteVendor},
	"ReduceSpeedOnPowerDown": {"vendor energy saving", advice.ClassExperimental, tuneVendor, "0", "Intel: lower link speed while the PC sleeps, so it cannot change a match"},
	// Device power saving.
	"*SelectiveSuspend": {"power", advice.ClassHardware, tunePower, "0", "Windows may suspend an idle adapter, mostly USB. It never happens during a match (there is always traffic), but waking up can fail"},
	"*IdleRestriction":  {"power", advice.ClassNeutral, "", "", "1 = the adapter may power down only while nobody uses the PC"},
	// Interrupt moderation: Microsoft suggests turning it off only where
	// microseconds count, and warns about the CPU load.
	"*InterruptModeration":    {"interrupts", advice.ClassExperimental, tuneIM, "0", "off = microseconds less delay in the adapter for more interrupts and CPU time; opt-in"},
	"ITR":                     {"interrupts", advice.ClassExperimental, "", "", "Intel interrupt moderation rate (vendor values; not changed automatically)"},
	"IMR":                     {"interrupts", advice.ClassExperimental, "", "", "vendor interrupt moderation rate (not changed automatically)"},
	"InterruptModerationRate": {"interrupts", advice.ClassExperimental, "", "", "vendor interrupt moderation rate (not changed automatically)"},
	// Back to the driver default with --repair.
	"*RSS":                       {"cpu", advice.ClassHardware, tuneDefault, "", "spreads receive work over several cores; off puts all of it on one"},
	"*IPChecksumOffloadIPv4":     {"offload", advice.ClassHardware, tuneDefault, "", noteOffload},
	"*TCPChecksumOffloadIPv4":    {"offload", advice.ClassHardware, tuneDefault, "", noteOffload},
	"*TCPChecksumOffloadIPv6":    {"offload", advice.ClassHardware, tuneDefault, "", noteOffload},
	"*UDPChecksumOffloadIPv4":    {"offload", advice.ClassHardware, tuneDefault, "", noteOffload},
	"*UDPChecksumOffloadIPv6":    {"offload", advice.ClassHardware, tuneDefault, "", noteOffload},
	"*TCPUDPChecksumOffloadIPv4": {"offload", advice.ClassHardware, tuneDefault, "", noteOffload},
	"*TCPUDPChecksumOffloadIPv6": {"offload", advice.ClassHardware, tuneDefault, "", noteOffload},
	"*LsoV1IPv4":                 {"offload", advice.ClassNeutral, tuneDefault, "", "TCP send offload; no effect on CS2's UDP, keep the default"},
	"*LsoV2IPv4":                 {"offload", advice.ClassNeutral, tuneDefault, "", "TCP send offload; no effect on CS2's UDP, keep the default"},
	"*LsoV2IPv6":                 {"offload", advice.ClassNeutral, tuneDefault, "", "TCP send offload; no effect on CS2's UDP, keep the default"},
	"*FlowControl":               {"link", advice.ClassNeutral, tuneDefault, "", "pause frames, used only when the adapter or switch is overloaded; no shown benefit from changing it"},
	// Report only.
	"*SpeedDuplex":       {"link", advice.ClassRegression, "", "", "0 = Auto Negotiation, which is right for every normal switch"},
	"*RscIPv4":           {"offload", advice.ClassNeutral, "", "", "TCP-only receive coalescing; no effect on CS2's UDP"},
	"*RscIPv6":           {"offload", advice.ClassNeutral, "", "", "TCP-only receive coalescing; no effect on CS2's UDP"},
	"*UdpRsc":            {"offload", advice.ClassExperimental, "", "", "UDP receive coalescing (Windows 11 24H2 and later); no evidence either way at game packet rates"},
	"*JumboPacket":       {"link", advice.ClassNeutral, "", "", "packets on the Internet have at most 1500 bytes; keep 1514"},
	"*ReceiveBuffers":    {"buffers", advice.ClassHardware, "", "", "a low value can drop packets during heavy downloads; a high one only costs memory"},
	"*TransmitBuffers":   {"buffers", advice.ClassHardware, "", "", "transmit ring size"},
	"*NumRssQueues":      {"cpu", advice.ClassNeutral, "", "", "how many cores share the receive work"},
	"*PacketCoalescing":  {"wifi", advice.ClassNeutral, "", "", "filters broadcast and multicast in low-power states; game traffic is not affected"},
	"*PMARPOffload":      {"sleep", advice.ClassNeutral, "", "", "only while the PC sleeps"},
	"*PMNSOffload":       {"sleep", advice.ClassNeutral, "", "", "only while the PC sleeps"},
	"*WakeOnMagicPacket": {"sleep", advice.ClassNeutral, "", "", "wake-on-LAN; no effect while awake"},
	"*WakeOnPattern":     {"sleep", advice.ClassNeutral, "", "", "wake-on-LAN; no effect while awake"},
	"RoamAggressiveness": {"wifi", advice.ClassExperimental, "", "", "Intel roaming; 'lowest' reduces roam scans in homes with one access point (no primary measurements)"},
	"MIMOPowerSaveMode":  {"wifi", advice.ClassExperimental, "", "", "Wi-Fi MIMO power save (vendor values)"},
}

func catalogLookup(kw string) (kwInfo, bool) {
	for k, v := range nicCatalog {
		if strings.EqualFold(k, kw) {
			return v, true
		}
	}
	return kwInfo{}, false
}

// NICProperty is one advanced property with its classification.
type NICProperty struct {
	Keyword      string   `json:"keyword"`
	Value        string   `json:"value"`
	Default      string   `json:"driverDefault,omitempty"`
	DisplayName  string   `json:"displayName,omitempty"`  // localized, label only
	DisplayValue string   `json:"displayValue,omitempty"` // localized, label only
	Valid        []string `json:"validValues,omitempty"`
	Group        string   `json:"group,omitempty"`
	Class        string   `json:"class,omitempty"`
	Note         string   `json:"note,omitempty"`
}

type rawProp struct {
	Keyword      string   `json:"Keyword"`
	Value        string   `json:"Value"`
	Default      string   `json:"Default"`
	Display      string   `json:"Display"`
	DisplayValue string   `json:"DisplayValue"`
	Valid        []string `json:"Valid"`
}

func psNICProps(ifIndex uint32) string {
	return fmt.Sprintf(`$a = Get-NetAdapter -InterfaceIndex %d; Get-NetAdapterAdvancedProperty -Name $a.Name -AllProperties -ErrorAction SilentlyContinue | `+
		`Where-Object { $_.RegistryKeyword } | ForEach-Object { [pscustomobject]@{Keyword=$_.RegistryKeyword; Value=(@($_.RegistryValue) -join ','); Default=(@($_.DefaultRegistryValue) -join ','); `+
		`Display=[string]$_.DisplayName; DisplayValue=[string]$_.DisplayValue; Valid=@($_.ValidRegistryValues | ForEach-Object { [string]$_ })} }`, ifIndex)
}

func readNICProps(c *cli.Ctx, ifIndex uint32) ([]NICProperty, error) {
	var raw []rawProp
	if err := core.PowerShellJSON(c, c.Run, psNICProps(ifIndex), &raw); err != nil {
		return nil, fmt.Errorf("Get-NetAdapterAdvancedProperty: %w", err)
	}
	return classifyProps(raw), nil
}

func classifyProps(raw []rawProp) []NICProperty {
	var out []NICProperty
	for _, r := range raw {
		p := NICProperty{Keyword: r.Keyword, Value: r.Value, Default: r.Default, DisplayName: r.Display, DisplayValue: r.DisplayValue, Valid: r.Valid}
		if info, ok := catalogLookup(r.Keyword); ok {
			p.Group, p.Class, p.Note = info.Group, string(info.Class), info.Note
		}
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Group == "") != (out[j].Group == "") {
			return out[i].Group != ""
		}
		return out[i].Keyword < out[j].Keyword
	})
	return out
}

const (
	fixNIC    = "cs2opt network nic tune"
	revertNIC = "cs2opt rollback puts the old driver values back"
)

// i225 matches the Intel I225 and I226 chips (from the Linux igc driver).
// Intel names turning EEE off as the way out of slow or lost links.
var i225 = regexp.MustCompile(`(?i)^PCI\\VEN_8086&DEV_(15F2|15F3|125B|125C)`)

// tuneFinding is a finding that `network nic tune` can fix.
func tuneFinding(f advice.Finding) advice.Finding {
	f.Risk, f.RiskNote = "low", "the adapter restarts: 1 to 5 seconds without a connection"
	f.Reversal = revertNIC
	return f
}

// propFindings turns classified properties into findings.
func propFindings(a Adapter, props []NICProperty) []advice.Finding {
	var fs []advice.Finding
	var eeeOn, vendorOn, changed []string
	for _, p := range props {
		info, ok := catalogLookup(p.Keyword)
		if !ok {
			continue
		}
		now := p.Keyword + "=" + p.Value
		switch {
		case info.Tune == tuneEEE && p.Value != info.Desired && validHas(p, info.Desired):
			eeeOn = append(eeeOn, now)
		case info.Tune == tuneVendor && p.Value != info.Desired && validHas(p, info.Desired):
			vendorOn = append(vendorOn, now)
		case info.Tune == tuneDefault && offDefault(p):
			changed = append(changed, now+" (default "+p.Default+")")
		case info.Tune == tunePower && p.Value != info.Desired && validHas(p, info.Desired):
			fs = append(fs, tuneFinding(advice.Finding{ID: "nic-selective-suspend", Title: "Windows may suspend " + a.Name + " while it is idle", Severity: advice.Info,
				Class: advice.ClassHardware, Current: now, Expected: "0", Detail: info.Note, Confidence: "high",
				Effect: "avoids a lost connection after a pause; nothing changes during a match", Fix: fixNIC, Sources: []string{srcPowerKW}}))
		case strings.EqualFold(p.Keyword, "*SpeedDuplex") && p.Value != "0" && p.Value != "":
			fs = append(fs, speedFinding(a, p))
		case strings.EqualFold(p.Keyword, "*JumboPacket") && p.Value != "" && p.Value != "1514" && p.Value != "0":
			fs = append(fs, advice.Finding{ID: "nic-jumbo", Title: "Jumbo frames enabled on " + a.Name, Severity: advice.Info,
				Class: advice.ClassNeutral, Current: now, Expected: "1514",
				Detail: "Packets on the Internet have at most 1500 bytes and game packets are small; jumbo frames bring nothing for CS2.", Sources: []string{srcKeywords}})
		}
	}
	if len(eeeOn) > 0 {
		f := tuneFinding(advice.Finding{ID: "nic-eee", Title: "Energy-Efficient Ethernet is on: " + a.Name, Severity: advice.Suggest,
			Class: advice.ClassHardware, Current: strings.Join(eeeOn, ", "), Expected: "0", Confidence: "medium",
			Detail: "The link sleeps between packets. Waking it up adds microseconds, too little to see in ping; the better reason is that some chips and switches lose the link with it.",
			Effect: "a more reliable link with affected hardware; no visible change in ping", Fix: fixNIC, Sources: []string{srcPowerKW, srcEEEIntel}})
		if i225.MatchString(a.PnPDeviceID) {
			f.Severity, f.Confidence = advice.Warning, "high"
			f.Detail = "Intel I225/I226: Intel suggests turning Energy-Efficient Ethernet off when this chip gets slow or drops the link (published for the I225-V)."
			f.Sources = append(f.Sources, srcI225)
		}
		fs = append(fs, f)
	}
	if len(vendorOn) > 0 {
		fs = append(fs, tuneFinding(advice.Finding{ID: "nic-vendor-power-saving", Title: "Vendor power saving is on: " + a.Name, Severity: advice.Info,
			Class: advice.ClassExperimental, Current: strings.Join(vendorOn, ", "), Expected: "0 (only as a test)", Confidence: "low",
			Detail: "These switches have no public documentation. Turn them off only when the link is unstable, and compare the measurement of the command.",
			Effect: "unknown; measured by the command", Fix: fixNIC + " --vendor-power-saving"}))
	}
	if len(changed) > 0 {
		fs = append(fs, tuneFinding(advice.Finding{ID: "nic-offloads-changed", Title: "Adapter offloads or RSS differ from the driver default: " + a.Name, Severity: advice.Suggest,
			Class: advice.ClassHardware, Current: strings.Join(changed, ", "), Expected: "driver default", Confidence: "high",
			Detail: "Tweak guides turn these off. Microsoft advises to leave them on: without them the CPU does the work of the adapter.",
			Effect: "less CPU time for network traffic, mostly during downloads", Fix: fixNIC + " --repair", Sources: []string{srcNICTune}}))
	}
	return fs
}

// offDefault reports a value that differs from a driver default we know.
func offDefault(p NICProperty) bool {
	return p.Default != "" && p.Value != p.Default && reNICValue.MatchString(p.Value) && reNICValue.MatchString(p.Default)
}

// speedFinding judges a forced link speed. At 10 and 100 Mbit/s forcing can
// give both ends a different duplex mode; 1 Gbit/s and more always negotiate,
// so there it only removes the slower speeds from the offer.
func speedFinding(a Adapter, p NICProperty) advice.Finding {
	f := advice.Finding{ID: "nic-forced-speed", Title: "Link speed is fixed on " + a.Name, Severity: advice.Info, Class: advice.ClassNeutral,
		Current: "*SpeedDuplex=" + p.Value, Expected: "0 (Auto Negotiation)",
		Detail:  "Only this speed is offered to the switch. That works as long as cable and switch can do it; otherwise there is no link at all instead of a slower one.",
		Sources: []string{srcKeywords}}
	switch p.Value {
	case "1", "2", "3", "4":
		f.Severity, f.Class = advice.Warning, advice.ClassRegression
		f.Detail = "10 or 100 Mbit/s is forced. That is slow, and against a switch on Auto Negotiation it can cause a duplex mismatch with heavy loss. Choose Auto Negotiation in the properties of the adapter."
	}
	return f
}

func validHas(p NICProperty, v string) bool {
	if len(p.Valid) == 0 {
		// Standardized "*" keywords define 0 = disabled even without a list.
		return strings.HasPrefix(p.Keyword, "*")
	}
	for _, x := range p.Valid {
		if strings.TrimSpace(x) == v {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- power management

type powerState struct {
	InstanceName string `json:"InstanceName"`
	Enable       bool   `json:"Enable"`
}

// psPowerDevice finds the power setting of the device whose id is in $id.
const psPowerDevice = "Get-CimInstance -Namespace root\\wmi -ClassName MSPower_DeviceEnable -ErrorAction SilentlyContinue | " +
	"Where-Object { $_.InstanceName.StartsWith($id + '_', [StringComparison]::OrdinalIgnoreCase) }"

const psPower = psPowerDevice + " | Select-Object InstanceName,Enable"

func pnpFilter(pnp string) string { return "$id = " + psQuote(pnp) + "; " + psPowerDevice }

// allowTurnOff returns nil when the device exposes no such setting.
func allowTurnOff(ps []powerState) *bool {
	if len(ps) == 0 {
		return nil
	}
	return &ps[0].Enable
}

// readPowerMgmt reads "Allow the computer to turn off this device".
func readPowerMgmt(c *cli.Ctx, pnp string) (*bool, error) {
	if !rePnPID.MatchString(pnp) {
		return nil, fmt.Errorf("unexpected PnP device id %q", pnp)
	}
	var out []powerState
	if err := core.PowerShellJSON(c, c.Run, pnpFilter(pnp)+" | Select-Object InstanceName,Enable", &out); err != nil {
		return nil, err
	}
	return allowTurnOff(out), nil
}

// ---------------------------------------------------------------- journal

const (
	kindNIC      = "netx-nic"
	powerKeyword = "MSPower_DeviceEnable"
)

var reNICValue = regexp.MustCompile(`^[0-9]{1,6}$`)

// NICState is the journaled value of one adapter property.
type NICState struct {
	GUID    string `json:"guid"`
	Desc    string `json:"desc"`
	Keyword string `json:"keyword"`
	Value   string `json:"value"`
	PnP     string `json:"pnp,omitempty"` // power management only
}

func (s NICState) validate() error {
	if !reGUID.MatchString(s.GUID) {
		return fmt.Errorf("invalid adapter GUID %q", s.GUID)
	}
	if s.Keyword == powerKeyword {
		if !rePnPID.MatchString(s.PnP) || (s.Value != "true" && s.Value != "false") {
			return fmt.Errorf("invalid power-management change")
		}
		return nil
	}
	info, ok := catalogLookup(s.Keyword)
	if !ok || info.Tune == "" {
		return fmt.Errorf("keyword %q is not managed by cs2opt", s.Keyword)
	}
	if !reNICValue.MatchString(s.Value) {
		return fmt.Errorf("invalid value %q for %s", s.Value, s.Keyword)
	}
	return nil
}

func nicScript(s NICState, noRestart bool) (string, error) {
	if err := s.validate(); err != nil {
		return "", err
	}
	if s.Keyword == powerKeyword {
		return pnpFilter(s.PnP) + " | Set-CimInstance -Property @{Enable=$" + s.Value + "}", nil
	}
	nr := ""
	if noRestart {
		nr = " -NoRestart"
	}
	// -AllProperties also finds keywords the driver hides from the adapter's
	// property page; the report lists those too.
	return psAdapterByGUID(s.GUID) + "Set-NetAdapterAdvancedProperty -Name $a[0].Name -AllProperties -RegistryKeyword " + psQuote(s.Keyword) + " -RegistryValue " + psQuote(s.Value) + nr, nil
}

// psAdapterByGUID puts the adapter with that GUID into $a[0] or throws.
func psAdapterByGUID(guid string) string {
	return "$a = @(Get-NetAdapter | Where-Object { $_.InterfaceGuid -eq " + psQuote(guid) + " }); if ($a.Count -ne 1) { throw 'adapter " + guid + " not found' }; "
}

// nicCurrentScript reads one managed value. The keyword is compared
// literally: the Get cmdlet treats "*EEE" as a wildcard.
func nicCurrentScript(s NICState) (string, error) {
	if err := s.validate(); err != nil {
		return "", err
	}
	if s.Keyword == powerKeyword {
		return "& { " + pnpFilter(s.PnP) + " | Select-Object -First 1 @{n='Value';e={([string]$_.Enable).ToLowerInvariant()}} }", nil
	}
	return "& { " + psAdapterByGUID(s.GUID) + "Get-NetAdapterAdvancedProperty -Name $a[0].Name -AllProperties | Where-Object { $_.RegistryKeyword -eq " +
		psQuote(s.Keyword) + " } | Select-Object -First 1 @{n='Value';e={@($_.RegistryValue) -join ','}} }", nil
}

func readNICValue(ctx context.Context, run core.Runner, s NICState) (string, error) {
	script, err := nicCurrentScript(s)
	if err != nil {
		return "", err
	}
	var out []struct {
		Value string `json:"Value"`
	}
	if err := core.PowerShellJSON(ctx, run, script, &out); err != nil {
		return "", err
	}
	if len(out) == 0 {
		return "", fmt.Errorf("%s no longer exists on this adapter", s.Keyword)
	}
	return out[0].Value, nil
}

func applyNIC(ctx context.Context, run core.Runner, s NICState, noRestart bool) error {
	script, err := nicScript(s, noRestart)
	if err != nil {
		return err
	}
	_, err = core.PowerShell(core.WithTimeout(ctx, core.TimeoutChange), run, script)
	return err
}

type nicHandler struct{}

func (nicHandler) Validate(e *journal.Entry) error {
	var b, a NICState
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return err
	}
	if err := json.Unmarshal(e.After, &a); err != nil {
		return err
	}
	if b.GUID != a.GUID || b.Keyword != a.Keyword {
		return fmt.Errorf("NIC entry before/after mismatch")
	}
	if err := b.validate(); err != nil {
		return err
	}
	return a.validate()
}

// Current implements journal.Inspector.
func (nicHandler) Current(ctx context.Context, env journal.Env, e *journal.Entry) (any, error) {
	var a NICState
	if err := json.Unmarshal(e.After, &a); err != nil {
		return nil, err
	}
	v, err := readNICValue(ctx, env.Run, a)
	if err != nil {
		return nil, err
	}
	a.Value = v
	return a, nil
}

func (nicHandler) Revert(ctx context.Context, env journal.Env, e *journal.Entry) error {
	var b NICState
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return err
	}
	return applyNIC(ctx, env.Run, b, false)
}

// ---------------------------------------------------------------- commands

// NICReport is the result of `network nic`.
type NICReport struct {
	Adapter    Adapter          `json:"adapter"`
	Properties []NICProperty    `json:"properties"`
	PowerOff   *bool            `json:"allowTurnOff,omitempty"`
	Findings   []advice.Finding `json:"findings"`
}

func (r NICReport) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, p := range r.Properties {
		rows = append(rows, []string{p.Keyword, p.Value, strings.Join(p.Valid, " "), p.Group, p.Class, p.Note})
	}
	return []string{"keyword", "value", "valid_values", "group", "class", "note"}, rows
}

func runNIC(c *cli.Ctx, args []string) error {
	fs := c.Flags("network nic", "Lists advanced properties of a NIC by RegistryKeyword (locale-independent) with evidence classes.")
	adapter := fs.Int("adapter", 0, "ifIndex (default: adapter carrying the default route)")
	all := fs.Bool("all", false, "also list properties not in the catalogue")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	a, _, err := selectAdapter(c, *adapter, true)
	if err != nil {
		return err
	}
	props, err := readNICProps(c, a.IfIndex)
	if err != nil {
		return err
	}
	rep := NICReport{Adapter: a, Findings: propFindings(a, props)}
	for _, p := range props {
		if *all || p.Group != "" {
			rep.Properties = append(rep.Properties, p)
		}
	}
	if v, err := readPowerMgmt(c, a.PnPDeviceID); err == nil && v != nil {
		rep.PowerOff = v
		if *v {
			rep.Findings = append(rep.Findings, powerFinding(a))
		}
	}
	return c.Emit(rep, func() {
		c.UI.Header(fmt.Sprintf("NIC %s — %s (ifIndex %d)", a.Name, a.Description, a.IfIndex))
		if !a.IsPhysical() {
			c.UI.Warn("this is a virtual/VPN/tunnel adapter; tuning is refused for it")
		}
		var rows [][]string
		for _, p := range rep.Properties {
			rows = append(rows, []string{p.Keyword, p.Value, c.UI.Dim(p.DisplayValue), p.Class, p.Note})
		}
		c.UI.Table([]string{"KEYWORD", "VALUE", "DRIVER LABEL", "CLASS", "NOTE"}, rows)
		if rep.PowerOff != nil {
			c.UI.KV([][2]string{{"Allow the computer to turn off this device", fmt.Sprint(*rep.PowerOff)}})
		}
		advice.Render(c, rep.Findings, false)
		c.UI.Info("TCP tweaks (Nagle, TcpAckFrequency, auto-tuning, NetworkThrottlingIndex) do not affect CS2's UDP traffic; 'cs2opt network tcp' shows whether any are set.")
	})
}

func powerFinding(a Adapter) advice.Finding {
	return advice.Finding{ID: "nic-power-off-allowed", Title: "Windows may power down " + a.Name + " to save energy", Severity: advice.Suggest,
		Class: advice.ClassHardware, Current: "allowed", Expected: "not allowed", Confidence: "medium",
		Detail: "Mostly a problem of laptops and USB adapters: after a pause the adapter may not wake up properly.",
		Effect: "avoids a lost connection after a pause; nothing changes during a match", Risk: "low", RiskNote: "a laptop on battery uses a little more energy",
		Reversal: revertNIC, Fix: fixNIC,
		Sources: []string{"https://learn.microsoft.com/en-us/troubleshoot/windows-client/networking/power-management-on-network-adapter"}}
}

// tuneOptions are the opt-in parts of the latency profile.
type tuneOptions struct {
	im     bool // interrupt moderation off
	vendor bool // vendor power saving off
	repair bool // offloads and RSS back to the driver default
}

func (o tuneOptions) wants(group string) bool {
	switch group {
	case tuneEEE, tunePower:
		return true
	case tuneIM:
		return o.im
	case tuneVendor:
		return o.vendor
	case tuneDefault:
		return o.repair
	}
	return false
}

// buildNICTune returns [before, after] pairs for the latency profile.
func buildNICTune(a Adapter, props []NICProperty, powerAllowed *bool, o tuneOptions) ([][2]NICState, []string) {
	var pairs [][2]NICState
	var skipped []string
	for _, p := range props {
		info, ok := catalogLookup(p.Keyword)
		if !ok || !o.wants(info.Tune) {
			continue
		}
		want := info.Desired
		if info.Tune == tuneDefault {
			if !offDefault(p) {
				continue
			}
			want = p.Default
		}
		if p.Value == want {
			continue
		}
		if !validHas(p, want) || !reNICValue.MatchString(p.Value) {
			skipped = append(skipped, fmt.Sprintf("%s (current %q; driver does not list %q as a valid value)", p.Keyword, p.Value, want))
			continue
		}
		b := NICState{GUID: a.GUID, Desc: a.Description, Keyword: p.Keyword, Value: p.Value}
		af := b
		af.Value = want
		pairs = append(pairs, [2]NICState{b, af})
	}
	if powerAllowed != nil && *powerAllowed && rePnPID.MatchString(a.PnPDeviceID) {
		b := NICState{GUID: a.GUID, Desc: a.Description, Keyword: powerKeyword, Value: "true", PnP: a.PnPDeviceID}
		af := b
		af.Value = "false"
		pairs = append(pairs, [2]NICState{b, af})
	}
	return pairs, skipped
}

func runNICTune(c *cli.Ctx, args []string) error {
	fs := c.Flags("network nic tune", "Latency profile for the physical adapter: Energy-Efficient Ethernet off, selective suspend off,\n"+
		"'allow the computer to turn off this device' off. All three are documented by Microsoft or Intel.\n"+
		"The gain is a more reliable link and at best microseconds, less than a ping can show.\n"+
		"Every previous RegistryValue is journaled; undo with 'cs2opt rollback'. The adapter resets briefly (1-5 s link drop).")
	profile := fs.String("profile", "latency", "only 'latency' is available")
	adapter := fs.Int("adapter", 0, "ifIndex (default: adapter carrying the default route)")
	withIM := fs.Bool("experimental-interrupt-moderation", false, "also turn *InterruptModeration off (class E: microseconds, more CPU time)")
	vendor := fs.Bool("vendor-power-saving", false, "also turn off vendor power saving without public documentation, such as Green Ethernet (class E)")
	repair := fs.Bool("repair", false, "also put offloads, RSS and flow control back to the driver default where they were changed")
	noVerify := fs.Bool("no-verify", false, noVerifyHelp)
	measure := fs.Bool("measure", true, measureHelp)
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if !strings.EqualFold(*profile, "latency") {
		return fmt.Errorf("%w: --profile must be latency", cli.ErrUsage)
	}
	a, _, err := selectAdapter(c, *adapter, false)
	if err != nil {
		return err
	}
	props, err := readNICProps(c, a.IfIndex)
	if err != nil {
		return err
	}
	pw, perr := readPowerMgmt(c, a.PnPDeviceID)
	if perr != nil {
		c.UI.Warn("power-management setting not readable (%v); leaving it unchanged", perr)
		pw = nil
	}
	pairs, skipped := buildNICTune(a, props, pw, tuneOptions{im: *withIM, vendor: *vendor, repair: *repair})
	for _, s := range skipped {
		c.UI.Warn("skipping %s", s)
	}
	plan := cli.Plan{Title: fmt.Sprintf("NIC latency profile for %s (%s)", a.Name, a.Description),
		Warning: "The adapter restarts once to apply driver properties: ~1-5 s disconnect. Do not run during a match."}
	for _, p := range pairs {
		note := "class B: Windows may no longer turn the adapter off"
		if info, ok := catalogLookup(p[0].Keyword); ok {
			note = "class " + string(info.Class) + ": " + info.Note
		}
		plan.Changes = append(plan.Changes, cli.Change{Target: p[0].Keyword, From: p[0].Value, To: p[1].Value, Note: note})
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	restart := false
	for _, p := range pairs {
		restart = restart || p[1].Keyword != powerKeyword
	}
	var effect *effectMeter
	if *measure && !*noVerify {
		effect = newEffectMeter(c)
	}
	rep, err := applyChange(c, ss, changeSpec{
		Name: "NIC latency profile of " + a.Name, Count: len(pairs), Restarts: restart, Effect: effect,
		Apply: func() error {
			for _, p := range pairs {
				before, after := p[0], p[1]
				target := fmt.Sprintf("%s %s", a.Description, after.Keyword)
				if err := ss.Do(c, kindNIC, target, before, after, func() error { return applyNIC(c, c.Run, after, true) }); err != nil {
					return err
				}
			}
			if !restart {
				return nil
			}
			c.UI.Info("restarting adapter %s to apply", a.Name)
			if _, err := core.PowerShell(core.WithTimeout(c, core.TimeoutChange), c.Run, psAdapterByGUID(a.GUID)+"Restart-NetAdapter -Name $a[0].Name -Confirm:$false"); err != nil {
				c.UI.Warn("adapter restart failed (%v): changes apply after the next reboot or manual disable/enable", err)
			}
			return nil
		},
		Values: func(ctx context.Context) ([]string, error) { return nicDifferences(ctx, c.Run, pairs) },
		Manual: "open Device Manager (devmgmt.msc), Network adapters, \"" + a.Description + "\", Advanced: set the changed values back, or uninstall the device (keep the driver) and scan for hardware changes",
	}, !*noVerify)
	return emitChange(c, rep, "differences of microseconds cannot be seen with ping; undo with 'cs2opt rollback' whenever the link behaves worse", err)
}

// nicDifferences reads every changed value back.
func nicDifferences(ctx context.Context, run core.Runner, pairs [][2]NICState) ([]string, error) {
	var bad []string
	for _, p := range pairs {
		got, err := readNICValue(ctx, run, p[1])
		if err != nil {
			return bad, err
		}
		if !strings.EqualFold(got, p[1].Value) {
			bad = append(bad, fmt.Sprintf("%s is %q, expected %q", p[1].Keyword, got, p[1].Value))
		}
	}
	return bad, nil
}
