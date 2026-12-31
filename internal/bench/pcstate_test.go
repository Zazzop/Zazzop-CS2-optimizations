package bench

import (
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cs2"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/win/winsvc"
)

func TestComparisonNamesWhatChangedOnThePC(t *testing.T) {
	tc := setupRun(t)
	tc.Elevated = true
	old := readGame
	defer func() { readGame = old }()
	game := cs2.GameFacts{LaunchOptions: "-novid", FPSMax: "400", Reflex: "1", Video: map[string]string{"setting.msaa_samples": "4", "setting.defaultres": "1280", "setting.defaultresheight": "960"}}
	readGame = func(*cli.Ctx) cs2.GameFacts { return game }
	procs := []core.Proc{{PID: 4242, Name: "cs2.exe"}, {PID: 1, Name: "chrome.exe"}, {PID: 2, Name: "chrome.exe"}}
	processLister = func() ([]core.Proc, error) { return procs, nil }
	const run = `Software\Microsoft\Windows\CurrentVersion\Run`
	tc.FReg.Set("HKCU", run, "SOMELAUNCHER", core.String(`C:\x.exe`))
	args := []string{"--duration", "5", "--delay", "0", "--no-telemetry", "--label"}
	if err := runBenchmark(tc.Ctx, append(args, "before")); err != nil {
		t.Fatal(err)
	}

	game = cs2.GameFacts{LaunchOptions: "", FPSMax: "0", Reflex: "1", Video: map[string]string{"setting.msaa_samples": "0", "setting.defaultres": "1280", "setting.defaultresheight": "960"}}
	procs = append(procs[:1:1], core.Proc{PID: 9, Name: "obs64.exe"}, core.Proc{PID: 10, Name: "PresentMon-2.6.1-x64.exe"})
	winsvc.Default = &winsvc.Fake{Services: []winsvc.Service{{Name: "SysMain", State: "stopped", Start: "disabled"}, {Name: "Spooler", State: "running", Start: "manual"}}}
	tc.FReg.Set("HKCU", `Software\Microsoft\GameBar`, "AutoGameModeEnabled", core.Dword(0))
	_ = tc.FReg.Delete("HKCU", run, "SOMELAUNCHER")
	if err := runBenchmark(tc.Ctx, append(args, "after")); err != nil {
		t.Fatal(err)
	}

	tc.SetJSON(true)
	tc.Stdout.Reset()
	if err := runCompare(tc.Ctx, []string{"before", "after"}); err != nil {
		t.Fatal(err)
	}
	var cmp Comparison
	if err := jsonUnmarshal(tc.Stdout.Bytes(), &cmp); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range cmp.Changes {
		got = append(got, x.Kind+"|"+x.Name[strings.LastIndex(x.Name, " ")+1:]+"|"+x.Before+"|"+x.After)
	}
	want := []string{"video|setting.msaa_samples|4|0", "windows|AutoGameModeEnabled|not set|0", "service|SysMain|auto, running|disabled",
		"startup|SOMELAUNCHER|starts with Windows|off", "process|chrome.exe|running|not running", "process|obs64.exe|not running|running"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("changes:\n%s", strings.Join(got, "\n"))
	}
	if notes := strings.Join(cmp.Notes, " "); !strings.Contains(notes, "fps_max 400 → 0") || !strings.Contains(notes, "launch options -novid → not set") || strings.Contains(notes, "Reflex") {
		t.Errorf("notes: %s", notes)
	}
	tc.SetJSON(false)
	tc.Stdout.Reset()
	if err := runCompare(tc.Ctx, []string{"before", "after"}); err != nil || !strings.Contains(tc.Stdout.String()+tc.Stderr.String(), "Changed on the PC between the runs (6)") {
		t.Errorf("%v\n%s", err, tc.Stdout.String())
	}
}

func TestStateOfImportsIsNotKnown(t *testing.T) {
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	l, note := pcChanges(tc.Ctx, []*Summary{{ID: "20261220-120000"}}, []*Summary{{ID: "20261221-120000"}})
	if l == nil || len(l) != 0 || note == "" {
		t.Errorf("%v %q", l, note)
	}
}
