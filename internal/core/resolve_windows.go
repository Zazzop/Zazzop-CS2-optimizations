package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// resolveExe finds a program. Windows' own tools are taken from System32
// before PATH is searched: PATH may contain folders a standard user can
// write to, and an elevated cs2opt must not start a "powershell.exe" or
// "icacls.exe" planted there.
func resolveExe(name string) (string, error) {
	if name != filepath.Base(name) {
		return exec.LookPath(name)
	}
	if filepath.Ext(name) == "" {
		name += ".exe"
	}
	if sys, err := windows.GetSystemDirectory(); err == nil {
		for _, dir := range []string{sys, filepath.Join(sys, "WindowsPowerShell", "v1.0"), filepath.Join(sys, "wbem")} {
			p := filepath.Join(dir, name)
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				return p, nil
			}
		}
	}
	return exec.LookPath(name)
}

// ProcessInfo returns the image path and start time of a process. Both can
// be unavailable for protected processes.
func ProcessInfo(pid uint32) (path string, started time.Time, err error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", time.Time{}, err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err == nil {
		path = windows.UTF16ToString(buf[:n])
	}
	var c, e, k, u windows.Filetime
	if err := windows.GetProcessTimes(h, &c, &e, &k, &u); err != nil {
		return path, time.Time{}, err
	}
	return strings.TrimSpace(path), time.Unix(0, c.Nanoseconds()), nil
}
