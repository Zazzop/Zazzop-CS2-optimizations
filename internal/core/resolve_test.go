package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSystemToolsWinOverPath(t *testing.T) {
	evil := t.TempDir()
	for _, n := range []string{"powershell.exe", "icacls.exe", "sfc.exe"} {
		if err := os.WriteFile(filepath.Join(evil, n), []byte("MZ"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(evil, "only-on-path.exe"), []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", evil+";"+os.Getenv("PATH"))
	for _, n := range []string{"powershell.exe", "icacls.exe", "sfc.exe", "icacls"} {
		p, err := resolveExe(n)
		if err != nil || strings.HasPrefix(strings.ToLower(p), strings.ToLower(evil)) {
			t.Errorf("%s resolved to %s (%v)", n, p, err)
		}
	}
	if p, err := resolveExe("only-on-path.exe"); err != nil || filepath.Dir(p) != evil {
		t.Errorf("PATH lookup: %s %v", p, err)
	}
	if _, err := resolveExe("no-such-tool-x.exe"); err == nil {
		t.Error("missing tool found")
	}
}

func TestProcessInfoSelf(t *testing.T) {
	p, started, err := ProcessInfo(uint32(os.Getpid()))
	if err != nil || !strings.HasSuffix(strings.ToLower(p), ".exe") || time.Since(started) < 0 || time.Since(started) > time.Hour {
		t.Errorf("%s %v %v", p, started, err)
	}
}
