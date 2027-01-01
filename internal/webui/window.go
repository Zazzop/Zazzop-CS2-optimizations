package webui

import (
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// edgePath finds Microsoft Edge, which every supported Windows has.
func edgePath() string {
	for _, v := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if d := os.Getenv(v); d != "" {
			p := filepath.Join(d, `Microsoft\Edge\Application\msedge.exe`)
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				return p
			}
		}
	}
	return ""
}

// openWindow shows the address in an Edge window without address bar, or in
// the default browser when Edge was removed. Edge gets its own profile
// folder: no extensions, and no traces in the user's normal profile.
func openWindow(c *cli.Ctx, url string) error {
	if edge := edgePath(); edge != "" && !c.Elevated {
		profile, err := c.Paths.Sub("window")
		if err == nil {
			cmd := exec.Command(edge, "--app="+url, "--user-data-dir="+profile, "--no-first-run", "--no-default-browser-check",
				"--disable-extensions", "--disable-sync", "--disable-background-mode", "--window-size=1360,900")
			if err := cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
	}
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_NORMAL)
}
