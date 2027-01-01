package netx

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

const testIfKey = tcpipKey + `\Interfaces\` + testGUID

func setReg(t *testing.T, tc *cli.TestCtx, path, name string, v core.RegValue) {
	t.Helper()
	if err := tc.FReg.Set("HKLM", path, name, v); err != nil {
		t.Fatal(err)
	}
}

func regNow(tc *cli.TestCtx, path, name string) core.RegValue {
	v, _ := tc.FReg.Get("HKLM", path, name)
	return v
}

// tweakedPC has the changes of a typical tweak guide.
func tweakedPC(t *testing.T, apply bool) (*cli.TestCtx, *simNet) {
	t.Helper()
	n := newSwitch()
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := testCtx(t, apply)
	tc.SetJSON(true)
	sim := simulate(tc)
	sim.tcp["autoTuning"], sim.tcp["congestionProvider"], sim.tcp["receiveSegmentCoalescing"] = "Disabled", "CTCP", "Disabled"
	setReg(t, tc, testIfKey, "TcpAckFrequency", core.Dword(1))
	setReg(t, tc, testIfKey, "TCPNoDelay", core.Dword(1))
	setReg(t, tc, tcpipKey, "DefaultTTL", core.Dword(64))
	setReg(t, tc, tcpipKey, "SackOpts", core.RegValue{Exists: true, Type: "BINARY", Bin: []byte{1}}) // not understood
	setReg(t, tc, tcpipKey, "Tcp1323Opts", core.Dword(1))
	setReg(t, tc, mmcssKey, throttleVal, core.Dword(0xFFFFFFFF))
	return tc, sim
}

func tcpJSON(t *testing.T, tc *cli.TestCtx) TCPReport {
	t.Helper()
	tc.Stdout.Reset()
	if err := runTCP(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	var r TCPReport
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTCPReportDefaults(t *testing.T) {
	withSys(t, nil)
	tc := testCtx(t, false)
	tc.SetJSON(true)
	simulate(tc)
	setReg(t, tc, mmcssKey, throttleVal, core.Dword(10))
	r := tcpJSON(t, tc)
	if r.Different != 0 || len(r.Findings) != 0 || len(r.Leftovers) != 0 || len(r.Settings) != 9 {
		t.Errorf("%+v", r)
	}
	if !strings.Contains(r.Note, "no TCP setting changes the ping") {
		t.Errorf("note %q", r.Note)
	}
}

func TestTCPReportTweaked(t *testing.T) {
	tc, sim := tweakedPC(t, false)
	r := tcpJSON(t, tc)
	// 3 settings, the registry values as one finding, the throttling index.
	if r.Different != 5 || len(r.Findings) != 5 || len(r.Leftovers) != 5 {
		t.Fatalf("different %d, findings %d, leftovers %d", r.Different, len(r.Findings), len(r.Leftovers))
	}
	for _, f := range r.Findings {
		if f.Fix == "" || f.Effect == "" || f.Risk == "" || f.RiskNote == "" || f.Confidence == "" || f.Reversal == "" || f.Class == "" {
			t.Errorf("incomplete finding %+v", f)
		}
		if f.ID != "tcp-autotuning" && f.Severity != advice.Info {
			t.Errorf("%s: severity %s for something that does not touch the game", f.ID, f.Severity)
		}
	}
	for _, l := range r.Leftovers {
		if want := l.Name != "Tcp1323Opts" && l.Name != "SackOpts"; l.Reset != want {
			t.Errorf("%s: reset = %v", l.Name, l.Reset)
		}
	}
	// A group policy is reported, not fought.
	sim.tcp["autoTuningSource"] = "GroupPolicy"
	if r := tcpJSON(t, tc); r.Different != 4 || r.Settings[0].Status != tcpPolicy {
		t.Errorf("policy: %d %+v", r.Different, r.Settings[0])
	}
	// The registry part survives a failing PowerShell.
	sim.fail["Get-NetTCPSetting"] = errSim
	if r := tcpJSON(t, tc); len(r.Errors) != 1 || len(r.Leftovers) != 5 || r.Different != 2 {
		t.Errorf("%+v", r)
	}
}

func TestTCPResetPreviewChangesNothing(t *testing.T) {
	tc, sim := tweakedPC(t, false)
	if err := runTCPReset(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	if sim.changes != 0 || !regNow(tc, testIfKey, "TcpAckFrequency").Exists {
		t.Error("a preview changed something")
	}
}

func TestTCPResetAndRollback(t *testing.T) {
	tc, sim := tweakedPC(t, true)
	if err := runTCPReset(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	if r := readReport(t, tc); r.Outcome != outcomeOK || !r.ValuesRead || r.Applied != 7 {
		t.Errorf("%+v", r)
	}
	if sim.tcp["autoTuning"] != "Normal" || sim.tcp["congestionProvider"] != "CUBIC" || sim.tcp["receiveSegmentCoalescing"] != "Enabled" {
		t.Errorf("%v", sim.tcp)
	}
	if regNow(tc, testIfKey, "TcpAckFrequency").Exists || regNow(tc, tcpipKey, "DefaultTTL").Exists || regNow(tc, mmcssKey, throttleVal).Num != 10 {
		t.Error("registry values left")
	}
	if !regNow(tc, tcpipKey, "SackOpts").Exists || !regNow(tc, tcpipKey, "Tcp1323Opts").Exists {
		t.Error("a value that is only shown was removed")
	}
	if r := tcpJSON(t, tc); r.Different != 0 {
		t.Errorf("%d differences after the reset", r.Different)
	}
	// Undo everything; an adapter removed meanwhile does not come back.
	delete(tc.FReg.Keys, strings.ToUpper(`HKLM\`+testIfKey))
	for _, res := range lastSession(t, tc).RollbackSince(t.Context(), 0) {
		if !res.OK {
			t.Errorf("%+v", res)
		}
	}
	if sim.tcp["autoTuning"] != "Disabled" || sim.tcp["congestionProvider"] != "CTCP" || sim.tcp["receiveSegmentCoalescing"] != "Disabled" {
		t.Errorf("not restored: %v", sim.tcp)
	}
	if regNow(tc, mmcssKey, throttleVal).Num != 0xFFFFFFFF || regNow(tc, tcpipKey, "DefaultTTL").Num != 64 {
		t.Error("registry not restored")
	}
	if regNow(tc, testIfKey, "TcpAckFrequency").Exists {
		t.Error("the key of a removed adapter was created again")
	}
}

func TestTCPResetNotKeptIsUndone(t *testing.T) {
	tc, sim := tweakedPC(t, true)
	sim.ignore["autoTuning"] = true // accepted by netsh, but not kept
	err := runTCPReset(tc.Ctx, nil)
	if err == nil || !strings.Contains(err.Error(), "did not keep") {
		t.Fatalf("err = %v", err)
	}
	if sim.tcp["congestionProvider"] != "CTCP" || !regNow(tc, testIfKey, "TCPNoDelay").Exists {
		t.Error("the other changes were not undone")
	}
}

func TestTCPJournalAllowlist(t *testing.T) {
	entry := func(b, a any) *journal.Entry {
		bj, _ := json.Marshal(b)
		aj, _ := json.Marshal(a)
		return &journal.Entry{Before: bj, After: aj}
	}
	reg := func(path, name string, v core.RegValue) journal.RegState {
		return journal.RegState{Hive: "HKLM", Path: path, Name: name, Value: v}
	}
	for name, bad := range map[string]journal.RegState{
		"dns servers":        reg(testIfKey, "NameServer", core.String("1")),
		"gateway":            reg(testIfKey, "DefaultGateway", core.Dword(1)),
		"show only":          reg(tcpipKey, "Tcp1323Opts", core.Dword(1)),
		"another key":        reg(`SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "TCPNoDelay", core.Dword(1)),
		"path trick":         reg(tcpipKey+`\Interfaces\..\x`, "TCPNoDelay", core.Dword(1)),
		"global only":        reg(testIfKey, "DefaultTTL", core.Dword(1)),
		"text":               reg(testIfKey, "TCPNoDelay", core.String("calc.exe")),
		"wrong mmcss value":  reg(mmcssKey, "SystemResponsiveness", core.Dword(1)),
		"another hive value": {Hive: "HKCU", Path: tcpipKey, Name: "DefaultTTL"},
	} {
		if (tcpRegHandler{}).Validate(entry(bad, bad)) == nil {
			t.Errorf("%s accepted", name)
		}
	}
	ok := reg(testIfKey, "TCPNoDelay", core.Dword(1))
	if err := (tcpRegHandler{}).Validate(entry(ok, reg(testIfKey, "TCPNoDelay", core.Absent()))); err != nil {
		t.Error(err)
	}
	for _, bad := range []TCPSettingState{{"autoTuning", "normal; calc"}, {"unknown", "Enabled"}} {
		if (tcpHandler{}).Validate(entry(bad, bad)) == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	if err := applyTCPSetting(t.Context(), nil, TCPSettingState{"taskOffload", "Enabled -Confirm"}); err == nil || errors.Is(err, errSim) {
		t.Errorf("err = %v", err)
	}
}
