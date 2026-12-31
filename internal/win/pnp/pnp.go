// Package pnp enumerates Plug and Play devices through SetupAPI (no
// PowerShell: Get-PnpDevice over all devices takes minutes on some PCs) and
// provides pure helpers to walk the device tree. It is shared by
// `windows devices` (ghost devices) and `system usb` (USB topology).
package pnp

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Device is one device node.
type Device struct {
	InstanceID    string    `json:"instanceId"`
	Class         string    `json:"class"`
	Name          string    `json:"name"`
	Service       string    `json:"service,omitempty"`
	Parent        string    `json:"parent,omitempty"`
	HardwareIDs   []string  `json:"hardwareIds,omitempty"`
	CompatibleIDs []string  `json:"compatibleIds,omitempty"`
	Present       bool      `json:"present"`
	LastRemoval   time.Time `json:"lastRemoval,omitzero"`
	// Problem is the Configuration Manager problem code (0 = none) of a
	// present device; see ProblemText.
	Problem        int    `json:"problem,omitempty"`
	DriverVersion  string `json:"driverVersion,omitempty"`
	DriverDate     string `json:"driverDate,omitempty"` // YYYY-MM-DD
	DriverProvider string `json:"driverProvider,omitempty"`
}

// Lister enumerates devices; all=false returns only present devices.
type Lister func(all bool) ([]Device, error)

// Enumerate is the real implementation (SetupAPI on Windows); tests swap it.
var Enumerate Lister = enumerate

// Index maps upper-cased instance IDs to devices.
type Index map[string]Device

// NewIndex builds an index.
func NewIndex(ds []Device) Index {
	ix := Index{}
	for _, d := range ds {
		ix[strings.ToUpper(d.InstanceID)] = d
	}
	return ix
}

// Get looks up a device by instance ID (case-insensitive).
func (ix Index) Get(id string) (Device, bool) {
	d, ok := ix[strings.ToUpper(id)]
	return d, ok
}

// Ancestors returns the parent chain of id, nearest first (max 32 levels).
func (ix Index) Ancestors(id string) []Device {
	var out []Device
	cur, ok := ix.Get(id)
	for i := 0; ok && cur.Parent != "" && i < 32; i++ {
		p, found := ix.Get(cur.Parent)
		if !found {
			break
		}
		out = append(out, p)
		cur = p
	}
	return out
}

var venRe = regexp.MustCompile(`(?i)VEN_([0-9A-F]{4})`)
var vidRe = regexp.MustCompile(`(?i)VID_([0-9A-F]{4})`)
var pidRe = regexp.MustCompile(`(?i)PID_([0-9A-F]{4})`)

// PCIVendor extracts VEN_xxxx from a PCI instance ID.
func PCIVendor(id string) string {
	if m := venRe.FindStringSubmatch(id); m != nil {
		return strings.ToUpper(m[1])
	}
	return ""
}

// VIDPID extracts USB VID/PID.
func VIDPID(id string) (vid, pid string) {
	if m := vidRe.FindStringSubmatch(id); m != nil {
		vid = strings.ToUpper(m[1])
	}
	if m := pidRe.FindStringSubmatch(id); m != nil {
		pid = strings.ToUpper(m[1])
	}
	return
}

// VendorName maps common USB host controller PCI vendor IDs.
func VendorName(ven string) string {
	switch strings.ToUpper(ven) {
	case "8086":
		return "Intel"
	case "1022":
		return "AMD"
	case "1B21":
		return "ASMedia"
	case "1912":
		return "Renesas"
	case "1106":
		return "VIA"
	case "1B73":
		return "Fresco Logic"
	case "10DE":
		return "NVIDIA"
	case "1002":
		return "AMD/ATI"
	case "":
		return "unknown"
	}
	return "vendor 0x" + strings.ToUpper(ven)
}

// HasPrefixFold reports whether s starts with prefix, ignoring case.
func HasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// problemText holds the CM_PROB_* codes of Cfg.h with a plain explanation.
// Source: learn.microsoft.com/windows-hardware/drivers/install/device-manager-error-messages
var problemText = map[int][2]string{
	1:  {"CM_PROB_NOT_CONFIGURED", "not configured correctly: install its driver"},
	3:  {"CM_PROB_OUT_OF_MEMORY", "driver may be corrupted or the system is low on memory"},
	9:  {"CM_PROB_INVALID_DATA", "firmware reports invalid data for the device"},
	10: {"CM_PROB_FAILED_START", "device cannot start: update or reinstall its driver"},
	12: {"CM_PROB_NORMAL_CONFLICT", "not enough free resources"},
	14: {"CM_PROB_NEED_RESTART", "works after a restart"},
	16: {"CM_PROB_PARTIAL_LOG_CONF", "not all resources could be identified"},
	18: {"CM_PROB_REINSTALL", "driver must be reinstalled"},
	19: {"CM_PROB_REGISTRY", "its registry configuration is damaged"},
	21: {"CM_PROB_WILL_BE_REMOVED", "Windows is removing the device"},
	22: {"CM_PROB_DISABLED", "disabled by the user"},
	24: {"CM_PROB_DEVICE_NOT_THERE", "not present or not working properly"},
	28: {"CM_PROB_FAILED_INSTALL", "no driver installed"},
	29: {"CM_PROB_HARDWARE_DISABLED", "firmware did not give it resources: check the BIOS setup"},
	31: {"CM_PROB_FAILED_ADD", "Windows cannot load its driver"},
	32: {"CM_PROB_DISABLED_SERVICE", "its driver service is disabled"},
	33: {"CM_PROB_TRANSLATION_FAILED", "Windows cannot determine its resources"},
	34: {"CM_PROB_NO_SOFTCONFIG", "Windows cannot determine its settings"},
	35: {"CM_PROB_BIOS_TABLE", "the system firmware lacks information for it: update the BIOS"},
	36: {"CM_PROB_IRQ_TRANSLATION_FAILED", "interrupt configuration mismatch"},
	37: {"CM_PROB_FAILED_DRIVER_ENTRY", "driver initialisation failed"},
	38: {"CM_PROB_DRIVER_FAILED_PRIOR_UNLOAD", "an earlier driver instance is still loaded: restart"},
	39: {"CM_PROB_DRIVER_FAILED_LOAD", "driver is missing or corrupted, or blocked (for example by Memory integrity)"},
	40: {"CM_PROB_DRIVER_SERVICE_KEY_INVALID", "driver service registration is invalid"},
	41: {"CM_PROB_LEGACY_SERVICE_NO_DEVICES", "driver loaded but its device was not found"},
	42: {"CM_PROB_DUPLICATE_DEVICE", "a duplicate device is already running"},
	43: {"CM_PROB_FAILED_POST_START", "stopped because its driver reported a problem"},
	44: {"CM_PROB_HALTED", "shut down by an application or service"},
	45: {"CM_PROB_PHANTOM", "not connected"},
	46: {"CM_PROB_SYSTEM_SHUTDOWN", "not available while Windows shuts down"},
	47: {"CM_PROB_HELD_FOR_EJECT", "prepared for safe removal: replug it"},
	48: {"CM_PROB_DRIVER_BLOCKED", "driver blocked because of known problems: install a newer one"},
	49: {"CM_PROB_REGISTRY_TOO_LARGE", "system registry hive is too large"},
	50: {"CM_PROB_SETPROPERTIES_FAILED", "properties could not be applied"},
	51: {"CM_PROB_WAITING_ON_DEPENDENCY", "waiting for another device"},
	52: {"CM_PROB_UNSIGNED_DRIVER", "driver signature cannot be verified"},
	53: {"CM_PROB_USED_BY_DEBUGGER", "reserved by the kernel debugger"},
	54: {"CM_PROB_DEVICE_RESET", "failed and is being reset"},
	55: {"CM_PROB_CONSOLE_LOCKED", "waiting for the console to be unlocked"},
	56: {"CM_PROB_NEED_CLASS_CONFIG", "waiting for its class configuration"},
	57: {"CM_PROB_GUEST_ASSIGNMENT_FAILED", "assignment to a virtual machine failed"},
}

// ProblemText names and explains a problem code.
func ProblemText(code int) (name, meaning string) {
	if t, ok := problemText[code]; ok {
		return t[0], t[1]
	}
	return "code " + strconv.Itoa(code), "unknown problem code"
}

// ModelID returns a hardware ID without the per-unit part, so that a report
// never carries a USB serial number: the last segment of an instance ID is
// the serial number for many USB devices.
func (d Device) ModelID() string {
	if len(d.HardwareIDs) > 0 {
		return d.HardwareIDs[0]
	}
	if i := strings.LastIndex(d.InstanceID, `\`); i > 0 {
		return d.InstanceID[:i]
	}
	return d.Class
}
