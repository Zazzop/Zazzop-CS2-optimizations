package core

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrDeclined means the user answered "No" to the administrator prompt.
var ErrDeclined = errors.New("the administrator prompt was declined, nothing was changed")

var procShellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size         uint32
	mask         uint32
	hwnd         windows.Handle
	verb         *uint16
	file         *uint16
	parameters   *uint16
	directory    *uint16
	show         int32
	instApp      windows.Handle
	idList       uintptr
	class        *uint16
	hkeyClass    windows.Handle
	hotKey       uint32
	iconOrMon    windows.Handle
	processHndle windows.Handle
}

// StartElevated starts this executable with args through the UAC prompt and
// without a visible window. The caller closes the returned process handle.
func StartElevated(args []string) (windows.Handle, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = windows.EscapeArg(a)
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	params, err := windows.UTF16PtrFromString(strings.Join(quoted, " "))
	if err != nil {
		return 0, err
	}
	const noCloseProcess, noAsync = 0x40, 0x100
	in := shellExecuteInfo{mask: noCloseProcess | noAsync, verb: verb, file: file, parameters: params, show: windows.SW_HIDE}
	in.size = uint32(unsafe.Sizeof(in))
	ok, _, callErr := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&in)))
	if ok == 0 {
		if errors.Is(callErr, windows.ERROR_CANCELLED) {
			return 0, ErrDeclined
		}
		return 0, fmt.Errorf("cannot start with administrator rights: %w", callErr)
	}
	return in.processHndle, nil
}

var procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
var procFreeConsole = kernel32.NewProc("FreeConsole")

// OwnsConsole reports whether this process is the only one in its console:
// it was started from Explorer, and the console window exists only for it.
func OwnsConsole() bool {
	var ids [4]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return n == 1
}

// DropConsole closes the console window of a process that owns it.
func DropConsole() { _, _, _ = procFreeConsole.Call() }
