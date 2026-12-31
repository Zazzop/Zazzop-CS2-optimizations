package hw

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/win/pnp"
)

// Disk is one physical disk. Serial number and unique ID are never read.
type Disk struct {
	Model     string `json:"model"`
	Bus       string `json:"bus"`   // NVMe, SATA, USB, ...
	Media     string `json:"media"` // SSD, HDD, SCM, unknown
	SizeBytes uint64 `json:"sizeBytes"`
	RPM       int    `json:"rpm,omitempty"`
	Health    string `json:"health"` // healthy, warning, unhealthy, unknown
	Firmware  string `json:"firmware,omitempty"`
	External  bool   `json:"external,omitempty"` // USB/SD/MMC/virtual: ignored by change detection
}

// Adapter is one network adapter. MAC address and the user-chosen connection
// name are never read.
type Adapter struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`                // ethernet, wifi, bluetooth, mobile, other
	Link       string `json:"link"`                // up, down, unknown
	SpeedMbps  int    `json:"speedMbps,omitempty"` // 0 = not reported
	Driver     string `json:"driverVersion,omitempty"`
	DriverDate string `json:"driverDate,omitempty"`
	Provider   string `json:"driverProvider,omitempty"`
	Virtual    bool   `json:"virtual,omitempty"`
}

// DriverInfo is a driver that matters for a game PC.
type DriverInfo struct {
	Role     string `json:"role"` // chipset, storage, usb, audio, management
	Device   string `json:"device"`
	Version  string `json:"version"`
	Date     string `json:"date,omitempty"`
	Provider string `json:"provider,omitempty"`
}

// deviceScript selects the wanted properties explicitly: both classes also
// carry serial numbers, unique IDs and MAC addresses.
const deviceScript = `$d=@(Get-CimInstance -Namespace root\Microsoft\Windows\Storage -ClassName MSFT_PhysicalDisk -Property FriendlyName,BusType,MediaType,Size,SpindleSpeed,HealthStatus,FirmwareVersion|` +
	`ForEach-Object{[pscustomobject]@{Model=[string]$_.FriendlyName;Bus=[int]$_.BusType;Media=[int]$_.MediaType;Size=[uint64]$_.Size;RPM=[int64]$_.SpindleSpeed;Health=[int]$_.HealthStatus;Firmware=[string]$_.FirmwareVersion}});` +
	`$n=@(Get-CimInstance -Namespace root\StandardCimv2 -ClassName MSFT_NetAdapter -Filter 'Hidden=FALSE' -Property InterfaceDescription,NdisPhysicalMedium,MediaConnectState,TransmitLinkSpeed,DriverVersionString,DriverDate,DriverProvider,HardwareInterface|` +
	`ForEach-Object{[pscustomobject]@{Name=[string]$_.InterfaceDescription;Medium=[int]$_.NdisPhysicalMedium;Connect=[int]$_.MediaConnectState;Speed=[uint64]$_.TransmitLinkSpeed;Driver=[string]$_.DriverVersionString;Date=[string]$_.DriverDate;Provider=[string]$_.DriverProvider;Hardware=[bool]$_.HardwareInterface}});` +
	`[pscustomobject]@{Disks=$d;Adapters=$n}`

type rawDevices struct {
	Disks []struct {
		Model      string
		Bus, Media int
		Size       uint64
		RPM        int64
		Health     int
		Firmware   string
	}
	Adapters []struct {
		Name                   string
		Medium, Connect        int
		Speed                  uint64
		Driver, Date, Provider string
		Hardware               bool
	}
}

// Value maps: learn.microsoft.com/windows-hardware/drivers/storage/msft-physicaldisk
var (
	busNames    = map[int]string{1: "SCSI", 2: "ATAPI", 3: "ATA", 4: "IEEE 1394", 6: "Fibre Channel", 7: "USB", 8: "RAID", 9: "iSCSI", 10: "SAS", 11: "SATA", 12: "SD", 13: "MMC", 15: "virtual", 16: "Storage Spaces", 17: "NVMe"}
	mediaNames  = map[int]string{3: "HDD", 4: "SSD", 5: "SCM"}
	healthNames = map[int]string{0: "healthy", 1: "warning", 2: "unhealthy"}
	// NDIS_PHYSICAL_MEDIUM values (ntddndis.h).
	mediumNames = map[int]string{1: "wifi", 8: "mobile", 9: "wifi", 10: "bluetooth", 14: "ethernet"}
)

func orDefault(m map[int]string, k int, def string) string {
	if v, ok := m[k]; ok {
		return v
	}
	return def
}

// ParseDevices converts the script output (pure, testable).
func ParseDevices(b []byte) ([]Disk, []Adapter, error) {
	var raws []rawDevices
	if err := core.DecodeJSONList(b, &raws); err != nil {
		return nil, nil, err
	}
	if len(raws) == 0 {
		return nil, nil, fmt.Errorf("storage and network query returned no data")
	}
	var ds []Disk
	for _, r := range raws[0].Disks {
		d := Disk{Model: strings.TrimSpace(r.Model), Bus: orDefault(busNames, r.Bus, "unknown"), Media: orDefault(mediaNames, r.Media, "unknown"),
			SizeBytes: r.Size, Health: orDefault(healthNames, r.Health, "unknown"), Firmware: strings.TrimSpace(r.Firmware)}
		if r.RPM > 0 && r.RPM < 1<<32-1 { // UINT32_MAX = rotating, speed unknown
			d.RPM = int(r.RPM)
		}
		switch r.Bus {
		case 7, 12, 13, 15:
			d.External = true
		}
		ds = append(ds, d)
	}
	var as []Adapter
	for _, r := range raws[0].Adapters {
		a := Adapter{Name: strings.TrimSpace(r.Name), Kind: orDefault(mediumNames, r.Medium, "other"), Link: "unknown",
			Driver: r.Driver, DriverDate: r.Date, Provider: r.Provider, Virtual: !r.Hardware}
		switch r.Connect {
		case 1:
			a.Link = "up"
			a.SpeedMbps = int(r.Speed / 1_000_000)
		case 2:
			a.Link = "down" // the last speed is stale: not shown
		}
		as = append(as, a)
	}
	sort.SliceStable(as, func(i, j int) bool {
		if as[i].Virtual != as[j].Virtual {
			return !as[i].Virtual
		}
		return as[i].Name < as[j].Name
	})
	return ds, as, nil
}

// ReadDevices queries physical disks and network adapters (no administrator
// rights needed).
func ReadDevices(c *cli.Ctx) ([]Disk, []Adapter, error) {
	out, err := core.PowerShell(c, c.Run, "@("+deviceScript+") | ConvertTo-Json -Depth 4 -Compress")
	if err != nil {
		return nil, nil, err
	}
	return ParseDevices(out)
}

// driverRole decides whether a device's driver is worth reporting. Generic
// Microsoft INF drivers (dated 2006) say nothing and are skipped.
func driverRole(d pnp.Device) string {
	if d.DriverVersion == "" || strings.EqualFold(d.DriverProvider, "Microsoft") {
		return ""
	}
	n, prov := strings.ToUpper(d.Name), strings.ToUpper(d.DriverProvider)
	platform := strings.Contains(prov, "INTEL") || strings.Contains(prov, "AMD") || strings.Contains(prov, "ADVANCED MICRO")
	has := func(ss ...string) bool {
		for _, s := range ss {
			if strings.Contains(n, s) {
				return true
			}
		}
		return false
	}
	switch strings.ToUpper(d.Class) {
	case "SYSTEM":
		switch {
		case !platform: // touchpad and sensor vendors also install "SMBus" drivers
		case has("MANAGEMENT ENGINE INTERFACE", "PSP"):
			return "management"
		case has("SMBUS", "GPIO", "3D V-CACHE", "PPM PROVISIONING", "CHIPSET", "LPC", "ESPI", "SERIAL IO", "HOST BRIDGE"):
			return "chipset"
		}
	case "SCSIADAPTER", "HDC":
		return "storage"
	case "USB":
		if has("HOST CONTROLLER", "XHCI") {
			return "usb"
		}
	case "MEDIA":
		return "audio"
	}
	return ""
}

// KeyDrivers lists the drivers of chipset, storage, USB controller and audio
// devices, one line per role, version and provider.
func KeyDrivers(devs []pnp.Device) []DriverInfo {
	var out []DriverInfo
	seen := map[string]bool{}
	for _, d := range devs {
		role := driverRole(d)
		if role == "" || !d.Present {
			continue
		}
		key := role + "|" + d.DriverVersion + "|" + d.DriverProvider
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, DriverInfo{Role: role, Device: d.Name, Version: d.DriverVersion, Date: d.DriverDate, Provider: d.DriverProvider})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Role != out[j].Role {
			return out[i].Role < out[j].Role
		}
		return out[i].Device < out[j].Device
	})
	return out
}

// ChipsetName derives the chipset from device names such as "Intel(R) Z790
// Chipset LPC/eSPI Controller"; "" when no device names it.
func ChipsetName(devs []pnp.Device) string {
	for _, want := range []string{"CHIPSET", "LPC", "ESPI"} {
		for _, d := range devs {
			if !d.Present || !strings.EqualFold(d.Class, "System") {
				continue
			}
			if up := strings.ToUpper(d.Name); strings.Contains(up, want) {
				return strings.TrimSpace(d.Name)
			}
		}
	}
	return ""
}

// Snapshot is the stable part of an inventory, kept in the history so that a
// later run can show what changed. It holds no serial numbers, MAC
// addresses, host or user names, and nothing that varies by itself (link
// state, free memory, time).
type Snapshot struct {
	Windows string            `json:"windows"`
	CPU     string            `json:"cpu"`
	Memory  string            `json:"memory"`
	Board   string            `json:"board"`
	BIOS    string            `json:"bios"`
	Devices map[string]string `json:"devices"` // "gpu: NAME" -> driver or firmware version
}

// SnapshotOf builds the comparable snapshot.
func SnapshotOf(in *Info, disks []Disk, nics []Adapter, drv []DriverInfo) Snapshot {
	s := Snapshot{
		Windows: strings.TrimSpace(fmt.Sprintf("%s %s build %d.%d", in.OS.Caption, in.OS.DisplayVersion, in.OS.Build, in.OS.UBR)),
		CPU:     in.CPU.Name, Memory: MemorySummary(in.Memory), Board: in.Board,
		BIOS: strings.TrimSpace(in.BIOS + " " + in.BIOSDate), Devices: map[string]string{},
	}
	add := func(kind, name, version string) {
		key := kind + ": " + name
		for n := 2; ; n++ { // two identical disks
			if _, dup := s.Devices[key]; !dup {
				break
			}
			key = fmt.Sprintf("%s: %s #%d", kind, name, n)
		}
		s.Devices[key] = version
	}
	for _, g := range in.GPUs {
		if g.Virtual {
			continue
		}
		v := g.VendorVersion
		if v == "" {
			v = g.DriverVersion
		}
		add("gpu", g.Name, "driver "+v)
	}
	for _, d := range disks {
		if !d.External {
			add("disk", d.Model, "firmware "+d.Firmware)
		}
	}
	for _, n := range nics {
		if !n.Virtual {
			add("network", n.Name, "driver "+n.Driver)
		}
	}
	for _, d := range drv {
		// Keyed by role and provider: the device that represents the group
		// can change its name between driver versions.
		add(d.Role, d.Provider, "driver "+d.Version)
	}
	return s
}

// Delta is one difference between two snapshots.
type Delta struct {
	Item   string `json:"item"`
	Before string `json:"before"` // "" = new
	After  string `json:"after"`  // "" = gone
}

// Diff compares an older with a newer snapshot.
func Diff(old, cur Snapshot) []Delta {
	var out []Delta
	cmp := func(item, a, b string) {
		if a != b {
			out = append(out, Delta{item, a, b})
		}
	}
	cmp("Windows", old.Windows, cur.Windows)
	cmp("CPU", old.CPU, cur.CPU)
	cmp("Memory", old.Memory, cur.Memory)
	cmp("Board", old.Board, cur.Board)
	cmp("BIOS", old.BIOS, cur.BIOS)
	keys := map[string]bool{}
	for k := range old.Devices {
		keys[k] = true
	}
	for k := range cur.Devices {
		keys[k] = true
	}
	for _, k := range sortedKeys(keys) {
		cmp(k, old.Devices[k], cur.Devices[k])
	}
	return out
}

// DecodeSnapshot reads a stored snapshot.
func DecodeSnapshot(b json.RawMessage) (Snapshot, error) {
	var s Snapshot
	err := json.Unmarshal(b, &s)
	return s, err
}
