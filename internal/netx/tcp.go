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

// TCP settings: a report, and the way back to the Windows defaults. Ported
// from engine/modules/Network/Tcp.ps1.

const (
	tcpNote = "CS2 match traffic is UDP: no TCP setting changes the ping, jitter or loss in a match. " +
		"These settings matter for downloads, Steam and the web, and because tweak guides break them"
	srcTCPSetting = "https://learn.microsoft.com/en-us/powershell/module/nettcpip/set-nettcpsetting"
	srcOffload    = "https://learn.microsoft.com/en-us/powershell/module/netadapter/set-netoffloadglobalsetting"
	srcTCPAck     = "https://learn.microsoft.com/en-us/troubleshoot/windows-server/networking/registry-entry-control-tcp-acknowledgment-behavior"
)

// tcpSetting is one value with a known Windows default.
type tcpSetting struct {
	Key     string
	Name    string
	Default string
	Allowed []string // everything Windows accepts; also the limit for rollback
	Class   advice.Class
	Effect  string // of the default compared with the other values
	Sources []string
}

var tcpSettings = []tcpSetting{
	{"autoTuning", "Receive window auto-tuning", "Normal", []string{"Disabled", "HighlyRestricted", "Restricted", "Normal", "Experimental"}, advice.ClassProven,
		"full download speed. With auto-tuning off one connection gets at most 64 KB per round trip: about 13 Mbit/s at 40 ms", []string{srcNICTune, srcTCPSetting}},
	{"congestionProvider", "Congestion provider", "CUBIC", []string{"CTCP", "DCTCP", "CUBIC", "BBR2", "NewReno", "Default"}, advice.ClassNeutral,
		"the sending behaviour Windows clients are tested with", []string{srcTCPSetting}},
	{"receiveSideScaling", "Receive Side Scaling (RSS)", "Enabled", []string{"Enabled", "Disabled"}, advice.ClassHardware,
		"receive work is spread over several cores instead of loading one", []string{srcNICTune, srcOffload}},
	{"receiveSegmentCoalescing", "Receive Segment Coalescing (RSC)", "Enabled", []string{"Enabled", "Disabled"}, advice.ClassHardware,
		"less CPU time during downloads (TCP only)", []string{srcNICTune, srcOffload}},
	{"taskOffload", "Task offload", "Enabled", []string{"Enabled", "Disabled"}, advice.ClassHardware,
		"checksums are calculated by the network adapter, not by the CPU", []string{srcNICTune, srcOffload}},
}

func tcpSettingByKey(key string) (tcpSetting, bool) {
	for _, s := range tcpSettings {
		if s.Key == key {
			return s, true
		}
	}
	return tcpSetting{}, false
}

// allows returns the spelling this setting uses for v.
func (s tcpSetting) allows(v string) (string, bool) {
	for _, a := range s.Allowed {
		if strings.EqualFold(a, v) {
			return a, true
		}
	}
	return "", false
}

// tcpState is what Windows reports. The words are names from the PowerShell
// module, not translated text.
type tcpState struct {
	AutoTuning         string `json:"autoTuning"`
	AutoTuningSource   string `json:"autoTuningSource"` // Local | GroupPolicy
	CongestionProvider string `json:"congestionProvider"`
	RSS                string `json:"receiveSideScaling"`
	RSC                string `json:"receiveSegmentCoalescing"`
	TaskOffload        string `json:"taskOffload"`
	ECN                string `json:"ecn"`
	Timestamps         string `json:"timestamps"`
	Heuristics         string `json:"scalingHeuristics"`
}

func (t tcpState) get(key string) string {
	switch key {
	case "autoTuning":
		return t.AutoTuning
	case "congestionProvider":
		return t.CongestionProvider
	case "receiveSideScaling":
		return t.RSS
	case "receiveSegmentCoalescing":
		return t.RSC
	case "taskOffload":
		return t.TaskOffload
	}
	return ""
}

const psTCP = "& { $t = Get-NetTCPSetting -SettingName Internet -ErrorAction Stop | Select-Object -First 1; $g = Get-NetOffloadGlobalSetting -ErrorAction Stop; " +
	"[pscustomobject]@{autoTuning=[string]$t.AutoTuningLevelLocal; autoTuningSource=[string]$t.AutoTuningLevelEffective; congestionProvider=[string]$t.CongestionProvider; " +
	"receiveSideScaling=[string]$g.ReceiveSideScaling; receiveSegmentCoalescing=[string]$g.ReceiveSegmentCoalescing; taskOffload=[string]$g.TaskOffload; " +
	"ecn=[string]$t.EcnCapability; timestamps=[string]$t.Timestamps; scalingHeuristics=[string]$t.ScalingHeuristics} }"

func readTCPState(ctx context.Context, run core.Runner) (tcpState, error) {
	var list []tcpState
	if err := core.PowerShellJSON(ctx, run, psTCP, &list); err != nil {
		return tcpState{}, fmt.Errorf("Get-NetTCPSetting: %w", err)
	}
	if len(list) != 1 {
		return tcpState{}, fmt.Errorf("Get-NetTCPSetting returned no Internet template")
	}
	return list[0], nil
}

// ---------------------------------------------------------------- registry leftovers

const (
	tcpipKey    = `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters`
	mmcssKey    = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile`
	throttleVal = "NetworkThrottlingIndex"
	throttleDef = 10
)

// tcpLeftover is a registry value that Windows does not have by default.
type tcpLeftover struct {
	Name      string
	Interface bool // also looked for under every interface
	ShowOnly  bool
	Class     advice.Class
	Note      string
}

var tcpLeftovers = []tcpLeftover{
	{"TcpAckFrequency", true, false, advice.ClassNeutral, "TCP acknowledgements without delay. More packets, no effect on UDP; Microsoft advises against changing it"},
	{"TCPNoDelay", true, false, advice.ClassNeutral, "the 'Nagle' tweak: TCP only, and programs that need it switch it on themselves"},
	{"TcpDelAckTicks", true, false, advice.ClassNeutral, "delay of TCP acknowledgements, no effect on UDP"},
	{"DisableTaskOffload", false, false, advice.ClassRegression, "1 moves checksum work from the network adapter to the CPU"},
	{"EnablePMTUDiscovery", false, false, advice.ClassRegression, "0 limits packets to other networks to 576 bytes"},
	{"EnablePMTUBHDetect", false, false, advice.ClassNeutral, "a workaround for broken routers"},
	{"GlobalMaxTcpWindowSize", false, false, advice.ClassNeutral, "ignored since Windows Vista"},
	{"TcpWindowSize", false, false, advice.ClassNeutral, "ignored since Windows Vista"},
	{"SackOpts", false, false, advice.ClassRegression, "0 makes TCP slower after packet loss"},
	{"CongestionAlgorithm", false, false, advice.ClassNeutral, "not used by current Windows"},
	{"TcpMaxDataRetransmissions", false, false, advice.ClassRegression, "a low value ends TCP connections on a short interruption"},
	{"DefaultTTL", false, false, advice.ClassNeutral, "how many routers a packet may pass; no effect on speed"},
	{"Tcp1323Opts", false, true, advice.ClassNeutral, "the old switch for window scaling and timestamps; shown only, because defaults differ between Windows versions"},
}

func tcpLeftoverByName(name string) (tcpLeftover, bool) {
	for _, l := range tcpLeftovers {
		if strings.EqualFold(l.Name, name) {
			return l, true
		}
	}
	return tcpLeftover{}, false
}

// TCPValue is one leftover that is set on this PC.
type TCPValue struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Value string `json:"value"`
	Class string `json:"class"`
	Note  string `json:"note"`
	// Reset tells whether `network tcp reset` removes it.
	Reset bool `json:"reset"`

	raw core.RegValue
}

var reTCPNumber = regexp.MustCompile(`^-?[0-9]{1,10}$`)

// plainNumber reports a value a tweak guide would have set. Anything else is
// not understood and stays.
func plainNumber(v core.RegValue) bool {
	switch v.Type {
	case "DWORD", "QWORD":
		return v.Exists
	case "SZ":
		return v.Exists && reTCPNumber.MatchString(v.Str)
	}
	return false
}

// findTCPLeftovers looks in the TCP/IP key and under every interface. The
// interfaces come from the registry, so removed adapters count too.
func findTCPLeftovers(reg core.Registry) ([]TCPValue, error) {
	ifs, err := reg.Subkeys("HKLM", tcpipKey+`\Interfaces`)
	if err != nil {
		return nil, err
	}
	sort.Strings(ifs)
	var out []TCPValue
	for _, l := range tcpLeftovers {
		paths := []string{tcpipKey}
		if l.Interface {
			for _, k := range ifs {
				if reGUID.MatchString(k) {
					paths = append(paths, tcpipKey+`\Interfaces\`+k)
				}
			}
		}
		for _, p := range paths {
			v, err := reg.Get("HKLM", p, l.Name)
			if err != nil {
				return nil, err
			}
			if v.Exists {
				out = append(out, TCPValue{Path: p, Name: l.Name, Value: v.String(), Class: string(l.Class), Note: l.Note, Reset: !l.ShowOnly && plainNumber(v), raw: v})
			}
		}
	}
	return out, nil
}

// ---------------------------------------------------------------- report

// Status words of a TCPRow.
const (
	tcpDefault = "default"
	tcpChanged = "changed"
	tcpPolicy  = "policy"  // set by a group policy: not ours to change
	tcpUnknown = "unknown" // a value this version does not know
	tcpShown   = "shown"   // no default to compare with
)

// TCPRow is one setting of the report.
type TCPRow struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Value   string `json:"value"`
	Default string `json:"default,omitempty"`
	Status  string `json:"status"`
	Class   string `json:"class,omitempty"`
	Note    string `json:"note"`
}

// TCPReport is the result of `network tcp`.
type TCPReport struct {
	Settings  []TCPRow         `json:"settings"`
	Leftovers []TCPValue       `json:"leftovers"`
	Different int              `json:"different"` // what `network tcp reset` would change
	Findings  []advice.Finding `json:"findings"`
	Note      string           `json:"note"`
	Errors    []string         `json:"errors,omitempty"`

	throttle core.RegValue
}

func (r TCPReport) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, s := range r.Settings {
		rows = append(rows, []string{s.Name, s.Value, s.Default, s.Status, s.Class, s.Note})
	}
	for _, l := range r.Leftovers {
		rows = append(rows, []string{l.Path + `\` + l.Name, l.Value, "(not set)", tcpChanged, l.Class, l.Note})
	}
	return []string{"setting", "value", "windows_default", "status", "class", "note"}, rows
}

// buildTCPReport compares the state with the Windows defaults. st is nil when
// it could not be read.
func buildTCPReport(reg core.Registry, st *tcpState) TCPReport {
	r := TCPReport{Leftovers: []TCPValue{}, Findings: []advice.Finding{}, Note: tcpNote}
	const fix = "cs2opt network tcp reset"
	finding := func(id, title, cur, want, detail, effect string, class advice.Class, sev advice.Severity, src []string) {
		r.Different++
		r.Findings = append(r.Findings, advice.Finding{ID: id, Module: module, Title: title, Severity: sev, Class: class, Current: cur, Expected: want,
			Detail: detail, Effect: effect, Risk: "low", RiskNote: "CS2 is not affected; the connection is tested before and after, open downloads may restart",
			Confidence: "high", Reversal: "cs2opt rollback puts the old values back", Fix: fix, Sources: src})
	}
	if st != nil {
		for _, s := range tcpSettings {
			v := st.get(s.Key)
			row := TCPRow{Key: s.Key, Name: s.Name, Value: v, Default: s.Default, Class: string(s.Class), Note: "at the default: " + s.Effect}
			_, known := s.allows(v)
			switch {
			case strings.EqualFold(v, s.Default):
				row.Status = tcpDefault
			case s.Key == "autoTuning" && strings.EqualFold(st.AutoTuningSource, "GroupPolicy"):
				row.Status = tcpPolicy
			case !known:
				row.Status = tcpUnknown
			default:
				row.Status = tcpChanged
				sev := advice.Info
				if s.Class == advice.ClassProven {
					sev = advice.Suggest
				}
				finding("tcp-"+strings.ToLower(s.Key), s.Name+" is not the Windows default", v, s.Default, tcpNote, s.Effect, s.Class, sev, s.Sources)
			}
			r.Settings = append(r.Settings, row)
		}
		for _, x := range [][3]string{{"ecn", "ECN capability", st.ECN}, {"timestamps", "Timestamps", st.Timestamps}, {"scalingHeuristics", "Scaling heuristics", st.Heuristics}} {
			r.Settings = append(r.Settings, TCPRow{Key: x[0], Name: x[1], Value: x[2], Status: tcpShown,
				Note: "shown only: Microsoft documents no default, and it differs between Windows versions"})
		}
	}

	left, err := findTCPLeftovers(reg)
	if err != nil {
		r.Errors = append(r.Errors, "TCP registry values: "+err.Error())
	}
	worst, names := advice.ClassNeutral, []string{}
	seen := map[string]bool{}
	for _, l := range left {
		r.Leftovers = append(r.Leftovers, l)
		if !l.Reset || seen[l.Name] {
			continue
		}
		seen[l.Name] = true
		names = append(names, l.Name+" = "+l.Value)
		if l.Class == string(advice.ClassRegression) {
			worst = advice.ClassRegression
		}
	}
	if len(names) > 0 {
		finding("tcp-registry", "TCP registry tweaks are set", strings.Join(names, ", "), "not set",
			"Windows has none of these values by default. "+tcpNote, "Windows uses its own tested behaviour again; no change in a match", worst, advice.Info, []string{srcTCPAck, srcResearch})
	}

	t, err := reg.Get("HKLM", mmcssKey, throttleVal)
	if err != nil {
		r.Errors = append(r.Errors, throttleVal+": "+err.Error())
		return r
	}
	r.throttle = t
	row := TCPRow{Key: "networkThrottlingIndex", Name: throttleVal, Value: "10", Default: "10", Status: tcpDefault, Class: string(advice.ClassNeutral),
		Note: "10 packets per millisecond for other programs while audio or video plays through MMCSS; CS2 needs far fewer"}
	switch {
	case !t.Exists || t.Equal(core.Dword(throttleDef)):
	case t.Type != "DWORD":
		row.Value, row.Status = t.String(), tcpUnknown
	default:
		row.Value, row.Status = fmt.Sprint(t.Num), tcpChanged
		if t.Num == 0xFFFFFFFF {
			row.Value = "off (0xFFFFFFFF)"
		}
		finding("tcp-throttling-index", throttleVal+" is changed", row.Value, "10", row.Note, "no measurable change for CS2; audio playback keeps its protection from network load",
			advice.ClassNeutral, advice.Info, []string{srcResearch})
	}
	r.Settings = append(r.Settings, row)
	return r
}

func runTCP(c *cli.Ctx, args []string) error {
	fs := c.Flags("network tcp", "Read-only: TCP settings compared with the Windows defaults, and leftovers of tweak guides in the registry.\n"+tcpNote+".")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	st, err := readTCPState(c, c.Run)
	r := buildTCPReport(c.Reg, &st)
	if err != nil {
		if c.Err() != nil {
			return cli.ErrCancelled
		}
		r = buildTCPReport(c.Reg, nil)
		r.Errors = append(r.Errors, err.Error())
	}
	return c.Emit(r, func() { renderTCP(c, r) })
}

func renderTCP(c *cli.Ctx, r TCPReport) {
	c.UI.Header("TCP/IP settings")
	var rows [][]string
	for _, s := range r.Settings {
		st := s.Status
		if st == tcpChanged || st == tcpPolicy {
			st = c.UI.Yellow(st)
		}
		rows = append(rows, []string{s.Name, s.Value, s.Default, st, s.Class})
	}
	c.UI.Table([]string{"SETTING", "VALUE", "WINDOWS DEFAULT", "STATUS", "CLASS"}, rows)
	if len(r.Leftovers) > 0 {
		var lr [][]string
		for _, l := range r.Leftovers {
			lr = append(lr, []string{l.Name, l.Value, strings.TrimPrefix(l.Path, `SYSTEM\CurrentControlSet\Services\`), l.Note})
		}
		c.UI.Table([]string{"REGISTRY VALUE", "DATA", "KEY", "NOTE"}, lr)
	}
	if r.Different == 0 {
		c.UI.OK("everything this tool can put right is at the Windows default")
	} else {
		c.UI.Info("%d difference(s) from the Windows defaults. 'cs2opt network tcp reset' shows and removes them", r.Different)
	}
	for _, e := range r.Errors {
		c.UI.Warn("could not be read: %s", e)
	}
	c.UI.Info("%s", r.Note)
}

// ---------------------------------------------------------------- reset

const (
	kindTCP    = "netx-tcp"
	kindTCPReg = "netx-tcpreg"
)

// TCPSettingState is the journaled value of one TCP setting.
type TCPSettingState struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func (s TCPSettingState) validate() error {
	d, ok := tcpSettingByKey(s.Key)
	if !ok {
		return fmt.Errorf("TCP setting %q is not managed by cs2opt", s.Key)
	}
	if _, ok := d.allows(s.Value); !ok {
		return fmt.Errorf("invalid value %q for %s", s.Value, s.Key)
	}
	return nil
}

func applyTCPSetting(ctx context.Context, run core.Runner, s TCPSettingState) error {
	if err := s.validate(); err != nil {
		return err
	}
	ctx = core.WithTimeout(ctx, core.TimeoutChange)
	word := strings.ToLower(s.Value)
	offload := func(param string) error {
		_, err := core.PowerShell(ctx, run, "Set-NetOffloadGlobalSetting -"+param+" "+s.Value+" -ErrorAction Stop")
		return err
	}
	var err error
	switch s.Key {
	// netsh takes these words in every display language. Set-NetTCPSetting
	// cannot change the congestion provider on client Windows.
	case "autoTuning":
		_, err = run.Run(ctx, "netsh.exe", "interface", "tcp", "set", "global", "autotuninglevel="+word)
	case "congestionProvider":
		_, err = run.Run(ctx, "netsh.exe", "interface", "tcp", "set", "supplemental", "template=internet", "congestionprovider="+word)
	case "receiveSideScaling":
		err = offload("ReceiveSideScaling")
	case "receiveSegmentCoalescing":
		err = offload("ReceiveSegmentCoalescing")
	case "taskOffload":
		err = offload("TaskOffload")
	}
	return err
}

type tcpHandler struct{}

func tcpPair[T any](e *journal.Entry) (before, after T, err error) {
	if err = json.Unmarshal(e.Before, &before); err == nil {
		err = json.Unmarshal(e.After, &after)
	}
	return before, after, err
}

func (tcpHandler) Validate(e *journal.Entry) error {
	b, a, err := tcpPair[TCPSettingState](e)
	switch {
	case err != nil:
		return err
	case b.Key != a.Key:
		return fmt.Errorf("TCP entry before/after mismatch")
	}
	if err := b.validate(); err != nil {
		return err
	}
	return a.validate()
}

func (tcpHandler) Revert(ctx context.Context, env journal.Env, e *journal.Entry) error {
	b, _, err := tcpPair[TCPSettingState](e)
	if err != nil {
		return err
	}
	return applyTCPSetting(ctx, env.Run, b)
}

// Current implements journal.Inspector.
func (tcpHandler) Current(ctx context.Context, env journal.Env, e *journal.Entry) (any, error) {
	_, a, err := tcpPair[TCPSettingState](e)
	if err != nil {
		return nil, err
	}
	st, err := readTCPState(ctx, env.Run)
	if err != nil {
		return nil, err
	}
	a.Value = st.get(a.Key)
	return a, nil
}

// tcpRegHandler puts registry values back. It is not the general registry
// kind of the journal, because that one allows whole keys: this key also holds
// addresses, routes and DNS servers, so only the names above are accepted.
type tcpRegHandler struct{}

func validTCPReg(s journal.RegState) error {
	if s.Hive != "HKLM" {
		return fmt.Errorf("unexpected registry hive %q", s.Hive)
	}
	if s.Value.Exists && !plainNumber(s.Value) {
		return fmt.Errorf("unexpected data for %s", s.Name)
	}
	if strings.EqualFold(s.Path, mmcssKey) && strings.EqualFold(s.Name, throttleVal) {
		return nil
	}
	l, ok := tcpLeftoverByName(s.Name)
	guid, isIf := strings.CutPrefix(s.Path, tcpipKey+`\Interfaces\`)
	switch {
	case !ok || l.ShowOnly:
	case s.Path == tcpipKey:
		return nil
	case isIf && l.Interface && reGUID.MatchString(guid):
		return nil
	}
	return fmt.Errorf(`registry value %s\%s is not managed by cs2opt`, s.Path, s.Name)
}

func (tcpRegHandler) Validate(e *journal.Entry) error {
	b, a, err := tcpPair[journal.RegState](e)
	switch {
	case err != nil:
		return err
	case b.Path != a.Path || b.Name != a.Name:
		return fmt.Errorf("TCP registry entry before/after mismatch")
	}
	if err := validTCPReg(b); err != nil {
		return err
	}
	return validTCPReg(a)
}

func (tcpRegHandler) Revert(_ context.Context, env journal.Env, e *journal.Entry) error {
	b, _, err := tcpPair[journal.RegState](e)
	if err != nil {
		return err
	}
	if guid, ok := strings.CutPrefix(b.Path, tcpipKey+`\Interfaces\`); ok {
		// Do not create the key of an adapter that was removed meanwhile.
		ifs, err := env.Reg.Subkeys("HKLM", tcpipKey+`\Interfaces`)
		if err != nil {
			return err
		}
		found := false
		for _, k := range ifs {
			found = found || strings.EqualFold(k, guid)
		}
		if !found {
			return nil
		}
	}
	return env.Reg.Set(b.Hive, b.Path, b.Name, b.Value)
}

// Current implements journal.Inspector.
func (tcpRegHandler) Current(_ context.Context, env journal.Env, e *journal.Entry) (any, error) {
	_, a, err := tcpPair[journal.RegState](e)
	if err != nil {
		return nil, err
	}
	a.Value, err = env.Reg.Get(a.Hive, a.Path, a.Name)
	return a, err
}

// tcpChanges lists what a reset does.
type tcpChanges struct {
	settings [][2]TCPSettingState
	registry [][2]journal.RegState
}

func planTCPReset(r TCPReport) (cli.Plan, tcpChanges) {
	plan := cli.Plan{Title: "TCP settings back to the Windows defaults", Warning: tcpNote + ". Open downloads may restart."}
	var ch tcpChanges
	for _, s := range r.Settings {
		d, ok := tcpSettingByKey(s.Key)
		if !ok || s.Status != tcpChanged {
			continue
		}
		cur, _ := d.allows(s.Value)
		ch.settings = append(ch.settings, [2]TCPSettingState{{s.Key, cur}, {s.Key, s.Default}})
		plan.Changes = append(plan.Changes, cli.Change{Target: s.Name, From: s.Value, To: s.Default, Note: "class " + s.Class})
	}
	reg := func(path, name string, cur, want core.RegValue, class string) {
		ch.registry = append(ch.registry, [2]journal.RegState{{Hive: "HKLM", Path: path, Name: name, Value: cur}, {Hive: "HKLM", Path: path, Name: name, Value: want}})
		plan.Changes = append(plan.Changes, cli.Change{Target: `HKLM\` + path + `\` + name, From: cur.String(), To: want.String(), Note: "class " + class})
	}
	for _, l := range r.Leftovers {
		if l.Reset {
			reg(l.Path, l.Name, l.raw, core.Absent(), l.Class)
		}
	}
	if t := r.throttle; t.Exists && t.Type == "DWORD" && t.Num != throttleDef {
		reg(mmcssKey, throttleVal, t, core.Dword(throttleDef), string(advice.ClassNeutral))
	}
	return plan, ch
}

func runTCPReset(c *cli.Ctx, args []string) error {
	fs := c.Flags("network tcp reset", "Puts TCP settings that differ from the Windows default back, and removes known tweak values from the registry.\n"+
		"Values set by a group policy and values this tool does not know are left alone. Undo with 'cs2opt rollback'.\n"+tcpNote+".")
	noVerify := fs.Bool("no-verify", false, noVerifyHelp)
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	st, err := readTCPState(c, c.Run)
	if err != nil {
		return err
	}
	r := buildTCPReport(c.Reg, &st)
	for _, e := range r.Errors {
		c.UI.Warn("could not be read and is not changed: %s", e)
	}
	for _, s := range r.Settings {
		switch s.Status {
		case tcpPolicy:
			c.UI.Warn("%s is set to %s by a group policy: not changed", s.Name, s.Value)
		case tcpUnknown:
			c.UI.Warn("%s has the unknown value %q: not changed", s.Name, s.Value)
		}
	}
	plan, ch := planTCPReset(r)
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	rep, err := applyChange(c, ss, changeSpec{
		Name: "TCP settings", Count: len(plan.Changes),
		Apply: func() error {
			for _, p := range ch.settings {
				if err := ss.Do(c, kindTCP, "TCP "+p[1].Key, p[0], p[1], func() error { return applyTCPSetting(c, c.Run, p[1]) }); err != nil {
					return err
				}
			}
			for _, p := range ch.registry {
				a := p[1]
				if err := ss.Do(c, kindTCPReg, `HKLM\`+a.Path+`\`+a.Name, p[0], a, func() error { return c.Reg.Set(a.Hive, a.Path, a.Name, a.Value) }); err != nil {
					return err
				}
			}
			return nil
		},
		Values: func(ctx context.Context) ([]string, error) { return tcpDifferences(ctx, c, ch) },
		Manual: "run elevated: netsh interface tcp reset, then restart Windows",
	}, !*noVerify)
	return emitChange(c, rep, tcpNote+". Registry values take effect after a restart of Windows", err)
}

// tcpDifferences reads everything back that a reset has written.
func tcpDifferences(ctx context.Context, c *cli.Ctx, ch tcpChanges) ([]string, error) {
	var bad []string
	if len(ch.settings) > 0 {
		st, err := readTCPState(ctx, c.Run)
		if err != nil {
			return nil, err
		}
		for _, p := range ch.settings {
			if got := st.get(p[1].Key); !strings.EqualFold(got, p[1].Value) {
				bad = append(bad, fmt.Sprintf("%s is %s, expected %s", p[1].Key, got, p[1].Value))
			}
		}
	}
	for _, p := range ch.registry {
		got, err := c.Reg.Get(p[1].Hive, p[1].Path, p[1].Name)
		if err != nil {
			return nil, err
		}
		if !got.Equal(p[1].Value) {
			bad = append(bad, fmt.Sprintf("%s is %s, expected %s", p[1].Name, got, p[1].Value))
		}
	}
	return bad, nil
}
