package hw

import (
	"encoding/binary"
	"regexp"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// PCIe link and memory window of a card, from the Configuration Manager (what
// Device Manager shows). Read-only and independent of the vendor.
var (
	cfgmgr32               = windows.NewLazySystemDLL("cfgmgr32.dll")
	procCMLocateDevNode    = cfgmgr32.NewProc("CM_Locate_DevNodeW")
	procCMGetIDListSize    = cfgmgr32.NewProc("CM_Get_Device_ID_List_SizeW")
	procCMGetIDList        = cfgmgr32.NewProc("CM_Get_Device_ID_ListW")
	procCMGetParent        = cfgmgr32.NewProc("CM_Get_Parent")
	procCMGetDeviceID      = cfgmgr32.NewProc("CM_Get_Device_IDW")
	procCMGetProperty      = cfgmgr32.NewProc("CM_Get_DevNode_PropertyW")
	procCMGetFirstLogConf  = cfgmgr32.NewProc("CM_Get_First_Log_Conf")
	procCMFreeLogConf      = cfgmgr32.NewProc("CM_Free_Log_Conf_Handle")
	procCMGetNextResDes    = cfgmgr32.NewProc("CM_Get_Next_Res_Des")
	procCMFreeResDes       = cfgmgr32.NewProc("CM_Free_Res_Des_Handle")
	procCMGetResDesSize    = cfgmgr32.NewProc("CM_Get_Res_Des_Data_Size")
	procCMGetResDesData    = cfgmgr32.NewProc("CM_Get_Res_Des_Data")
	pciVendorRe            = regexp.MustCompile(`(?i)VEN_[0-9A-F]{4}`)
	devpkeyPciDeviceFormat = windows.GUID{Data1: 0x3ab22e31, Data2: 0x8264, Data3: 0x4b4e, Data4: [8]byte{0x9a, 0xf5, 0xa8, 0xd2, 0xd8, 0xe3, 0x3e, 0x62}}
)

// DEVPKEY_PciDevice_* (pciprop.h) and DevProp_PciExpressDevice types.
const (
	pciDeviceType   = 1
	pciLinkSpeed    = 9
	pciLinkWidth    = 10
	pciMaxLinkSpeed = 11
	pciMaxLinkWidth = 12

	pciUpstreamSwitchPort   = 9
	pciDownstreamSwitchPort = 10

	idListClass     = 0x200 // CM_GETIDLIST_FILTER_CLASS
	idListPresent   = 0x100 // CM_GETIDLIST_FILTER_PRESENT
	displayClass    = "{4d36e968-e325-11ce-bfc1-08002be10318}"
	devpropUint32   = 7
	allocLogConf    = 2
	resTypeMem      = 1
	resTypeMemLarge = 7
)

// PCIDetails are properties of a graphics card's slot. 0 = not reported.
type PCIDetails struct {
	Generation    int `json:"generation,omitempty"` // drops while the card is idle
	Width         int `json:"width,omitempty"`
	MaxGeneration int `json:"maxGeneration,omitempty"`
	MaxWidth      int `json:"maxWidth,omitempty"`
	// WindowMB is the largest piece of the card's memory the CPU can reach at
	// once. Above 256 MB means that Resizable BAR is on.
	WindowMB int `json:"windowMb,omitempty"`
}

// ResizableBAR is nil when Windows does not list the memory of the card.
func (d PCIDetails) ResizableBAR() *bool {
	if d.WindowMB <= 0 {
		return nil
	}
	on := d.WindowMB > 256
	return &on
}

func locate(id string) (uint32, bool) {
	p, err := windows.UTF16PtrFromString(id)
	if err != nil {
		return 0, false
	}
	var node uint32
	r, _, _ := procCMLocateDevNode.Call(uintptr(unsafe.Pointer(&node)), uintptr(unsafe.Pointer(p)), 0)
	return node, r == 0
}

func devParent(id string) string {
	node, ok := locate(id)
	if !ok {
		return ""
	}
	var up uint32
	if r, _, _ := procCMGetParent.Call(uintptr(unsafe.Pointer(&up)), uintptr(node), 0); r != 0 {
		return ""
	}
	buf := make([]uint16, 400)
	if r, _, _ := procCMGetDeviceID.Call(uintptr(up), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); r != 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func pciNumber(id string, prop uint32) int {
	node, ok := locate(id)
	if !ok {
		return 0
	}
	key := struct {
		format windows.GUID
		id     uint32
	}{devpkeyPciDeviceFormat, prop}
	var typ, v uint32
	size := uint32(unsafe.Sizeof(v))
	r, _, _ := procCMGetProperty.Call(uintptr(node), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&size)), 0)
	if r != 0 || typ != devpropUint32 {
		return 0
	}
	return int(v)
}

// slotDevice is the device whose link is the one in the slot. Newer AMD and
// Intel cards carry a PCIe switch: the GPU itself then reports the short link
// on the card, which is always at full width.
func slotDevice(id string, parent func(string) string, typ func(string) int) string {
	vendor := strings.ToUpper(pciVendorRe.FindString(id))
	same := func(x string) bool { return vendor != "" && strings.Contains(strings.ToUpper(x), vendor) }
	if down := parent(id); same(down) && typ(down) == pciDownstreamSwitchPort {
		if up := parent(down); same(up) && typ(up) == pciUpstreamSwitchPort {
			return up
		}
	}
	return id
}

// largestMemory is the size in bytes of the largest memory range of a device.
func largestMemory(id string) uint64 {
	node, ok := locate(id)
	if !ok {
		return 0
	}
	var conf uintptr
	if r, _, _ := procCMGetFirstLogConf.Call(uintptr(unsafe.Pointer(&conf)), uintptr(node), allocLogConf); r != 0 {
		return 0
	}
	defer procCMFreeLogConf.Call(conf)
	var best uint64
	at := conf
	for {
		var next uintptr
		var typ, size uint32
		r, _, _ := procCMGetNextResDes.Call(uintptr(unsafe.Pointer(&next)), at, 0, uintptr(unsafe.Pointer(&typ)), 0)
		if at != conf {
			_, _, _ = procCMFreeResDes.Call(at)
		}
		if r != 0 {
			return best
		}
		at = next
		if typ != resTypeMem && typ != resTypeMemLarge {
			continue
		}
		if r, _, _ := procCMGetResDesSize.Call(uintptr(unsafe.Pointer(&size)), at, 0); r != 0 || size < 24 || size > 1<<16 {
			continue
		}
		b := make([]byte, size)
		if r, _, _ := procCMGetResDesData.Call(at, uintptr(unsafe.Pointer(&b[0])), uintptr(size), 0); r != 0 {
			continue
		}
		best = max(best, memoryRange(b))
	}
}

// memoryRange reads MEM_DES and MEM_LARGE_DES: count, type, first, last.
func memoryRange(b []byte) uint64 {
	if len(b) < 24 {
		return 0
	}
	first, last := binary.LittleEndian.Uint64(b[8:]), binary.LittleEndian.Uint64(b[16:])
	if last <= first {
		return 0
	}
	return last - first + 1
}

// displayDevices lists the full device ids of all present graphics cards.
func displayDevices() []string {
	class, err := windows.UTF16PtrFromString(displayClass)
	if err != nil {
		return nil
	}
	var n uint32
	if r, _, _ := procCMGetIDListSize.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(class)), idListClass|idListPresent); r != 0 || n == 0 || n > 1<<20 {
		return nil
	}
	buf := make([]uint16, n)
	if r, _, _ := procCMGetIDList.Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(&buf[0])), uintptr(n), idListClass|idListPresent); r != 0 {
		return nil
	}
	return strings.FieldsFunc(string(utf16.Decode(buf)), func(r rune) bool { return r == 0 })
}

// fullID completes a device id without the instance part.
func fullID(pnp string, all []string) string {
	for _, x := range all {
		if pnp != "" && len(x) >= len(pnp) && strings.EqualFold(x[:len(pnp)], pnp) {
			return x
		}
	}
	return ""
}

// ReadPCI reads the slot details of a card by its PnP device id, with or
// without the instance part. Swapped in tests.
var ReadPCI = func(pnp string) PCIDetails {
	if procCMLocateDevNode.Find() != nil {
		return PCIDetails{}
	}
	if pnp = fullID(pnp, displayDevices()); pnp == "" {
		return PCIDetails{}
	}
	id := slotDevice(pnp, devParent, func(x string) int { return pciNumber(x, pciDeviceType) })
	return PCIDetails{Generation: pciNumber(id, pciLinkSpeed), Width: pciNumber(id, pciLinkWidth), MaxGeneration: pciNumber(id, pciMaxLinkSpeed),
		MaxWidth: pciNumber(id, pciMaxLinkWidth), WindowMB: int(largestMemory(pnp) >> 20)}
}
