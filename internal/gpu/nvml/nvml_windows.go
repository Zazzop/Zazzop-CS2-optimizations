// Package nvml reads an NVIDIA GPU through NVML, the documented library behind
// nvidia-smi (docs.nvidia.com/deploy/nvml-api). It is part of the driver and is
// called in this process, so one sample costs microseconds instead of a
// started program. Read-only: no function that changes something is bound.
package nvml

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrNoDriver means that nvml.dll is missing. Drivers before 2019 keep it
// outside System32; nvidia-smi is the way to go there.
var ErrNoDriver = errors.New("nvml.dll not found in System32 (no NVIDIA driver, or a very old one)")

// ErrNotSupported means that this GPU or driver does not report the value.
var ErrNotSupported = errors.New("not reported by this GPU or driver")

const (
	retNotSupported = 3
	clockGraphics   = 0
	sensorGPU       = 0
)

var (
	dll       = windows.NewLazySystemDLL("nvml.dll")
	procs     = map[string]*windows.LazyProc{}
	procsLock sync.Mutex
)

func proc(name string) *windows.LazyProc {
	procsLock.Lock()
	defer procsLock.Unlock()
	p := procs[name]
	if p == nil {
		p = dll.NewProc(name)
		procs[name] = p
	}
	return p
}

//go:uintptrescapes
func call(name string, args ...uintptr) error {
	p := proc(name)
	if p.Find() != nil {
		return ErrNotSupported
	}
	r, _, _ := syscall.SyscallN(p.Addr(), args...)
	switch uint32(r) {
	case 0:
		return nil
	case retNotSupported:
		return ErrNotSupported
	}
	return fmt.Errorf("%s: NVML error %d", name, uint32(r))
}

// Device is one NVIDIA GPU.
type Device struct{ h uintptr }

// Open initialises NVML. Every Open needs a Close.
func Open() error {
	if dll.Load() != nil {
		return ErrNoDriver
	}
	return call("nvmlInit_v2")
}

// Close undoes one Open.
func Close() { _ = call("nvmlShutdown") }

// Devices lists the GPUs.
func Devices() ([]Device, error) {
	var n uint32
	if err := call("nvmlDeviceGetCount_v2", uintptr(unsafe.Pointer(&n))); err != nil {
		return nil, err
	}
	var out []Device
	for i := range n {
		var d Device
		if err := call("nvmlDeviceGetHandleByIndex_v2", uintptr(i), uintptr(unsafe.Pointer(&d.h))); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

type pciInfo struct { // nvmlPciInfo_t
	busLegacy                                  [16]byte
	domain, bus, device, deviceID, subSystemID uint32
	busID                                      [32]byte
}

// Name is the marketing name.
func (d Device) Name() (string, error) {
	b := make([]byte, 96) // NVML_DEVICE_NAME_V2_BUFFER_SIZE
	if err := call("nvmlDeviceGetName", d.h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b))); err != nil {
		return "", err
	}
	s, _, _ := strings.Cut(string(b), "\x00")
	return s, nil
}

// PCI returns the vendor and device number, for example 10DE and 1FB9.
func (d Device) PCI() (vendor, device uint16, err error) {
	var p pciInfo
	if err := call("nvmlDeviceGetPciInfo_v3", d.h, uintptr(unsafe.Pointer(&p))); err != nil {
		return 0, 0, err
	}
	return uint16(p.deviceID), uint16(p.deviceID >> 16), nil
}

func (d Device) u32(fn string) (float64, error) {
	var v uint32
	err := call(fn, d.h, uintptr(unsafe.Pointer(&v)))
	return float64(v), err
}

// u32At is u32 for functions that take a clock or sensor number first.
func (d Device) u32At(fn string, which uintptr) (float64, error) {
	var v uint32
	err := call(fn, d.h, which, uintptr(unsafe.Pointer(&v)))
	return float64(v), err
}

// Load is the share of time in which the GPU was busy, in percent.
func (d Device) Load() (float64, error) {
	var u struct{ gpu, memory uint32 }
	if err := call("nvmlDeviceGetUtilizationRates", d.h, uintptr(unsafe.Pointer(&u))); err != nil {
		return 0, err
	}
	return float64(u.gpu), nil
}

// TempC is the temperature of the chip.
func (d Device) TempC() (float64, error) {
	t := struct {
		version, sensor uint32
		temp            int32
	}{version: 12 | 1<<24}
	if err := call("nvmlDeviceGetTemperatureV", d.h, uintptr(unsafe.Pointer(&t))); err == nil {
		return float64(t.temp), nil
	}
	return d.u32At("nvmlDeviceGetTemperature", sensorGPU) // before driver 560
}

// ClockMHz is the current graphics clock.
func (d Device) ClockMHz() (float64, error) { return d.u32At("nvmlDeviceGetClockInfo", clockGraphics) }

// PowerW is the power draw of the board.
func (d Device) PowerW() (float64, error) {
	mw, err := d.u32("nvmlDeviceGetPowerUsage")
	return mw / 1000, err
}

// PState is the performance state, 0 (highest) to 15.
func (d Device) PState() (int, error) {
	v, err := d.u32("nvmlDeviceGetPerformanceState")
	if err == nil && v > 15 {
		err = ErrNotSupported // NVML_PSTATE_UNKNOWN
	}
	return int(v), err
}

// Memory returns used and total video memory in bytes, counted like
// nvidia-smi: without what the driver reserves for itself.
func (d Device) Memory() (used, total uint64, err error) {
	m := struct {
		version                     uint32
		total, reserved, free, used uint64
	}{version: 40 | 2<<24}
	if err := call("nvmlDeviceGetMemoryInfo_v2", d.h, uintptr(unsafe.Pointer(&m))); err == nil {
		return m.used, m.total, nil
	}
	var old struct{ total, free, used uint64 }
	if err := call("nvmlDeviceGetMemoryInfo", d.h, uintptr(unsafe.Pointer(&old))); err != nil {
		return 0, 0, err
	}
	return old.used, old.total, nil
}

// Clock limit reasons (nvml.h).
const (
	ReasonIdle        = 0x1
	ReasonPowerCap    = 0x4
	ReasonHWSlowdown  = 0x8
	ReasonSWThermal   = 0x20
	ReasonHWThermal   = 0x40
	ReasonPowerBrake  = 0x80
	reasonsNewName    = "nvmlDeviceGetCurrentClocksEventReasons"
	reasonsOldName    = "nvmlDeviceGetCurrentClocksThrottleReasons"
	reasonsOfInterest = ReasonPowerCap | ReasonHWSlowdown | ReasonSWThermal | ReasonHWThermal | ReasonPowerBrake
)

// Limits lists what holds the clock down right now.
func (d Device) Limits() ([]string, error) {
	var v uint64
	err := call(reasonsNewName, d.h, uintptr(unsafe.Pointer(&v)))
	if errors.Is(err, ErrNotSupported) {
		err = call(reasonsOldName, d.h, uintptr(unsafe.Pointer(&v)))
	}
	if err != nil {
		return nil, err
	}
	return LimitNames(v), nil
}

// LimitNames decodes the bit mask with the names nvidia-smi uses.
func LimitNames(v uint64) []string {
	var out []string
	for _, r := range []struct {
		bit  uint64
		name string
	}{{ReasonPowerCap, "sw_power_cap"}, {ReasonHWSlowdown, "hw_slowdown"}, {ReasonSWThermal, "sw_thermal_slowdown"},
		{ReasonHWThermal, "hw_thermal_slowdown"}, {ReasonPowerBrake, "hw_power_brake_slowdown"}} {
		if v&reasonsOfInterest&r.bit != 0 {
			out = append(out, r.name)
		}
	}
	return out
}
