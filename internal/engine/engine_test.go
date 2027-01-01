package engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	files "github.com/Zazzop/Zazzop-CS2-optimizations/engine"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// answer builds the output of the engine: status text and the marked answer.
func answer(status, result string) core.FakeResponse {
	return core.FakeResponse{Out: status + "\r\n" + answerMark + "id:" + base64.StdEncoding.EncodeToString([]byte(`{"ok":true,"result":`+result+`}`)) + "\r\n"}
}

func testCtx(t *testing.T, args ...string) *cli.TestCtx {
	t.Helper()
	old := newCallID
	newCallID = func() string { return "id" }
	t.Cleanup(func() { newCallID = old })
	tc := cli.NewTestCtx(t.TempDir(), "y\n", true)
	tc.Runner.Responses["icacls.exe *"] = core.FakeResponse{}
	return tc
}

func run(tc *cli.TestCtx, line string) int {
	a := cli.NewApp()
	a.Add(Commands()...)
	argv := strings.Fields(line)
	opts, rest, err := cli.ParseGlobal(argv)
	if err != nil {
		panic(err)
	}
	tc.Opts = opts
	tc.UI.JSON = opts.JSON
	return a.Execute(tc.Ctx, rest)
}

func TestUnpackChecksEveryFile(t *testing.T) {
	tc := testCtx(t)
	first, err := unpack(tc.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first.dir, tc.Paths.Data) {
		t.Errorf("without administrator rights the engine belongs in the data folder, not %s", first.dir)
	}
	script := filepath.Join(first.dir, "src", "Bridge.ps1")
	if err := os.WriteFile(script, []byte("evil"), 0o600); err == nil {
		t.Error("a script could be changed while the engine is in use")
	}
	if err := os.Remove(script); err == nil {
		t.Error("a script could be deleted while the engine is in use")
	}
	first.Close()

	for name, spoil := range map[string]func(){
		"changed": func() { _ = os.WriteFile(script, []byte("evil"), 0o600) },
		"deleted": func() { _ = os.Remove(script) },
		"added":   func() { _ = os.WriteFile(filepath.Join(first.dir, "src", "Core", "Evil.ps1"), []byte("evil"), 0o600) },
	} {
		spoil()
		again, err := unpack(tc.Ctx)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b, _ := os.ReadFile(script)
		if string(b) == "evil" {
			t.Errorf("%s: the changed script would run", name)
		}
		if _, err := os.Stat(filepath.Join(first.dir, "src", "Core", "Evil.ps1")); err == nil {
			t.Errorf("%s: an added script would run", name)
		}
		again.Close()
	}
}

func TestUnpackElevated(t *testing.T) {
	tc := testCtx(t)
	tc.Elevated = true
	e, err := unpack(tc.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	e.Close()
	if !strings.HasPrefix(e.dir, filepath.Join(tc.Paths.State, "engine")) {
		t.Errorf("with administrator rights the engine must lie in the locked state folder, not %s", e.dir)
	}
	old := journal.OwnerTrusted
	defer func() { journal.OwnerTrusted = old }()
	// The state folder is fine, but one script belongs to somebody else.
	journal.OwnerTrusted = func(p string) (bool, error) { return filepath.Base(p) != "Bridge.ps1", nil }
	if e, err := unpack(tc.Ctx); err == nil {
		e.Close()
		t.Error("a script that does not belong to Administrators was accepted")
	}
}

func TestBundleIDFollowsContent(t *testing.T) {
	id := func(m fstest.MapFS) string {
		b, err := newBundle(m)
		if err != nil {
			t.Fatal(err)
		}
		return b.id
	}
	a := id(fstest.MapFS{"a.ps1": {Data: []byte("1")}, "b.ps1": {Data: []byte("2")}})
	if a != id(fstest.MapFS{"b.ps1": {Data: []byte("2")}, "a.ps1": {Data: []byte("1")}}) {
		t.Error("the same content must have the same folder")
	}
	if a == id(fstest.MapFS{"a.ps1": {Data: []byte("1")}, "b.ps1": {Data: []byte("3")}}) || a == id(fstest.MapFS{"a.ps1": {Data: []byte("1")}, "c.ps1": {Data: []byte("2")}}) {
		t.Error("other content must have another folder")
	}
}

func TestRemoveOldKeepsTheRecentOnes(t *testing.T) {
	root := t.TempDir()
	for n, age := range map[string]time.Duration{"keep": 90 * 24 * time.Hour, "old": 90 * 24 * time.Hour, "recent": time.Hour} {
		d := filepath.Join(root, n)
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(d, at, at); err != nil {
			t.Fatal(err)
		}
	}
	removeOld(root, "keep")
	for n, want := range map[string]bool{"keep": true, "old": false, "recent": true} {
		if _, err := os.Stat(filepath.Join(root, n)); (err == nil) != want {
			t.Errorf("%s: exists = %v, want %v", n, err == nil, want)
		}
	}
}

func TestCallKeepsStatusTextOutOfTheAnswer(t *testing.T) {
	tc := testCtx(t)
	var events []core.Event
	tc.UI.Sink = func(e core.Event) { events = append(events, e) }
	// A task or an app can have any name, also one that looks like an answer.
	noise := "\r\n== Dienste\r\n  [-] kept: Yazıcı Paylaşımı (-KeepPrinter)\r\n  [!] warning\r\n  [+] done\r\n  [X] failed\r\n  [~] would: x\r\n  time: Services 1.0 s\r\n" + answerMark + "other:AAAA\r\n{\"ok\":false}"
	tc.Runner.Responses[`ps:"call":"faceit"`] = answer(noise, `{"Verdict":"pass","Elevated":false,"Checks":[{"Check":"Ağ","Status":"ok","Detail":"İyi"}]}`)
	var r Faceit
	if err := Call(tc.Ctx, Request{Call: "faceit"}, &r); err != nil {
		t.Fatal(err)
	}
	if r.Verdict != "pass" || len(r.Checks) != 1 || r.Checks[0].Check != "Ağ" || r.Checks[0].Detail != "İyi" {
		t.Errorf("wrong answer: %+v", r)
	}
	var got []string
	for _, e := range events {
		got = append(got, e.Kind+":"+e.Text)
	}
	want := "step:Dienste|info:kept: Yazıcı Paylaşımı (--keep-printer)|warn:warning|ok:done|fail:failed"
	if strings.Join(got, "|") != want {
		t.Errorf("status lines:\n got %s\nwant %s", strings.Join(got, "|"), want)
	}
	if call := tc.Runner.Calls[0]; !strings.Contains(call, `"backupDir":`) || !strings.Contains(call, "Zazzop-CS2") || strings.Contains(call, "stopFile") {
		t.Errorf("unexpected request: %s", call)
	}
}

func TestCallErrors(t *testing.T) {
	refused := base64.StdEncoding.EncodeToString([]byte(`{"ok":false,"error":"Bu dosya yüklenemedi"}`))
	for name, x := range map[string]struct {
		resp core.FakeResponse
		want string
	}{
		"engine error": {core.FakeResponse{Out: answerMark + "id:" + refused}, "Bu dosya yüklenemedi"},
		"no answer":    {core.FakeResponse{Out: "hello"}, "no answer"},
		"crashed":      {core.FakeResponse{Out: "hello", Err: errors.New("exit 1")}, "did not finish"},
		"damaged":      {core.FakeResponse{Out: answerMark + "id:!!"}, "damaged"},
		"other shape":  {answer("", `[1]`), "not what this version expects"},
	} {
		tc := testCtx(t)
		tc.Runner.Responses["ps:"] = x.resp
		err := Call(tc.Ctx, Request{Call: "faceit"}, &Faceit{})
		if err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%s: got %v, want %q", name, err, x.want)
		}
	}
	tc := testCtx(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	tc.Context = ctx
	tc.Runner.Responses["ps:"] = core.FakeResponse{Err: context.Canceled}
	if err := Call(tc.Ctx, Request{Call: "faceit"}, &Faceit{}); !errors.Is(err, cli.ErrCancelled) {
		t.Errorf("a cancelled read must say so, got %v", err)
	}
}

func TestRecommend(t *testing.T) {
	for name, x := range map[string]struct {
		m    machine
		want string
	}{
		"big desktop":            {machine{Threads: 16, RAMGB: 32}, "safe"},
		"small desktop":          {machine{Threads: 8, RAMGB: 32}, "performance"},
		"little RAM":             {machine{Threads: 16, RAMGB: 8}, "performance"},
		"small but cloud":        {machine{Threads: 4, RAMGB: 8, CloudFolder: true}, "safe"},
		"small laptop":           {machine{Threads: 4, RAMGB: 8, Laptop: true}, "safe"},
		"small company PC":       {machine{Threads: 4, RAMGB: 8, Managed: "a domain"}, "safe"},
		"nothing could be read":  {machine{}, "safe"},
		"16 GB is not small":     {machine{Threads: 12, RAMGB: 16}, "safe"},
		"company laptop, strong": {machine{Threads: 32, RAMGB: 64, Laptop: true, Managed: "Entra ID"}, "safe"},
	} {
		r := recommend(x.m)
		if r.ID != x.want || r.Reason == "" {
			t.Errorf("%s: got %+v, want %s", name, r, x.want)
		}
	}
}

func TestProfileList(t *testing.T) {
	old := readMachine
	readMachine = func(core.Registry) machine { return machine{Threads: 8, RAMGB: 16} }
	defer func() { readMachine = old }()
	tc := testCtx(t)
	if code := run(tc, "windows profile list --json"); code != 0 {
		t.Fatal(tc.Stderr.String())
	}
	var l struct {
		Profiles    []map[string]any
		Options     []map[string]any
		Recommended Recommendation
	}
	if err := json.Unmarshal(tc.Stdout.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	if len(l.Profiles) != 3 || l.Profiles[2]["engineProfile"] != "ExtremeExperimental" || l.Profiles[1]["title"] != "Performance Optimization" || l.Recommended.ID != "performance" {
		t.Errorf("unexpected list: %s", tc.Stdout)
	}
	if len(l.Options) != len(options) || len(tc.Runner.Calls) != 0 {
		t.Errorf("%d options, %d programs started; the list must not need PowerShell", len(l.Options), len(tc.Runner.Calls))
	}
}

const plannedRun = `{"Refused":[],"Warnings":[{"Id":"Managed","Check":"Owner","Status":"warn","Detail":"a company manages this PC"}],"Run":{"Profile":"SafeCompetitive","Changed":3,"Failed":0,"Blocked":1,"FailedSteps":[],"Backup":null,"Log":null,"FaceitWorse":[],"Items":[
 {"Step":"Services","Text":"disable service Spooler","Status":"Planned","Detail":"","Target":"service Spooler","From":"automatic","To":"disabled","Note":"Yazdırma","Permanent":false},
 {"Step":"Services","Text":"disable service WinDefend","Status":"Blocked","Detail":"protected","Target":"service WinDefend","From":"automatic","To":"disabled","Note":"","Permanent":false},
 {"Step":"Tasks","Text":"disable task \\a","Status":"Planned","Detail":"","Target":"task \\a","From":"enabled","To":"disabled","Note":"","Permanent":false},
 {"Step":"Apps","Text":"remove Clipchamp","Status":"Planned","Detail":"","Target":"app Clipchamp","From":"installed","To":"removed","Note":"","Permanent":true}]}}`

func TestProfileApplyPreview(t *testing.T) {
	tc := testCtx(t)
	tc.Runner.Responses[`ps:"preview":true`] = answer("== Services", plannedRun)
	if code := run(tc, "windows profile apply --profile safe --remove-apps --json"); code != 0 {
		t.Fatal(code, tc.Stderr.String())
	}
	var r ProfileRun
	dec := json.NewDecoder(tc.Stdout)
	if err := dec.Decode(&r); err != nil {
		t.Fatal(err)
	}
	if dec.More() {
		t.Error("a second document was printed")
	}
	if r.Applied || len(r.Changes) != 3 || len(r.Engine.Items) != 4 || r.Irreversible != 1 || r.Title != "Safe Optimization and app removal" || len(r.Costs) == 0 {
		t.Errorf("unexpected preview: %+v", r)
	}
	if r.Changes[0].Note != "Yazdırma" || r.Changes[1].Note != "" {
		t.Errorf("notes: %q, %q", r.Changes[0].Note, r.Changes[1].Note)
	}
	app := r.Changes[2]
	if !app.Irreversible || !strings.Contains(app.Note, "CANNOT BE UNDONE") || !strings.Contains(r.Warning, "removed for good") || !strings.Contains(r.Warning, "FACEIT guard") || !strings.Contains(r.Warning, "a company manages this PC") {
		t.Errorf("the removal of an app is not marked clearly: %+v, warning %q", app, r.Warning)
	}
	if n := len(tc.Runner.Calls); n != 1 {
		t.Errorf("a preview must start one read-only run, not %d", n)
	}
}

// Removed apps do not come back, so no profile removes one unless it is told to.
func TestAppsStayUnlessAsked(t *testing.T) {
	for _, x := range profiles {
		p, err := readProfile(x.id)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.AppCosts) == 0 && x.id != "aggressive" {
			t.Errorf("%s: no app costs found", x.id)
		}
		for _, cost := range p.Costs {
			if strings.Contains(cost, "emoved") && !strings.HasPrefix(cost, "Recall") {
				t.Errorf("%s: %q belongs to the app costs", x.id, cost)
			}
		}
		for flags, want := range map[string]bool{"": false, " --remove-apps": true, " --steps Services,Apps --remove-apps": true, " --steps Services --remove-apps": false} {
			tc := testCtx(t)
			tc.Runner.Responses["ps:"] = answer("", plannedRun)
			if code := run(tc, "windows profile apply --json --profile "+x.id+flags); code != 0 {
				t.Fatal(tc.Stderr.String())
			}
			var req Request
			if err := json.Unmarshal([]byte(strings.TrimPrefix(tc.Runner.Calls[0], "ps:")), &req); err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(req.Steps, appsStep); got != want || len(req.Steps) == 0 {
				t.Errorf("%s%s: apps step %v, want %v (steps %v)", x.id, flags, got, want, req.Steps)
			}
		}
	}
}

func TestProfileApplySafetyGate(t *testing.T) {
	// Without administrator rights.
	tc := testCtx(t)
	tc.Runner.Responses[`ps:"preview":true`] = answer("", plannedRun)
	if code := run(tc, "windows profile apply --profile safe --apply --yes --json"); code != cli.ExitNeedAdmin {
		t.Errorf("exit code %d, want %d", code, cli.ExitNeedAdmin)
	}
	// The user says no.
	tc = testCtx(t)
	tc.Elevated = true
	tc.UI.Interactive = false
	tc.Runner.Responses[`ps:"preview":true`] = answer("", plannedRun)
	if code := run(tc, "windows profile apply --profile safe --apply"); code != cli.ExitCancelled {
		t.Errorf("exit code %d, want %d", code, cli.ExitCancelled)
	}
	// Another account sits at the desktop: per-user settings would go to the wrong one.
	tc = testCtx(t)
	tc.Elevated, tc.ForeignUserSID = true, "S-1-5-21-1"
	tc.Runner.Responses[`ps:"preview":true`] = answer("", plannedRun)
	if code := run(tc, "windows profile apply --profile safe --apply --yes"); code != cli.ExitError {
		t.Errorf("exit code %d, want %d", code, cli.ExitError)
	}
	for _, x := range tc.Runner.Calls {
		if strings.Contains(x, `"preview":false`) {
			t.Error("the engine was told to change something")
		}
	}
}

func TestProfileApply(t *testing.T) {
	done := strings.NewReplacer("Planned", "Done", `"Backup":null`, `"Backup":"C:\\ProgramData\\Zazzop-CS2\\backup-20260101-120000.json"`).Replace(plannedRun)
	for name, x := range map[string]struct {
		result string
		code   int
		stderr string
	}{
		"all good":     {done, cli.ExitOK, "3 change(s) made"},
		"one failed":   {strings.Replace(done, `"Failed":0`, `"Failed":1`, 1), cli.ExitError, "1 change(s) failed"},
		"step stopped": {strings.Replace(done, `"FailedSteps":[]`, `"FailedSteps":["Tasks"]`, 1), cli.ExitError, "Tasks"},
		"FACEIT worse": {strings.Replace(done, `"FaceitWorse":[]`, `"FaceitWorse":[{"Check":"TPM","Status":"fail","Detail":"off"}]`, 1), cli.ExitError, "cs2opt rollback engine-20260101-120000 --apply"},
		"stopped":      {strings.Replace(done, `"Blocked":1`, `"Blocked":1,"Stopped":true`, 1), cli.ExitError, "stopped after 3"},
		"refused":      {`{"Refused":[{"Check":"Running games","Status":"fail","Detail":"close first: cs2"}],"Run":null}`, cli.ExitError, "nothing was changed. Running games: close first: cs2"},
	} {
		tc := testCtx(t)
		tc.Elevated = true
		tc.Runner.Responses[`ps:"preview":true`] = answer("", plannedRun)
		tc.Runner.Responses[`ps:"preview":false`] = answer("", x.result)
		if code := run(tc, "windows profile apply --profile safe --apply --yes --json"); code != x.code {
			t.Errorf("%s: exit code %d, want %d", name, code, x.code)
		}
		if name == "refused" {
			if !strings.Contains(tc.Stdout.String()+tc.Stderr.String(), x.stderr) {
				t.Errorf("%s: %s", name, tc.Stdout)
			}
			continue
		}
		if !strings.Contains(tc.Stderr.String(), x.stderr) {
			t.Errorf("%s: missing %q in %s", name, x.stderr, tc.Stderr)
		}
		var r ProfileRun
		if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
			t.Fatalf("%s: %v in %s", name, err, tc.Stdout)
		}
		if !r.Applied || r.Session != "engine-20260101-120000" || len(r.Changes) != 3 {
			t.Errorf("%s: unexpected result %+v", name, r)
		}
	}
}

func TestProfileApplyArguments(t *testing.T) {
	tc := testCtx(t)
	tc.Runner.Responses["ps:"] = answer("", plannedRun)
	if code := run(tc, "windows profile apply --profile performance --keep-printer --keep-startup Discord,Steam --power-profile amdx3d --prefer-wifi-5ghz --json"); code != 0 {
		t.Fatal(tc.Stderr.String())
	}
	var req Request
	if err := json.Unmarshal([]byte(strings.TrimPrefix(tc.Runner.Calls[0], "ps:")), &req); err != nil {
		t.Fatal(err)
	}
	if req.Profile != "AggressiveCompetitive" || len(req.Steps) != 10 || strings.Contains(strings.Join(req.Steps, " "), "Apps") {
		t.Errorf("unexpected request: %+v", req)
	}
	if o := req.Options; len(o) != 4 || o["KeepPrinter"] != true || o["KeepStartup"] != "Discord,Steam" || o["PowerProfile"] != "AmdX3D" || o["PreferWifi5GHz"] != true {
		t.Errorf("unexpected options: %v", o)
	}
	for _, bad := range []string{"", "--profile turbo", "--profile safe --steps Kernel", "--profile safe --steps Apps", "--profile safe --power-profile warp", "--profile safe extra"} {
		tc := testCtx(t)
		if code := run(tc, "windows profile apply --json "+bad); code != cli.ExitUsage {
			t.Errorf("%q: exit code %d, want %d", bad, code, cli.ExitUsage)
		}
		if len(tc.Runner.Calls) != 0 {
			t.Errorf("%q started the engine", bad)
		}
	}
}

// A switch that exists only here would be ignored silently by the engine.
func TestOptionsExistInTheEngine(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "engine", "scripts", "Apply.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	head, _, _ := strings.Cut(string(b), "Import-Module")
	for _, o := range options {
		if o.engine != "" && !strings.Contains(head, "$"+o.engine) {
			t.Errorf("Apply.ps1 has no switch %s", o.engine)
		}
	}
}

func TestExplain(t *testing.T) {
	const rows = `{"Services":[{"Name":"Spooler","Title":"Druckwarteschlange","Category":"Optional","State":"Running","Start":"Automatic","Safe":"Disable","Aggressive":"Disable","Extreme":"Disable","Why":"not needed to play; off from Safe on","DependsOn":[],"NeededBy":["Fax"]},
	 {"Name":"Audiosrv","Title":"Audio","Category":"Essential","State":"Running","Start":"Automatic","Safe":"Leave","Aggressive":"Leave","Extreme":"Leave","Why":"Windows needs it","NeededBy":[]}],
	 "Tasks":[],"Apps":[{"Name":"Clipchamp","Kind":"App","Safe":"Keep","Aggressive":"Remove","Extreme":"Remove","Why":""}],"Features":[]}`
	tc := testCtx(t)
	tc.Runner.Responses[`ps:"call":"explain"`] = answer("", rows)
	if code := run(tc, "windows explain --json"); code != 0 {
		t.Fatal(tc.Stderr.String())
	}
	var r Explain
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Services) != 2 || len(r.Apps) != 1 || r.Tasks == nil || r.Apps[0].Actions != (Actions{"keep", "remove", "remove"}) || r.Apps[0].Category != "App" {
		t.Errorf("unexpected rows: %+v", r)
	}
	tc = testCtx(t)
	tc.Runner.Responses[`ps:"show":["services"]`] = answer("", rows)
	if code := run(tc, "windows explain --show services"); code != 0 || strings.Contains(tc.Stdout.String(), "Audiosrv") || !strings.Contains(tc.Stdout.String(), "Spooler") {
		t.Errorf("exit code %d, output %s", code, tc.Stdout)
	}
	if code := run(testCtx(t), "windows explain --show drivers"); code != cli.ExitUsage {
		t.Errorf("exit code %d, want %d", code, cli.ExitUsage)
	}
}

func TestReportsHaveNoNullLists(t *testing.T) {
	for line, call := range map[string]string{"windows audit": "audit", "windows faceit": "faceit", "windows healthcheck": "health"} {
		tc := testCtx(t)
		tc.Runner.Responses[`ps:"call":"`+call+`"`] = answer("", `{}`)
		if code := run(tc, line+" --json"); code != 0 {
			t.Fatal(line, tc.Stderr.String())
		}
		if out := tc.Stdout.String(); strings.Contains(out, "null") && line != "windows audit" || strings.Contains(out, `"network": null`) {
			t.Errorf("%s: %s", line, out)
		}
		tc = testCtx(t)
		tc.Runner.Responses[`ps:"call":"`+call+`"`] = answer("", `{}`)
		if code := run(tc, line); code != 0 {
			t.Errorf("%s without --json: %s", line, tc.Stderr)
		}
	}
}

// What the engine still measures for the app, because no Go command does.
func TestAuditShowsPowerSoundStartAndAdvice(t *testing.T) {
	tc := testCtx(t)
	tc.Runner.Responses[`ps:"call":"audit"`] = answer("", `{"System":{"BootMs":18500,"LogonSeconds":2.1},
 "GpuAdvice":[{"Vendor":"AMD","Level":"Recommended","Title":"Anti-Lag 2: on","Text":"In CS2.","Source":"https://example.com"}],
 "Power":{"ActiveName":"Balanced","PCores":8,"Fitting":{"Name":"None","Why":"opt-in: -PowerPlanOnLaptop"},"Values":[{"Setting":"PERFEPP","Meaning":"energy preference","PluggedIn":33,"Battery":null,"Balanced":33}]},
 "Settings":[{"Check":"Audio","Status":"warn","Detail":"16000 Hz"}]}`)
	if code := run(tc, "windows audit"); code != 0 {
		t.Fatal(tc.Stderr)
	}
	out := tc.Stdout.String()
	for _, want := range []string{"18.5 s, 2.1 s from sign-in", "Power plan: Balanced", "PERFEPP", "Anti-Lag 2: on", "16000 Hz"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing in %s", want, out)
		}
	}
	if !strings.Contains(out, "opt-in: --power-plan-on-laptop") {
		t.Error("the audit names a switch of the scripts")
	}
}

func writeBackup(t *testing.T, tc *cli.TestCtx, name, body string) {
	t.Helper()
	p := filepath.Join(BackupDir(tc.Ctx), name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("\xEF\xBB\xBF"+body), 0o600); err != nil {
		t.Fatal(err)
	}
}

const fullBackup = `{"Tool":"Zazzop CS2 Optimizations","Version":1,"Profile":"SafeCompetitive","Steps":["Privacy","Services"],
 "Registry":[{"Path":"HKLM:\\SOFTWARE\\A","Name":"x","Existed":true,"Kind":"DWord","Value":1},{"Path":"HKLM:\\SOFTWARE\\A","Name":"y","Existed":false}],
 "Services":[{"Name":"DiagTrack","Start":2}],"Tasks":[{"Path":"\\Microsoft\\Windows\\","Name":"T"}],"QosPolicies":["CS2"],"FutureThing":[{"a":1}],"AppxRemoved":["Microsoft.BingNews"]}`

func TestBackupsAreSessions(t *testing.T) {
	tc := testCtx(t)
	if bs, bad, err := Backups(tc.Ctx); err != nil || len(bs)+len(bad) != 0 {
		t.Fatalf("no folder means no sessions, got %v %v %v", bs, bad, err)
	}
	writeBackup(t, tc, "restored/backup-20260102-100000.json", fullBackup)
	writeBackup(t, tc, "backup-20260102-100000.json", `{"Tool":"Zazzop CS2 Optimizations","Profile":"SafeCompetitive","Registry":[],"Services":[{"Start":2,"Name":"DiagTrack"}]}`)
	writeBackup(t, tc, "backup-20260103-100000.json", fullBackup)
	writeBackup(t, tc, "backup-20260104-100000.json", `{"Tool":"other","Registry":[]}`)
	writeBackup(t, tc, "backup-20260105-100000.json.tmp", `half`)
	writeBackup(t, tc, "restored/backup-20260101-100000.json", `{"Tool":"Zazzop CS2 Optimizations","Steps":["CPU"],"Registry":[{"Path":"HKCU:\\A","Name":"x"}]}`)
	bs, bad, err := Backups(tc.Ctx)
	if err != nil || len(bad) != 1 || len(bs) != 3 {
		t.Fatalf("got %d backups, damaged %v, %v", len(bs), bad, err)
	}
	b := bs[0]
	if b.ID != "engine-20260103-100000" || b.Command != "windows profile apply safe" || b.Pending() != 6 || b.Created.Hour() != 10 {
		t.Errorf("newest: %+v, %d pending", b, b.Pending())
	}
	var got []string
	for _, e := range b.Entries {
		got = append(got, e.Kind+"="+e.Target+"="+string(e.State))
	}
	want := `registry=HKLM\SOFTWARE\A\x=applied registry=HKLM\SOFTWARE\A\y=applied service-start=service DiagTrack=applied schtask=\Microsoft\Windows\T=applied ` +
		`qos-policy=QoS policy CS2=applied futurething=FutureThing=applied appx-remove=appx Microsoft.BingNews=not-reversible`
	if strings.Join(got, " ") != want {
		t.Errorf("entries:\n%s\nwant\n%s", strings.Join(got, " "), want)
	}
	if half := bs[1]; half.Pending() != 1 || half.Entries[2].State != journal.Applied || half.Entries[0].State != journal.Reverted || len(half.Entries) != 7 {
		t.Errorf("a half restored run: %d pending of %d", half.Pending(), len(half.Entries))
	}
	if old := bs[2]; old.Pending() != 0 || old.Command != "Windows engine: CPU" {
		t.Errorf("a restored run: %d pending, %q", old.Pending(), old.Command)
	}
}

func TestRestoreReportsEveryEntry(t *testing.T) {
	tc := testCtx(t)
	writeBackup(t, tc, "backup-20260103-100000.json", fullBackup)
	bs, _, err := Backups(tc.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	tc.Runner.Responses[`ps:"call":"restore"`] = answer("== Restoring", `{"Restored":0,"Left":2,"Skipped":0,"Problems":[],"Open":[{"List":"Services","Text":"service DiagTrack","Why":"Failed"},{"List":"FutureThing","Text":"FutureThing","Why":"Unknown"}]}`)
	rs, err := Restore(tc.Ctx, bs[0])
	if err != nil {
		t.Fatal(err)
	}
	failed := map[string]string{}
	for _, r := range rs {
		if !r.OK {
			failed[r.Target] = r.Error
		}
	}
	if len(rs) != 6 || len(failed) != 2 || failed["service DiagTrack"] != whyOpen["Failed"] || failed["FutureThing"] != whyOpen["Unknown"] {
		t.Errorf("got %d results, failed: %v", len(rs), failed)
	}
	if bs[0].Pending() != 2 {
		t.Errorf("%d pending after the restore, want 2", bs[0].Pending())
	}
	last := tc.Runner.Calls[len(tc.Runner.Calls)-1]
	if !strings.Contains(last, `"file":"backup-20260103-100000.json"`) {
		t.Errorf("request: %s", last)
	}

	bs, _, _ = Backups(tc.Ctx)
	tc.Runner.Responses[`ps:"call":"restore"`] = answer("", `{"Restored":0,"Left":0,"Skipped":1,"Open":[],"Problems":["backup-1: not trusted"]}`)
	rs, err = Restore(tc.Ctx, bs[0])
	if err != nil || rs[0].OK || rs[0].Error != "backup-1: not trusted" || bs[0].Pending() != 6 {
		t.Errorf("a refused backup must stay listed: %+v %v", rs, err)
	}
}

// The engine names what it left in place by its own text. This test compares
// the Go copy of these texts with the source of the engine.
func TestListsMatchTheEngine(t *testing.T) {
	var src strings.Builder
	_ = fs.WalkDir(files.Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".ps1") {
			b, _ := files.Files.ReadFile(p)
			src.Write(b)
		}
		return err
	})
	text := map[string]string{}
	for _, m := range regexp.MustCompile(`(?s)Register-CsChangeType '(\w+)'.*?-Text \{(?: param\(\$Entry\))? ['"](.*?)['"] \}`).FindAllStringSubmatch(src.String(), -1) {
		text[m[1]] = m[2]
	}
	if len(text) != len(lists) {
		t.Errorf("the engine has %d kinds of changes, Go knows %d", len(text), len(lists))
	}
	fields := map[string]any{}
	var vars []string
	for _, f := range []string{"Path", "Name", "Value", "Adapter", "Keyword", "ComponentID", "Plan", "Setting"} {
		fields[f] = "<" + f + ">"
		vars = append(vars, "$($Entry."+f+")", "<"+f+">")
	}
	r := strings.NewReplacer(append(vars, "$Entry", "<entry>")...)
	for _, l := range lists {
		f := l.text
		if f == nil {
			f = l.target
		}
		if got, want := f(rawEntry{fields: fields, value: "<entry>"}), r.Replace(text[l.name]); got != want {
			t.Errorf("%s: Go says %q, the engine %q", l.name, got, want)
		}
	}
}

func TestVerifyMapsTheLiveState(t *testing.T) {
	tc := testCtx(t)
	if s, bad, err := Verify(tc.Ctx, nil); s != nil || bad != nil || err != nil || len(tc.Runner.Calls) != 0 {
		t.Errorf("without open backups the engine must not start: %v", tc.Runner.Calls)
	}
	writeBackup(t, tc, "restored/backup-20260103-100000.json", fullBackup)
	writeBackup(t, tc, "backup-20260103-100000.json", `{"Tool":"Zazzop CS2 Optimizations","Registry":[{"Path":"HKLM:\\SOFTWARE\\A","Name":"y","Existed":false}]}`)
	bs, _, err := Backups(tc.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	tc.Runner.Responses[`ps:"call":"backups"`] = answer("", `{"Backups":[{"File":"backup-20260103-100000.json","Ok":true,"Problem":"","Entries":[{"List":"Registry","Index":0,"Text":"t","Ok":true,"Live":"applied","Detail":""}]},{"File":"backup-20260104-100000.json","Ok":false,"Problem":"x","Entries":[]}]}`)
	s, bad, err := Verify(tc.Ctx, bs)
	if err != nil || len(bad) != 0 || len(s) != 1 || s[0].Seq != 2 || s[0].Live != LiveChanged || !s[0].OK {
		t.Errorf("got %+v %v %v", s, bad, err)
	}
}
