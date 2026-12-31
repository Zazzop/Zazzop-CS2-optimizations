// Package nvapi calls the public part of NVIDIA's NVAPI without cgo: driver
// profiles (NvAPI_DRS_*) and the display scaling (NvAPI_DISP_GetDisplayConfig).
//
// Functions, function numbers, structures and setting numbers come from the
// headers NVIDIA publishes under the MIT licence, read on 2026-12-31 (R620,
// commit 51e5aae4): https://github.com/NVIDIA/nvapi. Nothing here is reverse
// engineered. NVIDIA's own nvapi64.lib finds its functions in the same way:
// nvapi_QueryInterface(number), with the numbers of nvapi_interface.h.
package nvapi

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Numbers from nvapi_interface.h.
const (
	fnInitialize             = 0x0150e828
	fnUnload                 = 0xd22bdd7e
	fnGetErrorMessage        = 0x6c2d048c
	fnDispIDByName           = 0xae457190
	fnGetDisplayConfig       = 0x11abccf8
	fnDRSCreateSession       = 0x0694d52e
	fnDRSDestroySession      = 0xdad9cff8
	fnDRSLoadSettings        = 0x375dbd6b
	fnDRSSaveSettings        = 0xfcbc7e14
	fnDRSGetProfileInfo      = 0x61cd6fd6
	fnDRSFindProfileByName   = 0x7e4a9a0b
	fnDRSFindApplication     = 0xeee566b2
	fnDRSGetBaseProfile      = 0xda8466a0
	fnDRSGetSetting          = 0x73bf8338
	fnDRSSetSetting          = 0x577dd202
	fnDRSRestoreSettingToDef = 0x53f0381e
)

// Status is an NvAPI_Status other than NVAPI_OK.
type Status int32

// The status codes this package tells apart (nvapi_lite_common.h).
const (
	StatusError              Status = -1
	StatusNoDevice           Status = -6
	StatusEndEnumeration     Status = -7
	StatusBadStruct          Status = -9
	StatusNeedsAdmin         Status = -137
	StatusSettingNotFound    Status = -160
	StatusProfileNotFound    Status = -163
	StatusExecutableNotFound Status = -166
	StatusAmbiguous          Status = -182
)

func (s Status) Error() string {
	switch s {
	case StatusNoDevice:
		return "no NVIDIA graphics card in use"
	case StatusBadStruct:
		return "this driver expects another version of the data (NVAPI -9)"
	case StatusNeedsAdmin:
		return "the driver asks for administrator rights"
	case StatusSettingNotFound:
		return "the setting is not known to this driver"
	case StatusProfileNotFound:
		return "driver profile not found"
	case StatusExecutableNotFound:
		return "the driver has no profile for this program"
	}
	return fmt.Sprintf("NVAPI error %d", int32(s))
}

// ErrNoDriver means that nvapi64.dll is missing: no NVIDIA driver.
var ErrNoDriver = errors.New("no NVIDIA driver installed (nvapi64.dll not found)")

var (
	dll       = windows.NewLazySystemDLL("nvapi64.dll")
	procQuery = dll.NewProc("nvapi_QueryInterface")
	fnMu      sync.Mutex
	fns       = map[uint32]uintptr{}
)

func lookup(id uint32) uintptr {
	fnMu.Lock()
	defer fnMu.Unlock()
	p, ok := fns[id]
	if !ok {
		p, _, _ = procQuery.Call(uintptr(id))
		fns[id] = p
	}
	return p
}

// call runs one function. The directive keeps variables behind the uintptr
// arguments alive and on the heap.
//
//go:uintptrescapes
func call(id uint32, args ...uintptr) error {
	p := lookup(id)
	if p == 0 {
		return fmt.Errorf("NVAPI function 0x%08x is not in this driver", id)
	}
	r, _, _ := syscall.SyscallN(p, args...)
	if s := Status(int32(r)); s != 0 {
		return s
	}
	return nil
}

// Open initialises NVAPI. Close it again: the calls are counted.
func Open() error {
	if err := procQuery.Find(); err != nil {
		return ErrNoDriver
	}
	return call(fnInitialize)
}

// Close undoes one Open.
func Close() { _ = call(fnUnload) }

func version(size uintptr, v uint32) uint32 { return uint32(size) | v<<16 }

// ---------------------------------------------------------------- driver profiles

const unicodeMax = 2048 // NVAPI_UNICODE_STRING_MAX

type wide [unicodeMax]uint16

func toWide(s string) (*wide, error) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return nil, err
	}
	if len(u) > unicodeMax {
		return nil, errors.New("name too long")
	}
	w := new(wide)
	copy(w[:], u)
	return w, nil
}

// value is the 4100-byte union of NVDRS_SETTING: a DWORD, or a length and up
// to 4096 bytes. Only DWORD settings are used here.
type value struct {
	DWord uint32
	_     [4096]byte
}

// drsSetting mirrors NVDRS_SETTING_V1 (packed to 4 bytes, 12320 bytes).
type drsSetting struct {
	Version             uint32
	Name                wide
	ID                  uint32
	Type                uint32
	Location            uint32
	IsCurrentPredefined uint32
	IsPredefinedValid   uint32
	Predefined          value
	Current             value
}

// drsApplication mirrors NVDRS_APPLICATION_V4 (20492 bytes).
type drsApplication struct {
	Version, IsPredefined                 uint32
	App, Friendly, Launcher, FileInFolder wide
	Flags                                 uint32
	CommandLine                           wide
}

// drsProfile mirrors NVDRS_PROFILE_V1 (4116 bytes).
type drsProfile struct {
	Version                                    uint32
	Name                                       wide
	GPUSupport, IsPredefined, NumApps, NumSets uint32
}

// Compile-time size checks against the C structures.
var (
	_ = [1]struct{}{}[unsafe.Sizeof(drsSetting{})-12320]
	_ = [1]struct{}{}[unsafe.Sizeof(drsApplication{})-20492]
	_ = [1]struct{}{}[unsafe.Sizeof(drsProfile{})-4116]
	_ = [1]struct{}{}[unsafe.Sizeof(advTarget{})-128]
	_ = [1]struct{}{}[unsafe.Sizeof(targetInfo{})-24]
	_ = [1]struct{}{}[unsafe.Sizeof(sourceInfo{})-32]
	_ = [1]struct{}{}[unsafe.Sizeof(nvPath{})-48]
)

// Location says where the driver takes a value from.
type Location uint32

// NVDRS_SETTING_LOCATION.
const (
	FromProfile Location = 0 // the program's own profile
	FromGlobal  Location = 1 // the global profile the user selected
	FromBase    Location = 2 // "Global Settings"
	FromDefault Location = 3 // the driver's built-in default
)

// Setting is one DWORD setting as the driver would use it.
type Setting struct {
	ID    uint32
	Name  string
	Value uint32
	From  Location
	// UserSet: the value was set by a person or a tool. False: NVIDIA's own.
	UserSet bool
	// Predefined is NVIDIA's own value of this profile, when it has one.
	Predefined *uint32
}

// Profile is one driver profile.
type Profile struct {
	Name       string
	Predefined bool // made by NVIDIA
	Apps       int
	Settings   int
	h          uintptr
}

// DRS is an open driver settings session. Changes stay in this process until
// Save.
type DRS struct {
	h uintptr
}

// OpenDRS loads the driver settings of this PC.
func OpenDRS() (*DRS, error) {
	if err := Open(); err != nil {
		return nil, err
	}
	d := &DRS{}
	if err := call(fnDRSCreateSession, uintptr(unsafe.Pointer(&d.h))); err != nil {
		Close()
		return nil, err
	}
	if err := call(fnDRSLoadSettings, d.h); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// Close ends the session. Unsaved changes are dropped.
func (d *DRS) Close() {
	_ = call(fnDRSDestroySession, d.h)
	Close()
}

func (d *DRS) profile(h uintptr) (Profile, error) {
	in := &drsProfile{Version: version(unsafe.Sizeof(drsProfile{}), 1)}
	if err := call(fnDRSGetProfileInfo, d.h, h, uintptr(unsafe.Pointer(in))); err != nil {
		return Profile{}, err
	}
	return Profile{Name: windows.UTF16ToString(in.Name[:]), Predefined: in.IsPredefined != 0, Apps: int(in.NumApps), Settings: int(in.NumSets), h: h}, nil
}

// Base returns the profile behind "Global Settings".
func (d *DRS) Base() (Profile, error) {
	var h uintptr
	if err := call(fnDRSGetBaseProfile, d.h, uintptr(unsafe.Pointer(&h))); err != nil {
		return Profile{}, err
	}
	return d.profile(h)
}

// ForApp finds the profile the driver applies to a program. With a full path
// the answer is exact; a bare name can be ambiguous.
func (d *DRS) ForApp(exe string) (Profile, error) {
	name, err := toWide(exe)
	if err != nil {
		return Profile{}, err
	}
	app := &drsApplication{Version: version(unsafe.Sizeof(drsApplication{}), 4)}
	var h uintptr
	if err := call(fnDRSFindApplication, d.h, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(app))); err != nil {
		return Profile{}, err
	}
	return d.profile(h)
}

// ByName finds a profile by its name.
func (d *DRS) ByName(name string) (Profile, error) {
	w, err := toWide(name)
	if err != nil {
		return Profile{}, err
	}
	var h uintptr
	if err := call(fnDRSFindProfileByName, d.h, uintptr(unsafe.Pointer(w)), uintptr(unsafe.Pointer(&h))); err != nil {
		return Profile{}, err
	}
	return d.profile(h)
}

// Get reads one DWORD setting of a profile. Status SettingNotFound: neither
// this profile nor a parent holds a value.
func (d *DRS) Get(p Profile, id uint32) (Setting, error) {
	s := &drsSetting{Version: version(unsafe.Sizeof(drsSetting{}), 1)}
	if err := call(fnDRSGetSetting, d.h, p.h, uintptr(id), uintptr(unsafe.Pointer(s))); err != nil {
		return Setting{}, err
	}
	// The driver repeats the number. Anything else means that the structure is
	// not what we think it is, and then no field can be trusted.
	if s.ID != id {
		return Setting{}, fmt.Errorf("the driver answered for setting 0x%08x instead of 0x%08x", s.ID, id)
	}
	if s.Type != 0 {
		return Setting{}, fmt.Errorf("setting 0x%08x is not a number (type %d)", id, s.Type)
	}
	out := Setting{ID: id, Name: windows.UTF16ToString(s.Name[:]), Value: s.Current.DWord, From: Location(s.Location), UserSet: s.IsCurrentPredefined == 0}
	if s.IsPredefinedValid != 0 {
		v := s.Predefined.DWord
		out.Predefined = &v
	}
	return out, nil
}

// Set changes one DWORD setting in this session.
func (d *DRS) Set(p Profile, id, v uint32) error {
	s := &drsSetting{Version: version(unsafe.Sizeof(drsSetting{}), 1), ID: id}
	s.Current.DWord = v
	return call(fnDRSSetSetting, d.h, p.h, uintptr(unsafe.Pointer(s)))
}

// Restore gives a setting NVIDIA's own value back, or removes it from the
// profile when NVIDIA has none.
func (d *DRS) Restore(p Profile, id uint32) error {
	return call(fnDRSRestoreSettingToDef, d.h, p.h, uintptr(id))
}

// Save writes the session to the driver's settings.
func (d *DRS) Save() error { return call(fnDRSSaveSettings, d.h) }

// ---------------------------------------------------------------- display scaling

// ScalingMode is NV_SCALING (nvapi.h).
type ScalingMode uint32

type advTarget struct { // NV_DISPLAYCONFIG_PATH_ADVANCED_TARGET_INFO_V1
	Version, Rotation, Scaling, RefreshRate1K, Flags uint32
	Connector, TVFormat, TimingOverride              int32
	HVisible, HBorder, HFront, HSync, HTotal         uint16
	HPol                                             uint8
	VVisible, VBorder, VFront, VSync, VTotal         uint16
	VPol                                             uint8
	Interlaced                                       uint16
	PixelClock                                       uint32
	ExtFlag                                          uint32
	ExtRR                                            uint16
	ExtRRx1k, ExtAspect                              uint32
	ExtRep                                           uint16
	ExtStatus                                        uint32
	ExtName                                          [40]byte
}

type targetInfo struct { // NV_DISPLAYCONFIG_PATH_TARGET_INFO_V2
	DisplayID uint32
	Details   *advTarget
	TargetID  uint32
}

type sourceInfo struct { // NV_DISPLAYCONFIG_SOURCE_MODE_INFO_V1
	Width, Height, Depth uint32
	Format               uint32
	X, Y                 int32
	Spanning, Flags      uint32
}

type nvPath struct { // NV_DISPLAYCONFIG_PATH_INFO_V2
	Version, SourceID, TargetCount uint32
	Targets                        *targetInfo
	Source                         *sourceInfo
	Flags                          uint32
	OSAdapter                      unsafe.Pointer
}

// DisplayScaling returns NVIDIA's own scaling mode of a display such as
// \\.\DISPLAY1. It says what Windows does not: whether the GPU has to scale or
// may leave it to the monitor. Read-only.
func DisplayScaling(device string) (ScalingMode, error) {
	if err := Open(); err != nil {
		return 0, err
	}
	defer Close()
	name := append([]byte(device), 0)
	var id uint32
	if err := call(fnDispIDByName, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&id))); err != nil {
		return 0, err
	}
	// Three passes, as the header describes: count, targets per path, details.
	var n uint32
	if err := call(fnGetDisplayConfig, uintptr(unsafe.Pointer(&n)), 0); err != nil {
		return 0, err
	}
	if n == 0 || n > 64 {
		return 0, fmt.Errorf("the driver reports %d display paths", n)
	}
	paths := make([]nvPath, n)
	for i := range paths {
		paths[i].Version = version(unsafe.Sizeof(nvPath{}), 2)
	}
	if err := call(fnGetDisplayConfig, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&paths[0]))); err != nil {
		return 0, err
	}
	keep := make([][]targetInfo, len(paths))
	for i := range paths {
		if paths[i].TargetCount == 0 || paths[i].TargetCount > 64 {
			continue
		}
		ts := make([]targetInfo, paths[i].TargetCount)
		for j := range ts {
			ts[j].Details = &advTarget{Version: version(unsafe.Sizeof(advTarget{}), 1)}
		}
		paths[i].Targets, keep[i] = &ts[0], ts
	}
	err := call(fnGetDisplayConfig, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&paths[0])))
	runtime.KeepAlive(keep)
	if err != nil {
		return 0, err
	}
	for _, ts := range keep {
		for _, t := range ts {
			if t.DisplayID == id && t.Details != nil {
				return ScalingMode(t.Details.Scaling), nil
			}
		}
	}
	return 0, errors.New("the NVIDIA driver does not drive this display")
}
