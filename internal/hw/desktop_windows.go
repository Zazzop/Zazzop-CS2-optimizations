package hw

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procEnumDisplayDevices = windows.NewLazySystemDLL("user32.dll").NewProc("EnumDisplayDevicesW")

// DesktopAdapter is a graphics card that shows a part of the desktop.
type DesktopAdapter struct {
	ID      string // PnP id without the instance: PCI\VEN_10DE&DEV_1FB9&SUBSYS_...
	Primary bool   // it has the main display
}

// Is reports whether a is the card with this PnP device id. One of the two can
// be shorter: without revision or instance.
func (a DesktopAdapter) Is(pnp string) bool {
	n := min(len(a.ID), len(pnp))
	return strings.Contains(strings.ToUpper(pnp[:n]), "&DEV_") && strings.EqualFold(pnp[:n], a.ID[:n])
}

// DesktopAdapters lists them, once per active output. Swapped in tests.
var DesktopAdapters = func() []DesktopAdapter {
	type displayDevice struct { // DISPLAY_DEVICEW
		cb    uint32
		name  [32]uint16
		text  [128]uint16
		state uint32
		id    [128]uint16
		key   [128]uint16
	}
	const attached, primary = 1, 4
	var out []DesktopAdapter
	for i := range uint32(64) {
		var d displayDevice
		d.cb = uint32(unsafe.Sizeof(d))
		if r, _, _ := procEnumDisplayDevices.Call(0, uintptr(i), uintptr(unsafe.Pointer(&d)), 0); r == 0 {
			break
		}
		if d.state&attached != 0 {
			out = append(out, DesktopAdapter{windows.UTF16ToString(d.id[:]), d.state&primary != 0})
		}
	}
	return out
}
