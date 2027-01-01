package engine

import (
	"encoding/json"
	"io/fs"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	files "github.com/Zazzop/Zazzop-CS2-optimizations/engine"
)

func TestParseData(t *testing.T) {
	got, err := ParseData([]byte("\ufeff# comment\r\n@{\r\n  A = 'it''s'; B = \"x\" # end\r\n  'C d' = @('a', 'b'\r\n    'c'  # with a comment\r\n    @{ N = -1; H = 0xFF; M = 0xFFFFFFFF; P = 0.5 })\r\n" +
		"  D = 'x', 'y'\r\n  E = @()\r\n  F = $true; G = $null; H = $False\r\n  I =\r\n    @{}\r\n}\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"A": "it's", "B": "x", "C d": []any{"a", "b", "c", map[string]any{"N": int64(-1), "H": int64(255), "M": int64(-1), "P": 0.5}},
		"D": []any{"x", "y"}, "E": []any{}, "F": true, "G": nil, "H": false, "I": map[string]any{}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %#v\nwant %#v", got, want)
	}
}

func TestParseDataRefusesCode(t *testing.T) {
	for _, bad := range []string{"", "@{", "@('a')", "@{ A = $env:TEMP }", "@{ A = Get-Date }", `@{ A = "$x" }`, "@{ A = 1.x }", "@{ A = 'x }", "@{ A = 1; A = 2 }", "@{ A 1 }", "@{} 1"} {
		if v, err := ParseData([]byte(bad)); err == nil {
			t.Errorf("%q was read as %#v", bad, v)
		}
	}
}

// PowerShell is the judge of what its files say.
func TestParseDataAgreesWithPowerShell(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Windows PowerShell")
	}
	dir, err := filepath.Abs(filepath.Join("..", "..", "engine"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	_ = fs.WalkDir(files.Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && path.Ext(p) == ".psd1" {
			names = append(names, p)
		}
		return err
	})
	if len(names) < 10 {
		t.Fatalf("only %d data files found", len(names))
	}
	script := "[Console]::OutputEncoding = New-Object Text.UTF8Encoding $false; $env:PSModulePath = \"$PSHOME\\Modules\"; $r = [ordered]@{};" +
		"foreach ($n in '" + strings.Join(names, "','") + "') { $r[$n] = Import-PowerShellDataFile -LiteralPath (Join-Path $env:CS2OPT_ENGINE_DIR $n) }; $r | ConvertTo-Json -Depth 12 -Compress"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(cmd.Environ(), "CS2OPT_ENGINE_DIR="+dir)
	out, err := cmd.Output()
	if err != nil {
		t.Skipf("Windows PowerShell cannot run here: %v", err)
	}
	var want map[string]any
	if err := json.Unmarshal(out, &want); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		m, err := readData(n)
		if err != nil {
			t.Error(err)
			continue
		}
		b, _ := json.Marshal(m)
		var got any
		_ = json.Unmarshal(b, &got)
		if !reflect.DeepEqual(got, want[n]) {
			t.Errorf("%s: this parser and PowerShell read different data", n)
		}
	}
}

func TestCatalogAndProfiles(t *testing.T) {
	c, err := Catalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"Services", "Privacy", "ScheduledTasks", "Startup", "WindowsDebloat", "PowerPlan", "FACEIT", "Network", "CPU"} {
		if len(c[m]) == 0 {
			t.Errorf("module %s has no data", m)
		}
	}
	for _, p := range profiles {
		x, err := readProfile(p.id)
		if err != nil {
			t.Fatal(err)
		}
		if x.Summary == "" || len(x.Costs) == 0 || !x.RemovesApps || x.Tier == "" {
			t.Errorf("%s is incomplete: %+v", p.id, x)
		}
		for _, s := range append([]string{x.Summary}, x.Costs...) {
			if strings.Contains(s, "Competitive") || strings.Contains(s, "Extreme") {
				t.Errorf("%s names a profile of the script version: %s", p.id, s)
			}
		}
	}
	if _, err := readProfile("turbo"); err == nil {
		t.Error("an unknown profile was accepted")
	}
}
