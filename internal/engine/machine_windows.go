package engine

import (
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/system"
)

// machine holds what the recommendation looks at. Everything comes from
// Windows calls that answer at once, so the profile page opens without a wait.
type machine struct {
	Laptop      bool
	Managed     string // "a domain", "Entra ID", or empty for a private PC
	RAMGB       int
	Threads     int
	CloudFolder bool // Desktop, Documents or Pictures lie in OneDrive
}

var procPowerStatus = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus")

// readMachine is replaced in tests.
var readMachine = func(reg core.Registry) machine {
	m := machine{Threads: runtime.NumCPU(), Laptop: hasBattery(), CloudFolder: cloudFolders(reg)}
	if r, err := system.ReadRAM(); err == nil {
		// Windows does not count what the firmware keeps for itself: 15.9 is 16.
		m.RAMGB = int((r.Total + 1<<29) >> 30)
	}
	switch {
	case inDomain():
		m.Managed = "a domain"
	case len(subkeys(reg, "HKLM", `SYSTEM\CurrentControlSet\Control\CloudDomainJoin\JoinInfo`)) > 0:
		m.Managed = "Entra ID"
	}
	return m
}

func subkeys(reg core.Registry, hive, path string) []string {
	k, _ := reg.Subkeys(hive, path)
	return k
}

func hasBattery() bool {
	var s struct {
		acLine, batteryFlag, percent, saver byte
		lifeTime, fullLifeTime              uint32
	}
	if r, _, _ := procPowerStatus.Call(uintptr(unsafe.Pointer(&s))); r == 0 {
		return false
	}
	const none, unknown = 128, 255
	return s.batteryFlag != unknown && s.batteryFlag&none == 0
}

func inDomain() bool {
	var name *uint16
	var kind uint32
	if windows.NetGetJoinInformation(nil, &name, &kind) != nil {
		return false
	}
	_ = windows.NetApiBufferFree((*byte)(unsafe.Pointer(name)))
	return kind == windows.NetSetupDomainName
}

func cloudFolders(reg core.Registry) bool {
	for _, n := range []string{"Desktop", "Personal", "My Pictures"} {
		v, err := reg.Get("HKCU", `Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`, n)
		if err == nil && strings.Contains(strings.ToLower(v.Str), "onedrive") {
			return true
		}
	}
	return false
}

// Recommendation names the profile that fits this PC.
type Recommendation struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// recommend never names the aggressive profile: nothing shows that it helps
// CS2. The performance profile has costs, so it needs a reason: a small PC,
// where programs in the background take a noticeable share, and no sign that
// the PC is used for something else.
func recommend(m machine) Recommendation {
	small := []string{}
	if m.Threads > 0 && m.Threads <= 8 {
		small = append(small, fmt.Sprintf("%d CPU threads", m.Threads))
	}
	if m.RAMGB > 0 && m.RAMGB < 16 {
		small = append(small, fmt.Sprintf("%d GB RAM", m.RAMGB))
	}
	switch {
	case m.Managed != "":
		return Recommendation{"safe", "This PC belongs to " + m.Managed + ", so an organisation manages it. Ask your IT department first, and do not go further than Safe."}
	case m.Laptop:
		return Recommendation{"safe", "This is a laptop. The other profiles switch off things a laptop needs away from the desk, and heat limits the frame rate more than background programs do."}
	case len(small) > 0 && m.CloudFolder:
		return Recommendation{"safe", "With " + strings.Join(small, " and ") + " a lighter Windows helps, but your Desktop, Documents or Pictures are in OneDrive, which Performance removes or stops. Start with Safe."}
	case len(small) > 0:
		return Recommendation{"performance", "With " + strings.Join(small, " and ") + ", background programs take a noticeable share from the game. Read the costs first. If you use this PC for more than playing, take Safe."}
	default:
		return Recommendation{"safe", fmt.Sprintf("With %d CPU threads and %d GB RAM, background programs cost few frames. Safe removes most of that load. The other profiles cost Windows features for little or no gain.", m.Threads, m.RAMGB)}
	}
}
