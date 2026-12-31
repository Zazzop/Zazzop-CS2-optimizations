package gpu

import (
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

func TestDetails(t *testing.T) {
	tc := newCtx(t)
	r, n := readHAGS, now
	defer func() { readHAGS, now = r, n }()
	const card, igpu = `PCI\VEN_10DE&DEV_2484&SUBSYS_1&REV_A1`, `PCI\VEN_1002&DEV_164E&SUBSYS_2&REV_C1`
	hw.DesktopAdapters = func() []hw.DesktopAdapter { return []hw.DesktopAdapter{{ID: igpu, Primary: true}} }
	hw.ReadPCI = func(id string) hw.PCIDetails {
		if id != card+`\4&1` {
			t.Errorf("asked for %s", id)
		}
		return hw.PCIDetails{Generation: 1, Width: 8, MaxGeneration: 4, MaxWidth: 16, WindowMB: 256}
	}
	readHAGS = func(hw.LUID) *hw.HAGSCaps { return &hw.HAGSCaps{Supported: true, Enabled: true} }
	quickGPUs = func(core.Registry) []hw.GPU { return []hw.GPU{{VendorID: "10DE", DeviceID: "2484"}} }
	now = func() time.Time { return time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC) }
	in := &hw.Info{GPUs: []hw.GPU{
		{Name: "RTX 3070", VendorID: "10DE", DeviceID: "2484", PNP: card + `\4&1`, DriverDate: "2024-12-31"},
		{Name: "virtual", Virtual: true},
		{Name: "Radeon Graphics", Integrated: true, PNP: igpu + `\4&2`, DriverDate: "2026-12-01"},
	}}
	ds := collectDetails(tc.Ctx, in)
	if len(ds) != 2 || ds[0].DrivesDisplay || !ds[1].MainDisplay || ds[0].HAGS == nil || *ds[0].DriverAgeDays != 730 || ds[1].PCIe != nil {
		t.Fatalf("%+v", ds)
	}
	sev := func() map[string]string {
		m := map[string]string{}
		for _, f := range detailFindings(in, ds) {
			m[f.ID] = string(f.Severity)
		}
		return m
	}
	got := sev()
	for id, want := range map[string]advice.Severity{"gpu.pcie": advice.Info, "gpu.rebar": advice.Info, "gpu.driver-age": advice.Suggest, "gpu.display-path": advice.Warning} {
		if got[id] != string(want) {
			t.Errorf("%s: %q, want %q", id, got[id], want)
		}
	}
	in.Laptop = true
	if got := sev(); got["gpu.display-path"] != string(advice.Info) {
		t.Errorf("normal on a laptop: %v", got)
	}
	ds[1].DrivesDisplay = false
	if _, ok := sev()["gpu.display-path"]; ok {
		t.Error("no monitor on the integrated graphics, no finding")
	}
}

func TestOverlayAndVRRState(t *testing.T) {
	tc := newCtx(t)
	_ = tc.Reg.Set("HKLM", `SOFTWARE\Microsoft\Windows\Dwm`, "OverlayTestMode", core.RegValue{Exists: true, Type: "DWORD", Num: 5})
	_ = tc.Reg.Set("HKCU", gpuPrefKey, globalPrefVal, core.RegValue{Exists: true, Type: "SZ", Str: "VRROptimizeEnable=0;"})
	st := ReadWinGPUState(tc.Reg, "", false)
	if !st.MPOOff || st.VRROptimize != "off" {
		t.Errorf("%+v", st)
	}
	found := false
	for _, f := range Analyze(&hw.Info{}, nil, st) {
		found = found || f.ID == "gpu.mpo"
	}
	if !found {
		t.Error("the disabled overlay must be reported")
	}
}

func TestHAGSNeedsADriver(t *testing.T) {
	tc := newCtx(t)
	r := readHAGS
	defer func() { readHAGS = r }()
	quickGPUs = func(core.Registry) []hw.GPU { return []hw.GPU{{Name: "old card"}, {Name: "igpu", Integrated: true}} }
	caps := hw.HAGSCaps{}
	readHAGS = func(hw.LUID) *hw.HAGSCaps { return &caps }
	if err := runHAGS(tc.Ctx, []string{"--enable"}); err == nil {
		t.Error("no card supports it: enabling must be refused")
	}
	if err := runHAGS(tc.Ctx, []string{"--disable"}); err != nil {
		t.Errorf("turning it off is always possible: %v", err)
	}
	caps.Supported = true
	if err := runHAGS(tc.Ctx, []string{"--enable"}); err != nil {
		t.Error(err)
	}
	if !quickHybrid(tc.Ctx) {
		t.Error("two kinds of card")
	}
}
