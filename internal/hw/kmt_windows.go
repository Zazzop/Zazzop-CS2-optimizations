package hw

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows' own GPU sensors, the source of Task Manager: they work for every
// vendor whose driver fills them. Read-only and documented:
// learn.microsoft.com/windows-hardware/drivers/ddi/d3dkmthk/nf-d3dkmthk-d3dkmtqueryadapterinfo
var (
	modGdi32                = windows.NewLazySystemDLL("gdi32.dll")
	procKMTOpenAdapterLuid  = modGdi32.NewProc("D3DKMTOpenAdapterFromLuid")
	procKMTQueryAdapterInfo = modGdi32.NewProc("D3DKMTQueryAdapterInfo")
	procKMTCloseAdapter     = modGdi32.NewProc("D3DKMTCloseAdapter")
	_                       = [1]struct{}{}[unsafe.Sizeof(kmtNodePerf{})-64]
	_                       = [1]struct{}{}[unsafe.Sizeof(kmtAdapterPerf{})-64]
)

// KMTQUERYADAPTERINFOTYPE.
const (
	kmtNodeMetadata = 25
	kmtNodePerfData = 61
	kmtAdapterPerfD = 62
	kmtWDDM27Caps   = 70

	engineType3D = 1 // DXGK_ENGINE_TYPE_3D
)

// LUID names an adapter until the next restart.
type LUID struct {
	Low  uint32
	High int32
}

// String is the form of the performance counter instances.
func (l LUID) String() string { return fmt.Sprintf("luid_0x%08X_0x%08X", uint32(l.High), l.Low) }

type kmtNodePerf struct { // D3DKMT_NODE_PERFDATA
	Node, Adapter                      uint32
	Frequency, MaxFrequency, MaxFreqOC uint64
	Voltage, VoltageMax, VoltageMaxOC  uint32
	_                                  uint32
	MaxTransitionLatency, Reserved     uint64
}

type kmtAdapterPerf struct { // D3DKMT_ADAPTER_PERFDATA
	Adapter                                                  uint32
	MemFrequency, MaxMemFrequency, MaxMemFreqOC, MemBW, PCIe uint64
	FanRPM, Power, Temperature                               uint32
	PowerStateOverride                                       uint8
}

// kmtNodeMetaSize is sizeof(D3DKMT_NODEMETADATA). The structure is packed to one
// byte and Windows accepts no other size: node number, engine type, name, flags.
const kmtNodeMetaSize = 78

// KMTAdapter is an open adapter handle.
type KMTAdapter struct {
	h    uint32
	node uint32 // the 3D engine
}

func (a KMTAdapter) query(typ uint32, data unsafe.Pointer, size uintptr) error {
	q := struct {
		h, typ uint32
		data   unsafe.Pointer
		size   uint32
	}{a.h, typ, data, uint32(size)}
	if r, _, _ := procKMTQueryAdapterInfo.Call(uintptr(unsafe.Pointer(&q))); r != 0 {
		return fmt.Errorf("D3DKMTQueryAdapterInfo(%d): NTSTATUS 0x%x", typ, uint32(r))
	}
	return nil
}

// OpenKMT opens an adapter for reading.
func OpenKMT(l LUID) (KMTAdapter, error) {
	if err := procKMTOpenAdapterLuid.Find(); err != nil {
		return KMTAdapter{}, err
	}
	o := struct {
		luid LUID
		h    uint32
	}{luid: l}
	if r, _, _ := procKMTOpenAdapterLuid.Call(uintptr(unsafe.Pointer(&o))); r != 0 {
		return KMTAdapter{}, fmt.Errorf("D3DKMTOpenAdapterFromLuid: NTSTATUS 0x%x", uint32(r))
	}
	a := KMTAdapter{h: o.h}
	for n := range uint32(32) {
		m := [20]uint32{n}
		if a.query(kmtNodeMetadata, unsafe.Pointer(&m), kmtNodeMetaSize) != nil {
			break
		}
		if m[1] == engineType3D {
			a.node = n
			break
		}
	}
	return a, nil
}

// Close closes the handle.
func (a KMTAdapter) Close() {
	h := a.h
	_, _, _ = procKMTCloseAdapter.Call(uintptr(unsafe.Pointer(&h)))
}

// GPUSensors are the readings of one adapter. Zero means that the driver does
// not report the value.
type GPUSensors struct {
	ClockMHz, MaxClockMHz float64
	VoltageMV             float64
	TempC                 float64
	PowerPct              float64 // of the board's limit, not watts
	FanRPM                float64
}

// Sensors reads clock, temperature and load of the power limit.
func (a KMTAdapter) Sensors() (GPUSensors, error) {
	n := kmtNodePerf{Node: a.node}
	p := kmtAdapterPerf{}
	e1 := a.query(kmtNodePerfData, unsafe.Pointer(&n), unsafe.Sizeof(n))
	e2 := a.query(kmtAdapterPerfD, unsafe.Pointer(&p), unsafe.Sizeof(p))
	if e1 != nil && e2 != nil {
		return GPUSensors{}, e1
	}
	return GPUSensors{ClockMHz: float64(n.Frequency) / 1e6, MaxClockMHz: float64(n.MaxFrequency) / 1e6, VoltageMV: float64(n.Voltage),
		TempC: float64(p.Temperature) / 10, PowerPct: float64(p.Power) / 10, FanRPM: float64(p.FanRPM)}, nil
}

// HAGSCaps is what the driver says about hardware-accelerated GPU scheduling.
type HAGSCaps struct {
	Supported bool `json:"supported"`
	Enabled   bool `json:"enabled"`
	ByDefault bool `json:"enabledByDefault"`
}

// HAGS asks the graphics kernel (D3DKMT_WDDM_2_7_CAPS).
func (a KMTAdapter) HAGS() (HAGSCaps, error) {
	var v uint32
	if err := a.query(kmtWDDM27Caps, unsafe.Pointer(&v), unsafe.Sizeof(v)); err != nil {
		return HAGSCaps{}, err
	}
	return HAGSCaps{v&1 != 0, v&2 != 0, v&4 != 0}, nil
}
