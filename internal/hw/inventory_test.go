package hw

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/win/pnp"
)

func readDevices(t *testing.T) ([]Disk, []Adapter) {
	t.Helper()
	b, err := os.ReadFile("testdata/devices.json")
	if err != nil {
		t.Fatal(err)
	}
	ds, as, err := ParseDevices(b)
	if err != nil {
		t.Fatal(err)
	}
	return ds, as
}

func TestParseDevices(t *testing.T) {
	ds, as := readDevices(t)
	if len(ds) != 3 || ds[0].Bus != "NVMe" || ds[0].Media != "SSD" || ds[0].Health != "healthy" || ds[0].External {
		t.Fatalf("nvme = %+v", ds)
	}
	if !ds[1].External || ds[1].Health != "unknown" || ds[1].Media != "unknown" {
		t.Errorf("usb = %+v", ds[1])
	}
	if ds[2].RPM != 0 || ds[2].Health != "warning" {
		t.Errorf("hdd with unknown speed = %+v", ds[2])
	}
	if len(as) != 3 || as[0].Name != "ASIX USB to Gigabit Ethernet Family Adapter" || as[0].SpeedMbps != 1000 || !as[2].Virtual {
		t.Fatalf("adapters = %+v", as)
	}
	if as[1].Kind != "wifi" || as[1].Link != "down" || as[1].SpeedMbps != 0 {
		t.Errorf("a disconnected adapter must not show its last speed: %+v", as[1])
	}
	for _, bad := range []string{"", "[]", "{", `"x"`} {
		if _, _, err := ParseDevices([]byte(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// The storage and network classes also expose serial numbers, unique IDs and
// MAC addresses; the query must name its properties and none of these.
func TestInventoryHasNoIdentifiers(t *testing.T) {
	for _, bad := range []string{"serial", "uniqueid", "macaddress", "permanentaddress", "interfaceguid", "objectid", "csname", "username", "systemname", "select-object *"} {
		if strings.Contains(strings.ToLower(deviceScript+detectScript), bad) {
			t.Errorf("query reads %s", bad)
		}
	}
	if !strings.Contains(deviceScript, "-ClassName MSFT_PhysicalDisk -Property ") || !strings.Contains(deviceScript, "-Filter 'Hidden=FALSE' -Property ") {
		t.Error("queries must select properties explicitly")
	}
	ds, as := readDevices(t)
	devs := []pnp.Device{{InstanceID: `USB\VID_0B95&PID_1790\000000SERIAL1`, HardwareIDs: []string{`USB\VID_0B95&PID_1790`}, Class: "MEDIA", Name: "USB Audio",
		DriverVersion: "1.2", DriverProvider: "ACME", Present: true}}
	in := &Info{GPUs: []GPU{{Name: "RTX 3070", DriverVersion: "32.0.16.2147", VendorVersion: "621.47"}}}
	b, _ := json.Marshal(map[string]any{"d": ds, "a": as, "k": KeyDrivers(devs), "s": SnapshotOf(in, ds, as, KeyDrivers(devs))})
	if strings.Contains(string(b), "SERIAL1") || regexp.MustCompile(`(?i)([0-9a-f]{2}[:-]){5}[0-9a-f]{2}`).Match(b) {
		t.Fatalf("identifier leaked: %s", b)
	}
	if id := devs[0].ModelID(); id != `USB\VID_0B95&PID_1790` {
		t.Error(id)
	}
	if id := (pnp.Device{InstanceID: `USB\VID_1&PID_2\SERIAL`}).ModelID(); id != `USB\VID_1&PID_2` {
		t.Error(id)
	}
}

func TestKeyDrivers(t *testing.T) {
	devs := []pnp.Device{
		{Class: "System", Name: "Intel(R) LPC Controller (WM490) - 068E", DriverVersion: "10.1.31.2", DriverProvider: "INTEL", Present: true},
		{Class: "System", Name: "Intel(R) SMBus - 06A3", DriverVersion: "10.1.31.2", DriverProvider: "INTEL", Present: true},
		{Class: "System", Name: "Synaptics SMBus Driver", DriverVersion: "19.5", DriverProvider: "Synaptics", Present: true},
		{Class: "System", Name: "AMD PSP 11.0 Device", DriverVersion: "5.25", DriverProvider: "Advanced Micro Devices Inc.", Present: true},
		{Class: "SCSIAdapter", Name: "Standard NVM Express Controller", DriverVersion: "10.0.26100.1", DriverProvider: "Microsoft", Present: true},
		{Class: "MEDIA", Name: "Realtek(R) Audio", DriverVersion: "6.0.9354.1", DriverProvider: "Realtek Semiconductor Corp.", Present: true},
		{Class: "MEDIA", Name: "Ghost audio", DriverVersion: "1", DriverProvider: "X"},
	}
	got := KeyDrivers(devs)
	var roles []string
	for _, d := range got {
		roles = append(roles, d.Role+"="+d.Version)
	}
	if s := strings.Join(roles, " "); s != "audio=6.0.9354.1 chipset=10.1.31.2 management=5.25" {
		t.Fatalf("drivers = %s", s)
	}
	if n := ChipsetName(devs); !strings.Contains(n, "WM490") {
		t.Error(n)
	}
}

func TestSnapshotDiff(t *testing.T) {
	ds, as := readDevices(t)
	in := &Info{OS: OSInfo{Caption: "Windows 11", Build: 26100, UBR: 1}, GPUs: []GPU{{Name: "RTX 3070", VendorVersion: "621.47"}, {Name: "Parsec", Virtual: true}}}
	old := SnapshotOf(in, ds, as, nil)
	// Noise that must not count: an external disk leaves, link state and
	// speed change, a virtual adapter disappears.
	ds2 := []Disk{ds[0], ds[2]}
	as2 := append([]Adapter(nil), as[:2]...)
	as2[0].Link, as2[0].SpeedMbps = "down", 0
	if d := Diff(old, SnapshotOf(in, ds2, as2, nil)); len(d) != 0 {
		t.Fatalf("noise reported as change: %+v", d)
	}
	in.GPUs[0].VendorVersion = "625.10"
	in.OS.UBR = 2
	d := Diff(old, SnapshotOf(in, ds[:1], as, nil))
	if len(d) != 3 || d[0].Item != "Windows" || d[1].Item != "disk: Old HDD" || d[1].After != "" || d[2].Before != "driver 621.47" || d[2].After != "driver 625.10" {
		t.Fatalf("diff = %+v", d)
	}
	// Two identical disks stay two entries.
	if s := SnapshotOf(in, []Disk{ds[0], ds[0]}, nil, nil); len(s.Devices) != 3 {
		t.Fatalf("devices = %v", s.Devices)
	}
}

// CIM dates are midnight UTC; formatting the local time showed the day
// before west of Greenwich.
func TestFirmwareDateIsFormattedInUTC(t *testing.T) {
	if !strings.Contains(detectScript, "ReleaseDate.ToUniversalTime().ToString('yyyy-MM-dd')") {
		t.Error("BIOS date must be converted to UTC before formatting")
	}
}
