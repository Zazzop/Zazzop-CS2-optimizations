package hw

import (
	"encoding/binary"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

func TestSlotDevice(t *testing.T) {
	const gpu, down, up, root = `PCI\VEN_1002&DEV_747E\1`, `PCI\VEN_1002&DEV_1479\2`, `PCI\VEN_1002&DEV_1478\3`, `PCI\VEN_1022&DEV_1483\4`
	parents := map[string]string{gpu: down, down: up, up: root}
	types := map[string]int{down: pciDownstreamSwitchPort, up: pciUpstreamSwitchPort}
	get := func(id string) string {
		return slotDevice(id, func(x string) string { return parents[x] }, func(x string) int { return types[x] })
	}
	if got := get(gpu); got != up {
		t.Errorf("card with a switch: %s", got)
	}
	parents[gpu] = root
	if got := get(gpu); got != gpu {
		t.Errorf("card without a switch: %s", got)
	}
	if got := get("ROOT\\X"); got != "ROOT\\X" {
		t.Errorf("no PCI device: %s", got)
	}
}

func TestMemoryRange(t *testing.T) {
	b := make([]byte, 40)
	binary.LittleEndian.PutUint64(b[8:], 0x4000000000)
	binary.LittleEndian.PutUint64(b[16:], 0x4000000000+8<<30-1)
	if got := memoryRange(b); got != 8<<30 {
		t.Errorf("%d", got)
	}
	if memoryRange(b[:20]) != 0 || memoryRange(make([]byte, 24)) != 0 {
		t.Error("empty range")
	}
	if r := (PCIDetails{WindowMB: 8192}).ResizableBAR(); r == nil || !*r {
		t.Error("8 GB window is Resizable BAR")
	}
	if r := (PCIDetails{WindowMB: 256}).ResizableBAR(); r == nil || *r {
		t.Error("256 MB is the classic window")
	}
	if (PCIDetails{}).ResizableBAR() != nil {
		t.Error("unknown must stay unknown")
	}
}

func TestDeviceIDs(t *testing.T) {
	all := []string{`PCI\VEN_8086&DEV_9BC4&SUBSYS_1&REV_05\3&1`, `PCI\VEN_10DE&DEV_1FB9&SUBSYS_1&REV_A1\4&1`}
	if got := fullID(`pci\VEN_10DE&DEV_1FB9&SUBSYS_1`, all); got != all[1] {
		t.Errorf("%s", got)
	}
	if fullID("", all) != "" || fullID(`PCI\VEN_1002`, all) != "" {
		t.Error("no match expected")
	}
	a := DesktopAdapter{ID: `PCI\VEN_10DE&DEV_1FB9&SUBSYS_1&REV_A1`}
	if !a.Is(all[1]) || !a.Is(`PCI\VEN_10DE&DEV_1FB9&SUBSYS_1`) || a.Is(all[0]) || a.Is("") || (DesktopAdapter{}).Is(all[1]) {
		t.Error("adapter matching")
	}
}

func TestAMDDriverVersion(t *testing.T) {
	reg := core.NewFakeRegistry()
	key := classDisplay + `\0000`
	for n, v := range map[string]string{"MatchingDeviceId": `PCI\VEN_1002&DEV_747E`, "DriverVersion": "32.0.1.1", "RadeonSoftwareVersion": "24.6.1"} {
		_ = reg.Set("HKLM", key, n, core.RegValue{Exists: true, Type: "SZ", Str: v})
	}
	g := gpusFromDevices(reg, []DisplayDevice{{Name: "AMD Radeon RX 7800 XT", VendorID: 0x1002, DeviceID: 0x747E}})
	if len(g) != 1 || g[0].VendorVersion != "24.6.1" || g[0].DriverVersion != "32.0.1.1" {
		t.Errorf("%+v", g)
	}
}
