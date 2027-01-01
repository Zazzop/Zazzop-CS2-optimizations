package win

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// streamRunner delivers output in fixed-size chunks and can simulate Ctrl+C
// in the middle the way core.ExecRunner reports it: ExecError, exit code 1.
type streamRunner struct {
	*core.FakeRunner
	out    []byte
	chunk  int
	err    error
	during func() // called after the first chunk
	ctxErr error  // ctx.Err() seen by the program at its end
	ran    int
}

func (s *streamRunner) RunStream(ctx context.Context, w io.Writer, name string, args ...string) ([]byte, error) {
	s.ran++
	for i := 0; i < len(s.out); i += s.chunk {
		_, _ = w.Write(s.out[i:min(i+s.chunk, len(s.out))])
		if i == 0 && s.during != nil {
			s.during()
		}
		if ctx.Err() != nil {
			s.ctxErr = ctx.Err()
			return s.out[:i], &core.ExecError{Cmd: name, ExitCode: 1, Err: errors.New("exit status 1")}
		}
	}
	s.ctxErr = ctx.Err()
	return s.out, s.err
}

func utf16le(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}

func TestLineStreamEveryChunkSize(t *testing.T) {
	text := "\r\nSistem taraması başlatılıyor.\r\n\r\nDoğrulama %5 tamamlandı.\rDoğrulama %100 tamamlandı.\r\nson satır 😀"
	want := "Sistem taraması başlatılıyor.|Doğrulama %5 tamamlandı.|Doğrulama %100 tamamlandı.|son satır 😀"
	for name, data := range map[string][]byte{
		"utf16": utf16le(text), "utf16-bom": append([]byte{0xFF, 0xFE}, utf16le(text)...), "utf8": []byte(text),
	} {
		for n := 1; n <= len(data); n++ {
			var lines []string
			ls := &lineStream{Line: func(l string) { lines = append(lines, l) }}
			for i := 0; i < len(data); i += n {
				_, _ = ls.Write(data[i:min(i+n, len(data))])
			}
			ls.Flush()
			if got := strings.Join(lines, "|"); got != want {
				t.Fatalf("%s chunk %d: %q", name, n, got)
			}
		}
	}
}

func TestLastPercentSignFirst(t *testing.T) {
	for in, want := range map[string]float64{"Doğrulama %37 tamamlandı.": 37, "[=====  20,0%  ]": 20, "Verification 5% complete.": 5, "%100": 100} {
		if p, ok := LastPercent(in); !ok || p != want {
			t.Errorf("%q = %v %v", in, p, ok)
		}
	}
	if _, ok := LastPercent("error 0x800f081f at step 12"); ok {
		t.Error("a plain number is not a percentage")
	}
}

func TestRepairProgressAndRunLog(t *testing.T) {
	tc := newCtx(t, true)
	sr := &streamRunner{FakeRunner: tc.Runner, chunk: 7, out: []byte("\r\nImage Version: 10.0\r\n\r[==   10,0%   ]\r[==   10,0%   ]\r[====100,0%====]\r\n")}
	tc.Run = sr
	tc.SetJSON(true)
	if err := runRepair(tc.Ctx, []string{"--dism-restore"}); err != nil {
		t.Fatal(err)
	}
	logs, _ := filepath.Glob(filepath.Join(tc.Paths.Data, "logs", "dism-restorehealth-*.log"))
	if len(logs) != 1 {
		t.Fatalf("run logs = %v", logs)
	}
	b, _ := os.ReadFile(logs[0])
	if strings.Count(string(b), "10,0%") != 1 || !strings.Contains(string(b), "100,0%") || !strings.Contains(string(b), "exit code 0") {
		t.Fatalf("log = %s", b)
	}
	if !strings.Contains(tc.Stderr.String(), "100.0%") {
		t.Errorf("no progress shown: %s", tc.Stderr.String())
	}
	if !strings.Contains(tc.Stdout.String(), `"status": "ok"`) || !strings.Contains(tc.Stdout.String(), "repair --sfc --apply") {
		t.Errorf("result = %s", tc.Stdout.String())
	}
}

// Before 1.1 a stopped repair was reported as "failed (exit code 1)" and
// journaled as applied.
func TestRepairCancelled(t *testing.T) {
	tc := newCtx(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	tc.Context = ctx
	tc.Run = &streamRunner{FakeRunner: tc.Runner, chunk: 4, out: []byte("[==   10.0%   ]\r[==  20.0%  ]"), during: cancel}
	err := runRepair(tc.Ctx, []string{"--dism-restore"})
	if err == nil || !strings.Contains(err.Error(), "stopped before the repair finished") || errors.Is(err, cli.ErrCancelled) {
		t.Fatalf("err = %v (must not claim that nothing was changed)", err)
	}
	if !strings.Contains(tc.Stderr.String(), "--dism-check") {
		t.Error("no recovery advice")
	}
	st, _ := tc.Journal()
	ss, _ := st.Sessions()
	if len(ss) != 1 || ss[0].Entries[0].State != journal.Failed {
		t.Fatalf("a stopped repair must be journaled as failed: %+v", ss[0].Entries[0])
	}
	res := ss[0].Rollback(context.Background())
	if len(res) != 1 || res[0].OK {
		t.Fatalf("rollback claims to have undone a repair: %+v", res)
	}

	// A read-only check that is stopped is a plain cancellation.
	tc2 := newCtx(t, false)
	tc2.Elevated = true
	ctx2, cancel2 := context.WithCancel(context.Background())
	tc2.Context = ctx2
	tc2.Run = &streamRunner{FakeRunner: tc2.Runner, chunk: 4, out: []byte("[==   10.0%   ]"), during: cancel2}
	if err := runRepair(tc2.Ctx, []string{"--dism-scan"}); !errors.Is(err, cli.ErrCancelled) {
		t.Fatalf("read-only check: %v", err)
	}
}

func TestUninterruptibleStepFinishes(t *testing.T) {
	tc := newCtx(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	tc.Context = ctx
	sr := &streamRunner{FakeRunner: tc.Runner, chunk: 2, out: []byte("working\r\n"), during: cancel}
	tc.Run = sr
	r, err := runLong(tc.Ctx, longStep{Name: "x", Exe: "x.exe", Uninterruptible: true})
	if err != nil || r.Cancelled || sr.ctxErr != nil || string(r.Out) != "working\r\n" {
		t.Fatalf("%+v %v ctx=%v", r, err, sr.ctxErr)
	}
}

func TestRepairMissingToolIsNotAFailedRepair(t *testing.T) {
	tc := newCtx(t, true) // no response registered: ErrNotFound
	if err := runRepair(tc.Ctx, []string{"--sfc"}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	st, _ := tc.Journal()
	ss, _ := st.Sessions()
	if ss[0].Entries[0].State != journal.Reverted {
		t.Fatalf("a program that never started changed nothing: %s", ss[0].Entries[0].State)
	}
}

func TestDISMNextForKeyCodes(t *testing.T) {
	for code, want := range map[uint32]string{0x800F081F: "install.wim", 0x800F0806: "restart", 0x80070BC9: "restart", 0x800F0906: "internet", 3010: "--sfc", 112: "cleanup", 0xDEADBEEF: "dism.log"} {
		if got := strings.Join(DISMNext(int(int32(code))), " "); !strings.Contains(got, want) {
			t.Errorf("0x%X: %q lacks %q", code, got, want)
		}
	}
	if len(DISMNext(0)) != 0 {
		t.Error("success needs no recovery advice")
	}
}

func cbsLine(at time.Time, msg string) string {
	return at.Format("2006-01-02 15:04:05") + ", Info                  CSI    00000001 [SR] " + msg + "\r\n"
}

func TestSFCVerdictAcrossRotatedLog(t *testing.T) {
	dir := t.TempDir()
	old := servicingLogDir
	servicingLogDir = func() string { return dir }
	defer func() { servicingLogDir = old }()
	run := func(exit error, files map[string]string) RepairResult {
		for _, f := range []string{"CBS.log", "CbsPersist_20261217180903.log"} {
			_ = os.Remove(filepath.Join(dir, f))
		}
		tc := newCtx(t, true)
		sr := &streamRunner{FakeRunner: tc.Runner, chunk: 8, out: utf16le("\r\nDoğrulama %100 tamamlandı.\r\n"), err: exit}
		sr.during = func() {
			for f, text := range files {
				if err := os.WriteFile(filepath.Join(dir, f), []byte(text), 0o644); err != nil {
					t.Error(err)
				}
			}
		}
		tc.Run = sr
		res, err := execRepair(tc.Ctx, repairSteps["sfc"])
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	now := time.Now().Add(time.Second)
	yesterday := now.Add(-24 * time.Hour)
	// The finding is in the part that was rotated away during the run.
	r := run(nil, map[string]string{
		"CbsPersist_20261217180903.log": cbsLine(yesterday, "Repairing corrupted file old") + cbsLine(now, "Cannot repair member file [l:12]'x.dll'"),
		"CBS.log":                       cbsLine(now, "Verify complete"),
	})
	if r.Status != "failed" || r.CBS.CannotRepair != 1 || r.CBS.Repaired != 0 || r.Progress != 100 {
		t.Fatalf("rotated: %+v %+v", r, r.CBS)
	}
	if r = run(nil, map[string]string{"CBS.log": cbsLine(now, "Verify complete")}); r.Status != "ok" {
		t.Fatalf("clean: %+v", r)
	}
	// "There is a system repair pending": exit code 1 and nothing logged.
	r = run(&core.ExecError{ExitCode: 1}, map[string]string{"CBS.log": cbsLine(yesterday, "Verify complete")})
	if r.Status != "failed" || !strings.Contains(strings.Join(r.Next, " "), "restart") {
		t.Fatalf("did not run: %+v", r)
	}
	if r = run(nil, nil); r.Status != "unverified" {
		t.Fatalf("no log: %+v", r)
	}
}

func TestReadCBSLongLines(t *testing.T) {
	text := strings.Repeat("x", 2<<20) + "\n" + cbsLine(time.Now(), "Verify complete")
	if s := ParseCBS(text, time.Time{}); !s.VerifyDone {
		t.Fatal("a line longer than the buffer ended the parser early")
	}
}

// ------------------------------------------------------------------ cleanup

func TestUnsafeRoot(t *testing.T) {
	t.Setenv("USERPROFILE", `C:\Users\ali`)
	t.Setenv("LOCALAPPDATA", `C:\Users\ali\AppData\Local`)
	t.Setenv("SystemRoot", `C:\Windows`)
	for p, ok := range map[string]bool{
		`C:\Users\ali\AppData\Local\Temp`:   true,
		`C:\Users\ali\AppData\Local\Temp\2`: true,
		`C:\Windows\Temp`:                   true,
		`D:\Temp`:                           true,
		`D:\`:                               false,
		`D:`:                                false,
		`C:\Windows`:                        false,
		`C:\Users`:                          false,
		`C:\Users\ali\AppData\Local`:        false,
		`C:\Users\ali\Documents`:            false,
		`D:\Projects`:                       false,
		`\\server\share\Temp`:               false,
		`Temp`:                              false,
		`C:\Users\ali\Documents\templates\myfile`: false,
	} {
		if why := unsafeRoot(p, true); (why == "") != ok {
			t.Errorf("%s: %q", p, why)
		}
	}
	if why := unsafeRoot(`C:\Users\ali\AppData\Local\D3DSCache`, false); why != "" {
		t.Error(why)
	}
}

func TestSweepRefusesTempPointingAtDocuments(t *testing.T) {
	// t.TempDir() itself lives below a Temp folder, so the profile guard is
	// what must catch this: the "profile" contains TEMP exactly.
	profile := t.TempDir()
	t.Setenv("USERPROFILE", profile)
	p := filepath.Join(profile, "thesis.docx")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-90 * 24 * time.Hour)
	_ = os.Chtimes(p, old, old)
	st := CleanStat{ID: "temp"}
	Sweep(profile, "", 24*time.Hour, time.Now(), true, &st)
	if _, err := os.Stat(p); err != nil {
		t.Fatal("a file in the user profile was deleted")
	}
	if !strings.Contains(st.Note, "USERPROFILE") || st.Files != 0 {
		t.Fatalf("stat = %+v", st)
	}
}

// The race an elevated cleaner must survive: a folder is swapped for a
// junction after it was checked. os.Root must refuse to delete through it.
func TestRootDeleteDoesNotFollowSwappedJunction(t *testing.T) {
	base := t.TempDir()
	root, outside := filepath.Join(base, "root"), filepath.Join(base, "outside")
	_ = os.MkdirAll(root, 0o755)
	_ = os.MkdirAll(outside, 0o755)
	victim := filepath.Join(outside, "precious.txt")
	_ = os.WriteFile(victim, []byte("x"), 0o644)
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "sub"), outside).CombinedOutput(); err != nil {
		t.Skipf("cannot create junction: %v %s", err, out)
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Remove(`sub\precious.txt`); err == nil {
		t.Error("Remove went through the junction")
	}
	if d, err := r.Open("sub"); err == nil {
		if _, err := d.ReadDir(-1); err == nil {
			t.Error("ReadDir went through the junction")
		}
		d.Close()
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatal("file outside the root deleted")
	}
	if sameTail(`C:\Windows\System32`, `C:\Users\a\AppData\Local\Temp`) || !sameTail(`c:\x\LOCAL\temp`, `C:\Y\Local\Temp`) {
		t.Error("sameTail")
	}
}

func TestCleanupCancelledKeepsHonestCounts(t *testing.T) {
	tc := newCtx(t, true)
	tmp := t.TempDir()
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	old := time.Now().Add(-48 * time.Hour)
	for i := range 3 {
		p := filepath.Join(tmp, fmt.Sprint("f", i))
		_ = os.WriteFile(p, []byte("1234"), 0o644)
		_ = os.Chtimes(p, old, old)
	}
	ctx, cancel := context.WithCancel(context.Background())
	tc.Context = ctx
	// Ctrl+C while DISM runs: the temp category after it must not start.
	tc.Run = &streamRunner{FakeRunner: tc.Runner, chunk: 4, out: []byte("[==  20.0%  ]"), during: cancel}
	err := runCleanup(tc.Ctx, []string{"--categories", "wucleanup,temp"})
	if err == nil || !strings.Contains(err.Error(), "stopped by the user") {
		t.Fatalf("err = %v", err)
	}
	if n, _ := os.ReadDir(tmp); len(n) != 3 {
		t.Fatalf("%d files left, want 3", len(n))
	}
	st := CleanStat{ID: "temp"}
	sweep(ctx, tmp, "", 0, time.Now(), true, &st)
	if st.Files != 0 {
		t.Fatal("sweep ran with a cancelled context")
	}
}

func TestSanitizeDescKeepsRunesWhole(t *testing.T) {
	d := sanitizeDesc(strings.Repeat("ş", 300))
	if len([]rune(d)) != 200 || strings.ContainsRune(d, '\uFFFD') {
		t.Fatalf("cut inside a character: %d runes", len([]rune(d)))
	}
	if d := sanitizeDesc("a'; Remove-Item C:\\ -Recurse; '‘’‚‛`\n\x00b"); strings.ContainsAny(d, "'`\n\x00‘’‚‛") {
		t.Fatalf("unsafe characters left: %q", d)
	}
}
