package system

import (
	"fmt"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/power"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/store"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/win/pnp"
)

// snapshotType is the record type inside store.KindHardware.
const snapshotType = "snapshot"

// SystemInfo is the `system info` result.
type SystemInfo struct {
	*hw.Info
	Chipset     string          `json:"chipset,omitempty"`
	Disks       []hw.Disk       `json:"disks"`
	Network     []hw.Adapter    `json:"networkAdapters"`
	KeyDrivers  []hw.DriverInfo `json:"keyDrivers"`
	PowerPlan   string          `json:"powerPlan"`
	Changes     []hw.Delta      `json:"changes,omitempty"`
	ComparedTo  time.Time       `json:"comparedTo,omitzero"`
	Incomplete  []string        `json:"incomplete,omitempty"`
	ElapsedSecs float64         `json:"elapsedSeconds"`
}

// CSV lists one component per line.
func (s SystemInfo) CSV() ([]string, [][]string) {
	var rows [][]string
	add := func(kind, name, version, date, detail string) {
		rows = append(rows, []string{kind, name, version, date, detail})
	}
	add("windows", s.OS.Caption, fmt.Sprintf("%d.%d", s.OS.Build, s.OS.UBR), "", s.OS.DisplayVersion)
	add("cpu", s.CPU.Name, "", "", fmt.Sprintf("%d cores, %d threads", s.CPU.Cores, s.CPU.Threads))
	add("memory", hw.MemorySummary(s.Memory), "", "", "")
	add("board", s.Board, "", "", "")
	add("bios", s.BIOS, "", s.BIOSDate, "")
	add("chipset", s.Chipset, "", "", "")
	for _, g := range s.GPUs {
		add("gpu", g.Name, gpuDriver(g), g.DriverDate, g.Vendor)
	}
	for _, d := range s.Disks {
		add("disk", d.Model, d.Firmware, "", fmt.Sprintf("%s %s %s %s", d.Bus, d.Media, gb(d.SizeBytes), d.Health))
	}
	for _, n := range s.Network {
		add("network", n.Name, n.Driver, n.DriverDate, n.Kind+" "+n.Link)
	}
	for _, d := range s.KeyDrivers {
		add("driver", d.Device, d.Version, d.Date, d.Role+" "+d.Provider)
	}
	add("power plan", s.PowerPlan, "", "", "")
	return []string{"kind", "name", "version", "date", "detail"}, rows
}

func gpuDriver(g hw.GPU) string {
	if g.VendorVersion != "" {
		return g.VendorVersion
	}
	return g.DriverVersion
}

// gb uses decimal units, like the label on the drive.
func gb(b uint64) string {
	if b >= 1e12 {
		return fmt.Sprintf("%.2f TB", float64(b)/1e12)
	}
	return fmt.Sprintf("%.0f GB", float64(b)/1e9)
}

// collectInfo gathers the inventory. The slow parts (two CIM queries and the
// device tree) are independent and run at the same time.
func collectInfo(c *cli.Ctx) (SystemInfo, error) {
	start := time.Now()
	res := SystemInfo{}
	var devErr, pnpErr error
	var devs []pnp.Device
	devDone, pnpDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(devDone)
		res.Disks, res.Network, devErr = hw.ReadDevices(c)
	}()
	go func() {
		defer close(pnpDone)
		devs, pnpErr = pnp.Enumerate(false)
	}()
	in, err := hw.Detect(c)
	<-devDone
	<-pnpDone
	if err != nil {
		return res, err
	}
	res.Info = in
	if devErr != nil {
		res.Incomplete = append(res.Incomplete, "storage and network adapters: "+devErr.Error())
	}
	if pnpErr != nil {
		res.Incomplete = append(res.Incomplete, "driver versions: "+pnpErr.Error())
	}
	res.KeyDrivers, res.Chipset = hw.KeyDrivers(devs), hw.ChipsetName(devs)
	if st, err := power.Read(c); err == nil {
		res.PowerPlan = fmt.Sprintf("%s (%s)", st.ActiveName, st.Active)
	} else {
		res.Incomplete = append(res.Incomplete, "power plan: "+err.Error())
	}
	res.ElapsedSecs = time.Since(start).Round(10 * time.Millisecond).Seconds()
	return res, nil
}

// compareAndRemember diffs against the newest stored snapshot and stores a
// new one when something changed. An incomplete inventory is neither
// compared nor stored: missing data would look like removed hardware.
func compareAndRemember(c *cli.Ctx, res *SystemInfo) {
	if len(res.Incomplete) > 0 {
		return
	}
	cur := hw.SnapshotOf(res.Info, res.Disks, res.Network, res.KeyDrivers)
	st, err := c.History()
	if err != nil {
		c.UI.Warn("history unavailable, changes cannot be shown: %v", err)
		return
	}
	recs, _, err := st.List(store.KindHardware)
	if err != nil {
		c.UI.Warn("history unavailable, changes cannot be shown: %v", err)
		return
	}
	for i := len(recs) - 1; i >= 0; i-- {
		if recs[i].Type != snapshotType {
			continue
		}
		old, err := hw.DecodeSnapshot(recs[i].Data)
		if err != nil {
			continue
		}
		res.ComparedTo = recs[i].Time
		if res.Changes = hw.Diff(old, cur); len(res.Changes) == 0 {
			return
		}
		break
	}
	c.Remember(store.KindHardware, snapshotType, cur)
}

func runInfo(c *cli.Ctx, args []string) error {
	fs := c.Flags("system info", "Read-only inventory: Windows, CPU, GPUs, RAM, board, BIOS, chipset, disks, network adapters, power plan and key drivers.\n"+
		"A snapshot is kept in the local history when something changed, and the next run shows the difference (for example a driver update).\n"+
		"Serial numbers, MAC addresses, user and computer names are never read into the result.")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	sp := c.UI.Spin("reading hardware and drivers")
	res, err := collectInfo(c)
	sp.Stop()
	if err != nil {
		return err
	}
	compareAndRemember(c, &res)
	return c.Emit(res, func() { renderInfo(c, res) })
}

func renderInfo(c *cli.Ctx, r SystemInfo) {
	u := c.UI
	na := func(s string) string {
		if strings.TrimSpace(s) == "" {
			return "n/a"
		}
		return s
	}
	u.Header("System")
	u.KV([][2]string{
		{"Windows", fmt.Sprintf("%s %s (build %d.%d)", r.OS.Caption, r.OS.DisplayVersion, r.OS.Build, r.OS.UBR)},
		{"Machine", na(strings.TrimSpace(r.Manufacturer + " " + r.Model))},
		{"CPU", fmt.Sprintf("%s (%d cores, %d threads)", r.CPU.Name, r.CPU.Cores, r.CPU.Threads)},
		{"Memory", hw.MemorySummary(r.Memory)},
		{"Motherboard", na(r.Board)},
		{"BIOS", na(strings.TrimSpace(r.BIOS + "  " + r.BIOSDate))},
		{"Chipset", na(r.Chipset)},
		{"Power plan", na(r.PowerPlan)},
	})
	u.Header("Graphics")
	var rows [][]string
	for _, g := range r.GPUs {
		rows = append(rows, []string{g.Name, gpuDriver(g), g.DriverDate, g.DriverVersion})
	}
	u.Table([]string{"GPU", "DRIVER", "DATE", "WINDOWS VERSION"}, rows)
	u.Header("Storage")
	rows = nil
	for _, d := range r.Disks {
		h := d.Health
		if h != "healthy" {
			h = u.Yellow(h)
		}
		rows = append(rows, []string{d.Model, d.Bus, d.Media, gb(d.SizeBytes), h, d.Firmware})
	}
	u.Table([]string{"MODEL", "BUS", "TYPE", "SIZE", "HEALTH", "FIRMWARE"}, rows)
	u.Header("Network adapters")
	rows = nil
	for _, n := range r.Network {
		sp := ""
		if n.SpeedMbps > 0 {
			sp = fmt.Sprintf("%d Mbps", n.SpeedMbps)
		}
		kind := n.Kind
		if n.Virtual {
			kind += " (virtual)"
		}
		rows = append(rows, []string{n.Name, kind, n.Link, sp, n.Driver, n.DriverDate})
	}
	u.Table([]string{"ADAPTER", "KIND", "LINK", "SPEED", "DRIVER", "DATE"}, rows)
	u.Header("Key drivers")
	rows = nil
	for _, d := range r.KeyDrivers {
		rows = append(rows, []string{d.Role, d.Device, d.Version, d.Date, d.Provider})
	}
	u.Table([]string{"ROLE", "DEVICE", "VERSION", "DATE", "PROVIDER"}, rows)
	for _, s := range r.Incomplete {
		u.Warn("not read: %s", s)
	}
	switch {
	case len(r.Changes) > 0:
		u.Header("Changed since " + r.ComparedTo.Local().Format("2006-01-02 15:04"))
		rows = nil
		for _, d := range r.Changes {
			b, a := d.Before, d.After
			if b == "" {
				b = "(not present)"
			}
			if a == "" {
				a = "(gone)"
			}
			rows = append(rows, []string{d.Item, b, a})
		}
		u.Table([]string{"ITEM", "BEFORE", "NOW"}, rows)
	case !r.ComparedTo.IsZero():
		u.OK("no hardware or driver change since %s", r.ComparedTo.Local().Format("2006-01-02 15:04"))
	case len(r.Incomplete) == 0:
		u.Info("first snapshot stored; later runs show what changed")
	}
}
