package system

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/win/winsvc"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func backgroundCtx(t *testing.T, apply bool) (*cli.TestCtx, *winsvc.Fake) {
	t.Helper()
	t.Setenv("SystemRoot", `C:\Windows`)
	t.Setenv("ProgramFiles", `C:\Program Files`)
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("ProgramData", t.TempDir())
	f := &winsvc.Fake{Services: []winsvc.Service{
		{Name: "AnyDesk", DisplayName: "AnyDesk Service", Start: "auto", State: "running", PID: 10, ImagePath: `"C:\Program Files\AnyDesk\AnyDesk.exe" --service`},
		{Name: "Helper", Start: "delayed", ImagePath: `C:\Program Files\Helper\helper.exe`, Dependencies: nil},
		{Name: "Base", Start: "auto", ImagePath: `C:\Program Files\Base\base.exe`},
		{Name: "NeedsBase", Start: "manual", ImagePath: `C:\Program Files\Base\x.exe`, Dependencies: []string{"Base"}},
		{Name: "FACEITService", DisplayName: "FACEIT", Start: "auto", PID: 11, ImagePath: `C:\Program Files\FACEIT AC\faceitservice.exe`},
		{Name: "Schedule", Start: "auto", PID: 12, ImagePath: `C:\Windows\system32\svchost.exe -k netsvcs`},
		{Name: "RootForm", Start: "auto", ImagePath: `\SystemRoot\System32\x.exe`},
		{Name: "GpuHelper", Start: "auto", ImagePath: `C:\Windows\System32\DriverStore\FileRepository\foo\foo.exe`},
		{Name: "OnDemand", Start: "manual", ImagePath: `C:\Program Files\OnDemand\x.exe`},
	}}
	winsvc.Default = f
	oldSampler := sampler
	started := time.Now().Add(-100 * time.Second)
	sampler = fixedSampler{
		{PID: 10, Name: "AnyDesk.exe", Path: `C:\Program Files\AnyDesk\AnyDesk.exe`, PrivateWS: 50 << 20, CPU100ns: 5e7, Started: started},
		{PID: 20, Name: "Discord.exe", Path: `C:\Users\Nvidia\AppData\Local\Discord\app-1.0\Discord.exe`, PrivateWS: 300 << 20, Started: started},
		{PID: 21, Name: "Update.exe", Path: `C:\Users\Nvidia\AppData\Local\Discord\Update.exe`, PrivateWS: 10 << 20, Started: started},
		{PID: 22, Name: "x.exe", Path: `C:\Users\Nvidia\AppData\Local\DiscordX\x.exe`, PrivateWS: 1 << 30, Started: started},
	}
	t.Cleanup(func() { winsvc.Default, sampler = origSvc, oldSampler })

	tc := newCtx(t, apply)
	set := func(hive, path, name string, v core.RegValue) {
		if err := tc.FReg.Set(hive, path, name, v); err != nil {
			t.Fatal(err)
		}
	}
	set("HKCU", runKey, "Discord", core.String(`C:\Users\Nvidia\AppData\Local\Discord\Update.exe --processStart Discord.exe`))
	set("HKLM", `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "SecurityHealth", core.String(`%windir%\system32\SecurityHealthSystray.exe`))
	set("HKCU", storeStartupKey+`\Vendor.Chat_abc123\ChatStart`, "State", core.Dword(2))
	set("HKCU", storeStartupKey+`\Vendor.Off_abc123\OffStart`, "State", core.Dword(1))
	for _, s := range f.Services {
		set("HKLM", templateKey(s.Name), "ImagePath", core.String(s.ImagePath))
	}
	return tc, f
}

func TestReadBackground(t *testing.T) {
	tc, _ := backgroundCtx(t, false)
	items, err := ReadBackground(tc.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]BackgroundItem{}
	for _, x := range items {
		got[strings.ToLower(x.Key)] = x // the fake registry returns names in capitals
	}
	want := map[string]string{ // key -> part of the reason, "" when it may go
		"service:AnyDesk": "", "service:Helper": "", "service:Base": "NeedsBase", "service:FACEITService": "gaming", "service:GpuHelper": "driver",
		"startup:hkcu-run:Discord": "", "startup:hklm-run:SecurityHealth": "security", `store:Vendor.Chat_abc123\ChatStart`: "",
	}
	for k, why := range want {
		x, ok := got[strings.ToLower(k)]
		if !ok || (why == "") != (x.Keep == "") || !strings.Contains(x.Keep, why) {
			t.Errorf("%s: found %v, keep %q, want %q", k, ok, x.Keep, why)
		}
	}
	if len(items) != len(want) {
		t.Errorf("%d items, want %d: %v", len(items), len(want), got)
	}
	if a := got["service:anydesk"]; a.Processes != 1 || a.Memory != 50<<20 || a.CPU < 4 || a.CPU > 6 {
		t.Errorf("AnyDesk uses %d processes, %d bytes, %.1f %%", a.Processes, a.Memory, a.CPU)
	}
	if d := got["startup:hkcu-run:discord"]; d.Processes != 2 || d.Memory != 310<<20 {
		t.Errorf("Discord is its folder and nothing beside it: %d processes, %d bytes", d.Processes, d.Memory)
	}
	if !strings.EqualFold(items[0].Name, "Discord") || items[len(items)-1].Keep == "" {
		t.Error("the largest program that may go comes first, what stays comes last")
	}
}

func TestKeepReason(t *testing.T) {
	for _, x := range [][3]string{
		{"Steam Client Service", "Steam Client Service", `C:\Program Files (x86)\Common Files\Steam\steamservice.exe`},
		{"vgc", "vgc", `C:\Program Files\Riot Vanguard\vgc.exe`}, {"EasyAntiCheat_EOS", "Easy Anti-Cheat", `C:\X\EasyAntiCheat_EOS.exe`},
		{"NvContainerLocalSystem", "NVIDIA LocalSystem Container", `C:\X\nvcontainer.exe`}, {"AMD Crash Defender Service", "", `C:\X\amdfendrsr.exe`},
		{"edgeupdate", "Edge Update", `C:\X\MicrosoftEdgeUpdate.exe`}, {"GoogleUpdaterService1", "Google Updater", `C:\X\updater.exe`},
		{"MBAMService", "Malwarebytes Service", `C:\X\MBAMService.exe`}, {"MacriumService", "Macrium", `C:\X\m.exe`},
	} {
		if keepReason(x[0], x[1], x[2]) == "" {
			t.Errorf("%s may be switched off", x[0])
		}
	}
	for _, x := range [][2]string{
		{"AnyDesk", `C:\Program Files (x86)\AnyDesk\AnyDesk.exe`}, {"Discord", `C:\Users\Nvidia\AppData\Local\Discord\Update.exe`},
		{"Steam", `C:\Program Files (x86)\Steam\steam.exe`}, {"IntelliJ Toolbox", `C:\X\jetbrains-toolbox.exe`},
	} {
		if why := keepReason(x[0], "", x[1]); why != "" {
			t.Errorf("%s stays: %s", x[0], why)
		}
	}
}

func TestBackgroundDisableAndRollback(t *testing.T) {
	tc, f := backgroundCtx(t, true)
	if err := runBackground(tc.Ctx, []string{"--disable", `AnyDesk; startup:hkcu-run:discord ;service:Helper;store:Vendor.Chat_abc123\ChatStart; AnyDesk`}); err != nil {
		t.Fatal(err)
	}
	approved := func() bool {
		v, _ := tc.FReg.Get("HKCU", approvedBase+`\Run`, "Discord")
		on, _ := ParseApproved(v)
		return on
	}
	store := func() core.RegValue {
		v, _ := tc.FReg.Get("HKCU", storeStartupKey+`\Vendor.Chat_abc123\ChatStart`, "State")
		return v
	}
	start := func(n string) string { s, _ := winsvc.Find(f.Services, n); return s.Start }
	if start("AnyDesk") != "disabled" || start("Helper") != "disabled" || approved() || !store().Equal(core.Dword(1)) {
		t.Fatalf("not off: %s %s %v %v", start("AnyDesk"), start("Helper"), approved(), store())
	}
	for _, r := range rollbackLast(t, tc) {
		if !r.OK {
			t.Errorf("%s: %s", r.Target, r.Error)
		}
	}
	if start("AnyDesk") != "auto" || start("Helper") != "delayed" || !approved() || !store().Equal(core.Dword(2)) {
		t.Fatalf("not back: %s %s %v %v", start("AnyDesk"), start("Helper"), approved(), store())
	}
}

func TestBackgroundRefuses(t *testing.T) {
	tc, f := backgroundCtx(t, true)
	for _, bad := range []string{"FACEITService", "AnyDesk;SecurityHealth", "service:Base"} {
		if err := runBackground(tc.Ctx, []string{"--disable", bad}); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("%s: %v", bad, err)
		}
	}
	for _, bad := range []string{"Schedule", "AnyDesk;Nope", " ; ", "OnDemand"} {
		if err := runBackground(tc.Ctx, []string{"--disable", bad}); !errors.Is(err, cli.ErrUsage) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	if len(f.Calls) != 0 {
		t.Errorf("something was changed: %v", f.Calls)
	}
}

func TestOtherServiceJournal(t *testing.T) {
	for _, bad := range []svcState{{Name: "WinDefend", Start: "auto"}, {Name: "FACEITService", Start: "auto"}, {Name: "AnyDesk", Start: "manual"}, {Name: `..\Lsa`, Start: "auto"}, {Start: "auto"}} {
		if validOther(bad) == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	tc, f := backgroundCtx(t, true)
	if err := revertOther(tc.FReg, svcState{Name: "Gone", Start: "auto"}); err != nil {
		t.Errorf("a service that was uninstalled since is no error: %v", err)
	}
	if err := revertOther(tc.FReg, svcState{Name: "Schedule", Start: "auto"}); err == nil || len(f.Calls) != 0 {
		t.Error("a service of Windows was changed")
	}
}
