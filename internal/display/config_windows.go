package display

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Connecting and Configuring Displays (CCD) API:
// learn.microsoft.com/windows-hardware/drivers/display/ccd-apis
var (
	procGetDisplayConfigBufferSizes = user32.NewProc("GetDisplayConfigBufferSizes")
	procQueryDisplayConfig          = user32.NewProc("QueryDisplayConfig")
	procSetDisplayConfig            = user32.NewProc("SetDisplayConfig")
	procDisplayConfigGetDeviceInfo  = user32.NewProc("DisplayConfigGetDeviceInfo")
	procChangeDisplaySettingsExW    = user32.NewProc("ChangeDisplaySettingsExW")
	errNoSuchMonitor                = errors.New("this monitor is not connected or not active")
	errVendorScaling                = errors.New("the driver uses its own scaling mode, which Windows can neither describe nor restore")
	_                               = [1]struct{}{}[unsafe.Sizeof(ccdPath{})-72]
	_                               = [1]struct{}{}[unsafe.Sizeof(ccdMode{})-64]
	_                               = [1]struct{}{}[unsafe.Sizeof(ccdTargetName{})-420]
	_                               = [1]struct{}{}[unsafe.Sizeof(ccdPreferred{})-80]
	_                               = [1]struct{}{}[unsafe.Sizeof(devMode{})-220]
)

const (
	qdcOnlyActivePaths = 0x2

	sdcUseSuppliedConfig = 0x20
	sdcValidate          = 0x40
	sdcApply             = 0x80
	sdcSaveToDatabase    = 0x200
	sdcAllowChanges      = 0x400

	ccdModeSource = 1
	ccdModeTarget = 2
	ccdIdxInvalid = 0xFFFFFFFF

	ccdGetSourceName    = 1
	ccdGetTargetName    = 2
	ccdGetPreferredMode = 3

	cdsUpdateRegistry = 0x1
	cdsTest           = 0x2

	dmBitsPerPel       = 0x00040000
	dmPelsWidth        = 0x00080000
	dmPelsHeight       = 0x00100000
	dmDisplayFrequency = 0x00400000
)

type ccdLUID struct {
	Low  uint32
	High int32
}

type ccdRational struct{ Num, Den uint32 }

func (r ccdRational) hz() float64 {
	if r.Den == 0 {
		return 0
	}
	return math.Round(float64(r.Num)/float64(r.Den)*1000) / 1000
}

// ccdPath mirrors DISPLAYCONFIG_PATH_INFO.
type ccdPath struct {
	Source struct {
		Adapter                ccdLUID
		ID, ModeIdx, StatusFlg uint32
	}
	Target struct {
		Adapter                              ccdLUID
		ID, ModeIdx, Tech, Rotation, Scaling uint32
		Refresh                              ccdRational
		ScanLine                             uint32
		Available                            int32
		StatusFlg                            uint32
	}
	Flags uint32
}

// ccdMode mirrors DISPLAYCONFIG_MODE_INFO. Data is the union of
// DISPLAYCONFIG_TARGET_MODE and DISPLAYCONFIG_SOURCE_MODE.
type ccdMode struct {
	Type, ID uint32
	Adapter  ccdLUID
	Data     [6]uint64
}

func (m *ccdMode) u32(i int) uint32 { return (*[12]uint32)(unsafe.Pointer(&m.Data[0]))[i] }

func (m *ccdMode) sourceSize() (int, int) { return int(m.u32(0)), int(m.u32(1)) }

// targetSize is activeSize of DISPLAYCONFIG_VIDEO_SIGNAL_INFO: the resolution
// of the signal on the cable.
func (m *ccdMode) targetSize() (int, int) { return int(m.u32(6)), int(m.u32(7)) }

type ccdHeader struct {
	Type, Size uint32
	Adapter    ccdLUID
	ID         uint32
}

type ccdSourceName struct {
	Header ccdHeader
	Device [32]uint16
}

type ccdTargetName struct {
	Header            ccdHeader
	Flags, Tech       uint32
	EDIDMaker, EDIDID uint16
	Connector         uint32
	Name              [64]uint16
	Path              [128]uint16
}

type ccdPreferred struct {
	Header        ccdHeader
	Width, Height uint32
	Signal        [6]uint64
}

func ccdInfo(h *ccdHeader, typ, size uint32, a ccdLUID, id uint32) error {
	h.Type, h.Size, h.Adapter, h.ID = typ, size, a, id
	if r, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(h))); r != 0 {
		return windows.Errno(r)
	}
	return nil
}

func queryConfig() ([]ccdPath, []ccdMode, error) {
	if err := procQueryDisplayConfig.Find(); err != nil {
		return nil, nil, err
	}
	for range 5 {
		var np, nm uint32
		if r, _, _ := procGetDisplayConfigBufferSizes.Call(qdcOnlyActivePaths, uintptr(unsafe.Pointer(&np)), uintptr(unsafe.Pointer(&nm))); r != 0 {
			return nil, nil, fmt.Errorf("GetDisplayConfigBufferSizes: %w", windows.Errno(r))
		}
		if np == 0 || nm == 0 {
			return nil, nil, errNoDisplays
		}
		ps, ms := make([]ccdPath, np), make([]ccdMode, nm)
		r, _, _ := procQueryDisplayConfig.Call(qdcOnlyActivePaths, uintptr(unsafe.Pointer(&np)), uintptr(unsafe.Pointer(&ps[0])),
			uintptr(unsafe.Pointer(&nm)), uintptr(unsafe.Pointer(&ms[0])), 0)
		if windows.Errno(r) == windows.ERROR_INSUFFICIENT_BUFFER { // a monitor was plugged in in between
			continue
		}
		if r != 0 {
			return nil, nil, fmt.Errorf("QueryDisplayConfig: %w", windows.Errno(r))
		}
		return ps[:np], ms[:nm], nil
	}
	return nil, nil, errors.New("QueryDisplayConfig: the display configuration keeps changing")
}

func modeAt(ms []ccdMode, idx, typ uint32) *ccdMode {
	if idx == ccdIdxInvalid || int(idx) >= len(ms) || ms[idx].Type != typ {
		return nil
	}
	return &ms[idx]
}

// Paths lists the active displays with what the GPU sends to them.
func (winAPI) Paths() ([]Path, error) {
	ps, ms, err := queryConfig()
	if err != nil {
		return nil, err
	}
	var out []Path
	for _, p := range ps {
		x := Path{Scaling: Scaling(p.Target.Scaling), Rotated: p.Target.Rotation == 2 || p.Target.Rotation == 4,
			Connector: connectorName(p.Target.Tech), RefreshHz: p.Target.Refresh.hz()}
		if m := modeAt(ms, p.Source.ModeIdx, ccdModeSource); m != nil {
			x.Active.Width, x.Active.Height = m.sourceSize()
		}
		if m := modeAt(ms, p.Target.ModeIdx, ccdModeTarget); m != nil {
			x.Signal.Width, x.Signal.Height = m.targetSize()
		}
		var sn ccdSourceName
		if ccdInfo(&sn.Header, ccdGetSourceName, uint32(unsafe.Sizeof(sn)), p.Source.Adapter, p.Source.ID) == nil {
			x.Device = windows.UTF16ToString(sn.Device[:])
		}
		var tn ccdTargetName
		if ccdInfo(&tn.Header, ccdGetTargetName, uint32(unsafe.Sizeof(tn)), p.Target.Adapter, p.Target.ID) == nil {
			x.Name, x.MonitorPath = windows.UTF16ToString(tn.Name[:]), windows.UTF16ToString(tn.Path[:])
		}
		var pm ccdPreferred
		if ccdInfo(&pm.Header, ccdGetPreferredMode, uint32(unsafe.Sizeof(pm)), p.Target.Adapter, p.Target.ID) == nil {
			x.Native = Size{int(pm.Width), int(pm.Height)}
		}
		out = append(out, x)
	}
	return out, nil
}

// SetScaling changes the scaling of one monitor and leaves everything else as
// it is.
func (winAPI) SetScaling(monitorPath string, s Scaling, ph Phase) error {
	ps, ms, err := queryConfig()
	if err != nil {
		return err
	}
	found, extra := false, uintptr(0)
	for i := range ps {
		var tn ccdTargetName
		if ccdInfo(&tn.Header, ccdGetTargetName, uint32(unsafe.Sizeof(tn)), ps[i].Target.Adapter, ps[i].Target.ID) != nil ||
			!strings.EqualFold(windows.UTF16ToString(tn.Path[:]), monitorPath) {
			continue
		}
		found = true
		ps[i].Target.Scaling = uint32(s)
		src := modeAt(ms, ps[i].Source.ModeIdx, ccdModeSource)
		tgt := modeAt(ms, ps[i].Target.ModeIdx, ccdModeTarget)
		var pm ccdPreferred
		if src == nil || tgt == nil || ccdInfo(&pm.Header, ccdGetPreferredMode, uint32(unsafe.Sizeof(pm)), ps[i].Target.Adapter, ps[i].Target.ID) != nil {
			continue
		}
		sw, sh := src.sourceSize()
		tw, th := tgt.targetSize()
		if sw == tw && sh == th && (tw != int(pm.Width) || th != int(pm.Height)) {
			// The monitor does the scaling now. For the GPU to do it, the signal
			// must change to the monitor's own resolution: let Windows pick it.
			ps[i].Target.ModeIdx = ccdIdxInvalid
			extra = sdcAllowChanges
		}
	}
	if !found {
		return errNoSuchMonitor
	}
	flags := sdcUseSuppliedConfig | extra
	switch ph {
	case Validate:
		flags |= sdcValidate
	case Try:
		flags |= sdcApply
	case Save:
		flags |= sdcApply | sdcSaveToDatabase
	default:
		return errors.New("internal: unknown phase")
	}
	r, _, _ := procSetDisplayConfig.Call(uintptr(len(ps)), uintptr(unsafe.Pointer(&ps[0])), uintptr(len(ms)), uintptr(unsafe.Pointer(&ms[0])), flags)
	if r != 0 {
		return fmt.Errorf("SetDisplayConfig (%s): %w", ph, windows.Errno(r))
	}
	return nil
}

var dispChange = map[int32]string{1: "needs a restart", -1: "the display driver refused the mode", -2: "the mode is not supported",
	-3: "the mode could not be saved", -4: "invalid flags", -5: "invalid parameter", -6: "not possible with DualView"}

// SetMode changes resolution and refresh rate of one display.
func (winAPI) SetMode(device string, m Mode, ph Phase) error {
	name, err := windows.UTF16PtrFromString(device)
	if err != nil {
		return err
	}
	dm := devMode{PelsWidth: uint32(m.Width), PelsHeight: uint32(m.Height), DisplayFrequency: uint32(m.RefreshHz),
		BitsPerPel: uint32(m.BitsPerPixel), Fields: dmPelsWidth | dmPelsHeight | dmDisplayFrequency | dmBitsPerPel}
	dm.Size = uint16(unsafe.Sizeof(dm))
	var flags uintptr
	switch ph {
	case Validate:
		flags = cdsTest
	case Try: // 0: changes the picture now, saves nothing
	case Save:
		flags = cdsUpdateRegistry
	default:
		return errors.New("internal: unknown phase")
	}
	r, _, _ := procChangeDisplaySettingsExW.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&dm)), 0, flags, 0)
	if code := int32(r); code != 0 {
		return fmt.Errorf("ChangeDisplaySettingsEx (%s): %s", ph, dispChange[code])
	}
	return nil
}
