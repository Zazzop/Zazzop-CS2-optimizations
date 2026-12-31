package gpu

import (
	"fmt"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

// Details are facts about one card that no vendor tool is needed for.
type Details struct {
	GPU  string         `json:"gpu"`
	PCIe *hw.PCIDetails `json:"pcie,omitempty"`
	// ResizableBAR is nil when unknown or for integrated graphics.
	ResizableBAR  *bool        `json:"resizableBar"`
	DriverAgeDays *int         `json:"driverAgeDays"`
	HAGS          *hw.HAGSCaps `json:"hags,omitempty"` // what the graphics kernel reports
	// DrivesDisplay: a monitor hangs on this card. MainDisplay: the main one.
	DrivesDisplay bool `json:"drivesDisplay"`
	MainDisplay   bool `json:"mainDisplay"`
}

// Swapped in tests.
var (
	readHAGS = func(l hw.LUID) *hw.HAGSCaps {
		a, err := hw.OpenKMT(l)
		if err != nil {
			return nil
		}
		defer a.Close()
		h, err := a.HAGS()
		if err != nil {
			return nil
		}
		return &h
	}
	now = time.Now
)

// collectDetails reads the details of all real cards.
func collectDetails(c *cli.Ctx, in *hw.Info) []Details {
	quick, desktop := quickGPUs(c.Reg), hw.DesktopAdapters()
	var out []Details
	for _, g := range realGPUs(in) {
		d := Details{GPU: g.Name}
		for _, a := range desktop {
			if a.Is(g.PNP) {
				d.DrivesDisplay, d.MainDisplay = true, d.MainDisplay || a.Primary
			}
		}
		if t, err := time.Parse("2006-01-02", g.DriverDate); err == nil {
			days := int(now().Sub(t).Hours() / 24)
			d.DriverAgeDays = &days
		}
		if !g.Integrated {
			if x := hw.ReadPCI(g.PNP); x != (hw.PCIDetails{}) {
				d.PCIe, d.ResizableBAR = &x, x.ResizableBAR()
			}
		}
		for _, q := range quick {
			if q.VendorID == g.VendorID && q.DeviceID == g.DeviceID {
				d.HAGS = readHAGS(q.LUID)
			}
		}
		out = append(out, d)
	}
	return out
}

// hagsInUse adds what is in use on the first card that supports it.
func hagsInUse(ds []Details) string {
	known := false
	for _, d := range ds {
		if d.HAGS == nil {
			continue
		}
		if known = true; d.HAGS.Supported {
			return map[bool]string{true: "; in use on ", false: "; not in use on "}[d.HAGS.Enabled] + d.GPU
		}
	}
	if known {
		return "; not supported by the driver"
	}
	return ""
}

// detailFindings judges the details (pure).
func detailFindings(in *hw.Info, ds []Details) []advice.Finding {
	var fs []advice.Finding
	add := func(f advice.Finding) { f.Module = module; fs = append(fs, f) }
	discrete, onIntegrated := "", false
	for i, g := range realGPUs(in) {
		if i >= len(ds) {
			break
		}
		if !g.Integrated {
			discrete = g.Name
		} else if ds[i].DrivesDisplay {
			onIntegrated = true
		}
	}
	for _, d := range ds {
		if x := d.PCIe; x != nil && x.Width > 0 && x.MaxWidth > 0 {
			f := advice.Finding{ID: "gpu.pcie", Title: "PCIe link: " + d.GPU, Class: advice.ClassHardware, Severity: advice.OK,
				Current: fmt.Sprintf("x%d, generation %d", x.Width, x.Generation), Expected: fmt.Sprintf("x%d, generation %d", x.MaxWidth, x.MaxGeneration),
				Detail: "The generation drops while the card is idle, the width normally does not."}
			if x.Width < x.MaxWidth {
				f.Severity = advice.Info
				f.Detail = "Fewer lanes than the card has: use the top slot, check the seating, the riser cable and M.2 drives that share lanes. Normal on many laptops and external cards, and when the slot or CPU has fewer lanes."
			}
			add(f)
		}
		if d.ResizableBAR != nil {
			cur := "off or not supported"
			if *d.ResizableBAR {
				cur = "on"
			}
			add(advice.Finding{ID: "gpu.rebar", Title: "Resizable BAR: " + d.GPU, Class: advice.ClassNeutral, Severity: advice.Info, Current: cur,
				Detail: "No proven effect in CS2. It is a setting of the BIOS (Above 4G Decoding, Re-Size BAR)."})
		}
		if d.DriverAgeDays != nil && *d.DriverAgeDays > 365 {
			add(advice.Finding{ID: "gpu.driver-age", Title: "Old graphics driver: " + d.GPU, Class: advice.ClassHardware, Severity: advice.Suggest,
				Current: fmt.Sprintf("%d days old", *d.DriverAgeDays), Expected: "less than a year", Detail: "Old drivers miss security fixes. On a laptop, look at the maker's page first.", Fix: "cs2opt gpu driver"})
		}
	}
	if discrete != "" && onIntegrated {
		f := advice.Finding{ID: "gpu.display-path", Title: "A monitor is connected to the integrated graphics", Class: advice.ClassHardware, Severity: advice.Warning, Expected: "connected to " + discrete,
			Detail: "The cable is in the mainboard, so every frame takes a detour. Plug it into " + discrete + "."}
		if in.Laptop {
			f.Severity, f.Detail = advice.Info, "Normal for the built-in screen of a laptop with two graphics chips. Some have a MUX switch or Advanced Optimus to connect the fast one directly (tool of the maker). An external monitor is often connected to the fast one."
		}
		add(f)
	}
	return fs
}

func realGPUs(in *hw.Info) []hw.GPU {
	var out []hw.GPU
	for _, g := range in.GPUs {
		if !g.Virtual {
			out = append(out, g)
		}
	}
	return out
}
