//go:build windows

package system

import (
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

type proc = core.Proc

var procPostMessageW = windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")

const wmClose = 0x0010

type winDesktop struct{}

func (winDesktop) Close(pids []uint32) {
	cb := syscall.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		var pid uint32
		if _, err := windows.GetWindowThreadProcessId(h, &pid); err == nil && slices.Contains(pids, pid) && windows.IsWindowVisible(h) {
			_, _, _ = procPostMessageW.Call(uintptr(h), wmClose, 0, 0)
		}
		return 1
	})
	_ = windows.EnumWindows(cb, nil)
}

// Kill ends a process, after a look at its name: the number may belong to
// another program by now.
func (winDesktop) Kill(pid uint32, exe string) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return err
	}
	if !strings.HasSuffix(strings.ToLower(windows.UTF16ToString(buf[:n])), `\`+strings.ToLower(exe)+".exe") {
		return nil
	}
	return windows.TerminateProcess(h, 0)
}

func (winDesktop) Start(file, args string) error {
	f, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var a *uint16
	if args != "" {
		if a, err = windows.UTF16PtrFromString(args); err != nil {
			return err
		}
	}
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), f, a, nil, windows.SW_SHOWMINNOACTIVE)
}
