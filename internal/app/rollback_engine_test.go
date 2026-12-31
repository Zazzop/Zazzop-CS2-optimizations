package app

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/engine"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// engineRunner plays the Windows engine: it answers restore and backups calls.
// Everything else is a program a test must not start.
type engineRunner struct {
	t       *testing.T
	fail    string // the backup file that cannot be restored
	restore func(file string)
}

func (r engineRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	if name == "icacls.exe" {
		return nil, nil
	}
	b, err := base64.StdEncoding.DecodeString(args[len(args)-1])
	if name != "powershell.exe" || err != nil {
		r.t.Fatalf("a test started %s %v", name, args)
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	var req engine.Request
	if err := json.Unmarshal([]byte(string(utf16.Decode(u))), &req); err != nil {
		r.t.Fatal(err)
	}
	result := `{"ok":true,"result":{"Backups":[{"File":"backup-20260102-100000.json","Ok":true,"Problem":"","Entries":[{"List":"Registry","Index":0,"Text":"","Ok":true,"Live":"applied","Detail":""}]}]}}`
	if req.Call == "restore" {
		result = `{"ok":true,"result":{"Restored":1,"Left":0,"Skipped":0,"Open":[],"Problems":[]}}`
		if req.File == r.fail {
			result = `{"ok":false,"error":"Administrator rights are required."}`
		} else {
			r.restore(req.File)
		}
	}
	return []byte("cs2opt-answer:" + req.ID + ":" + base64.StdEncoding.EncodeToString([]byte(result))), nil
}

const mixedKey = `SOFTWARE\Policies\Microsoft\Dsh`

// mixedHistory: the engine changed a value on 1 and 3 January, cs2opt on the
// 2nd. The original value is 1; then 10, 20, 30.
func mixedHistory(t *testing.T) (*cli.App, func(args ...string) *cli.TestCtx, *[]string, *engineRunner) {
	t.Helper()
	t.Setenv("LOCALAPPDATA", t.TempDir())
	journal.AllowRegistry("HKLM", mixedKey)
	dir := t.TempDir()
	a := cli.NewApp()
	a.Add(rollbackCommands()...)
	first := jsonCtx(t, dir)
	reg := first.FReg
	order := &[]string{}
	run := &engineRunner{t: t}
	write := func(stamp string, before int) {
		p := filepath.Join(engine.BackupDir(first.Ctx), "backup-"+stamp+".json")
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		v := map[string]any{"Tool": "Zazzop CS2 Optimizations", "Profile": "SafeCompetitive", "AppxRemoved": []string{"Microsoft.BingNews"},
			"Registry": []any{map[string]any{"Path": `HKLM:\` + mixedKey, "Name": "AllowNewsAndInterests", "Existed": true, "Kind": "DWord", "Value": before}}}
		b, _ := json.Marshal(v)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("20260101-100000", 1)
	write("20260103-100000", 20)
	run.restore = func(file string) {
		*order = append(*order, file)
		_ = reg.Set("HKLM", mixedKey, "AllowNewsAndInterests", core.Dword(map[string]uint32{"backup-20260101-100000.json": 1, "backup-20260103-100000.json": 20}[file]))
		p := filepath.Join(engine.BackupDir(first.Ctx), file)
		if err := os.MkdirAll(filepath.Join(filepath.Dir(p), "restored"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(p, filepath.Join(filepath.Dir(p), "restored", file)); err != nil {
			t.Fatal(err)
		}
	}
	_ = reg.Set("HKLM", mixedKey, "AllowNewsAndInterests", core.Dword(10))
	st, err := first.Journal()
	if err != nil {
		t.Fatal(err)
	}
	ss := st.Begin("windows tweaks --apply")
	ss.Created = time.Date(2026, 1, 2, 10, 0, 0, 0, time.Local)
	if _, err := journal.SetRegistry(first.Ctx, ss, reg, "HKLM", mixedKey, "AllowNewsAndInterests", core.Dword(20)); err != nil {
		t.Fatal(err)
	}
	_ = reg.Set("HKLM", mixedKey, "AllowNewsAndInterests", core.Dword(30))
	return a, func(args ...string) *cli.TestCtx {
		tc := jsonCtx(t, dir)
		tc.Reg, tc.FReg, tc.Run = reg, reg, run
		if args[0] == "preview" {
			tc.Opts.Apply = false
			args = args[1:]
		}
		if code := a.Execute(tc.Ctx, args); code != cli.ExitOK {
			tc.Stderr.WriteString("\nexit " + string(rune('0'+code)))
		}
		return tc
	}, order, run
}

func value(t *testing.T, tc *cli.TestCtx) uint64 {
	t.Helper()
	v, err := tc.FReg.Get("HKLM", mixedKey, "AllowNewsAndInterests")
	if err != nil {
		t.Fatal(err)
	}
	return v.Num
}

func TestRollbackListHoldsBothSources(t *testing.T) {
	_, run, _, _ := mixedHistory(t)
	var views []sessionView
	tc := run("rollback", "list", "--detail")
	if err := json.Unmarshal(tc.Stdout.Bytes(), &views); err != nil {
		t.Fatalf("%v: %s", err, tc.Stderr)
	}
	var got []string
	for _, v := range views {
		got = append(got, v.Source)
		if v.Pending != 1 {
			t.Errorf("%s: %d pending", v.ID, v.Pending)
		}
	}
	if !slices.Equal(got, []string{"engine", "cs2opt", "engine"}) || views[0].ID != "engine-20260103-100000" || len(views[0].Entries) != 2 {
		t.Errorf("newest first, both sources: %s", tc.Stdout)
	}
}

func TestRollbackAllUndoesBothSourcesNewestFirst(t *testing.T) {
	_, run, order, _ := mixedHistory(t)
	tc := run("rollback", "--all")
	if v := value(t, tc); v != 1 {
		t.Errorf("the original value 1 must be back, it is %d: %s", v, tc.Stderr)
	}
	if !slices.Equal(*order, []string{"backup-20260103-100000.json", "backup-20260101-100000.json"}) {
		t.Errorf("order: %v", *order)
	}
	var rs []sessionResult
	if err := json.Unmarshal(tc.Stdout.Bytes(), &rs); err != nil || len(rs) != 3 || rs[1].Source != sourceGo || !rs[1].OK || rs[0].Session != "engine-20260103-100000" {
		t.Errorf("results: %s (%v)", tc.Stdout, err)
	}
	tc = run("rollback", "--last")
	if strings.TrimSpace(tc.Stdout.String()) == "" || len(*order) != 2 {
		t.Errorf("nothing is left to undo: %s %v", tc.Stdout, *order)
	}
}

func TestRollbackLastTakesOneSessionOfEitherSource(t *testing.T) {
	_, run, order, _ := mixedHistory(t)
	for i, want := range []uint64{20, 10, 1} {
		if tc := run("rollback", "--last"); value(t, tc) != want {
			t.Errorf("step %d: value %d, want %d (%s)", i+1, value(t, tc), want, tc.Stderr)
		}
	}
	if len(*order) != 2 {
		t.Errorf("engine runs undone: %v", *order)
	}
}

func TestRollbackStopsWhenANewerEngineRunCannotBeUndone(t *testing.T) {
	_, run, order, r := mixedHistory(t)
	r.fail = "backup-20260103-100000.json"
	tc := run("rollback", "--all")
	if v := value(t, tc); v != 30 || len(*order) != 0 || !strings.Contains(tc.Stderr.String(), "Administrator rights are required") || !strings.Contains(tc.Stderr.String(), "exit 1") {
		t.Errorf("value %d, order %v: %s", v, *order, tc.Stderr)
	}
}

func TestRollbackWarnsAboutANewerSessionOfTheOtherSource(t *testing.T) {
	_, run, _, _ := mixedHistory(t)
	tc := run("rollback", "engine-20260101-100000", "--entry", "1")
	if !strings.Contains(tc.Stderr.String(), "undone as a whole") || !strings.Contains(tc.Stderr.String(), "exit 2") {
		t.Errorf("single entries of an engine run: %s", tc.Stderr)
	}
	tc = run("preview", "rollback", "engine-20260101-100000")
	for _, want := range []string{"changed again by session engine-20260103-100000", "do not come back"} {
		if !strings.Contains(tc.Stderr.String()+tc.Stdout.String(), want) {
			t.Errorf("the plan must say %q: %s", want, tc.Stderr)
		}
	}
}

func TestRollbackVerifyCoversTheEngine(t *testing.T) {
	_, run, _, _ := mixedHistory(t)
	tc := run("rollback", "verify")
	var r VerifyReport
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatalf("%v: %s", err, tc.Stderr)
	}
	if r.Sessions != 3 || r.Failed != 0 || len(r.Entries) != 1 || r.Entries[0].Live != journal.DriftUnknown || !strings.Contains(r.Entries[0].Detail, "engine-20260103") {
		t.Errorf("an older change says nothing about the live value: %+v", r)
	}
}

func TestChangeKeysMatchAcrossSources(t *testing.T) {
	nic := func(kind, target, before string) string {
		return changeKey(&journal.Entry{Kind: kind, Target: target, Before: json.RawMessage(before)})
	}
	if a, b := nic("netx-nic", "Realtek PCIe *EEE", `{"guid":"{AB-1}","desc":"Realtek","keyword":"*EEE","value":"1"}`), nic("netx-nic", "Ethernet: *EEE", `{"Adapter":"Ethernet","Guid":"{ab-1}","Keyword":"*EEE","Value":"1"}`); a != b {
		t.Errorf("one adapter, two names: %q and %q", a, b)
	}
	if a, b := nic("registry", `HKLM\A\b`, `null`), nic("registry", `hklm\a\B`, `{}`); a != b {
		t.Errorf("%q and %q", a, b)
	}
}
