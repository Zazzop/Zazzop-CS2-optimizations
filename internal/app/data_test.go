package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/store"
)

func put(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBackupRestoreRoundTrip(t *testing.T) {
	a := Build()
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	tc.Remember(store.KindNetwork, "monitor", map[string]int{"n": 1})
	data := tc.Paths.Data
	put(t, filepath.Join(data, "benchmarks", "20260101-000000", "summary.json"), "original")
	put(t, filepath.Join(data, "config.json"), "{}")
	put(t, filepath.Join(data, "logs", "x.log"), "not part of a backup")
	zipf := filepath.Join(t.TempDir(), "b.zip")
	if code := a.Execute(tc.Ctx, []string{"data", "backup", "--to", zipf}); code != 0 {
		t.Fatalf("backup: %s", tc.Stderr)
	}
	b, _ := os.ReadFile(zipf)
	_, files, err := readBackup(b)
	if err != nil || len(files) != 5 { // meta, network, release, summary, config
		t.Fatalf("backup content %d %v", len(files), err)
	}
	put(t, filepath.Join(data, "benchmarks", "20260101-000000", "summary.json"), "changed")

	// Without --apply nothing is replaced.
	if code := a.Execute(tc.Ctx, []string{"data", "restore", zipf}); code != 0 {
		t.Fatal(tc.Stderr)
	}
	sum := filepath.Join(data, "benchmarks", "20260101-000000", "summary.json")
	if s, _ := os.ReadFile(sum); string(s) != "changed" {
		t.Fatal("restore preview replaced data")
	}
	tc.Opts = cli.Options{Apply: true, Yes: true}
	if code := a.Execute(tc.Ctx, []string{"data", "restore", zipf}); code != 0 {
		t.Fatalf("restore: %s", tc.Stderr)
	}
	if s, _ := os.ReadFile(sum); string(s) != "original" {
		t.Errorf("restored %q", s)
	}
	kept, _ := filepath.Glob(filepath.Join(data, "replaced-*", "benchmarks", "*", "summary.json"))
	if len(kept) != 1 {
		t.Error("replaced data was not kept")
	}
	if left, _ := filepath.Glob(filepath.Join(data, ".restore-*")); len(left) != 0 {
		t.Error("staging folder left behind")
	}
	if _, err := os.Stat(filepath.Join(data, "logs", "x.log")); err != nil {
		t.Error("restore touched the logs")
	}
}

func TestRestoreRejectsBadArchives(t *testing.T) {
	build := func(files map[string]string, sums map[string]string) []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		m := manifest{Format: manifestFormat, Schema: store.SchemaVersion, Files: map[string]string{}}
		for n, s := range files {
			w, _ := zw.Create(n)
			_, _ = w.Write([]byte(s))
			m.Files[n] = hash([]byte(s))
		}
		for n, s := range sums {
			m.Files[n] = s
		}
		w, _ := zw.Create(manifestName)
		_ = json.NewEncoder(w).Encode(m)
		_ = zw.Close()
		return buf.Bytes()
	}
	if _, _, err := readBackup(build(map[string]string{"history/meta.json": "x"}, nil)); err != nil {
		t.Fatalf("good archive rejected: %v", err)
	}
	for _, n := range []string{"../evil", "history/../../evil", `history\..\evil`, "C:/evil", "/evil", "tools/PresentMon.exe", "history/a:stream", "benchmarks/NUL"} {
		if _, _, err := readBackup(build(map[string]string{n: "x"}, nil)); err == nil {
			t.Errorf("path %q accepted", n)
		}
	}
	if _, _, err := readBackup(build(map[string]string{"config.json": "x"}, map[string]string{"config.json": "00"})); err == nil {
		t.Error("wrong hash accepted")
	}
	if _, _, err := readBackup([]byte("not a zip")); err == nil {
		t.Error("garbage accepted")
	}
}

func TestDataRepairNeedsApply(t *testing.T) {
	a := Build()
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	tc.Remember(store.KindNetwork, "x", 1)
	f := filepath.Join(tc.Paths.Data, "history", "network.jsonl")
	b, _ := os.ReadFile(f)
	_ = os.WriteFile(f, append(b, "garbage\n"...), 0o644)
	if code := a.Execute(tc.Ctx, []string{"data", "check"}); code != cli.ExitError {
		t.Error("damage not reported")
	}
	_ = a.Execute(tc.Ctx, []string{"data", "repair"})
	if b, _ := os.ReadFile(f); !strings.Contains(string(b), "garbage") {
		t.Error("repair preview changed the file")
	}
	tc.Opts = cli.Options{Apply: true, Yes: true}
	if code := a.Execute(tc.Ctx, []string{"data", "repair"}); code != 0 {
		t.Error(tc.Stderr)
	}
	if code := a.Execute(tc.Ctx, []string{"data", "check"}); code != 0 {
		t.Error("still damaged after repair")
	}
}

func TestDoctor(t *testing.T) {
	a := Build()
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	tc.SetJSON(true)
	put(t, filepath.Join(tc.Paths.Data, "config.json"), `{"benchmarkSeconds": 60, "typo": 1}`)
	put(t, filepath.Join(tc.Paths.Data, "benchmarks", "active.json"), `{"id":"x","pid":1,"exe":"C:\\x\\no-such-recorder.exe"}`)
	// The fake runner has no PowerShell: that is a failure doctor must report.
	if code := a.Execute(tc.Ctx, []string{"doctor"}); code != cli.ExitError {
		t.Errorf("exit %d", code)
	}
	var r DoctorReport
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, d := range r.Checks {
		got[d.Check] = d.Status
	}
	for k, want := range map[string]string{"data folder": stOK, "config.json": stWarn, "history": stOK, "rollback backups": stOK,
		"Windows PowerShell": stFail, "manual benchmark": stWarn, "PresentMon": stNote} {
		if got[k] != want {
			t.Errorf("%s = %q, want %q", k, got[k], want)
		}
	}
}

func TestRollbackArguments(t *testing.T) {
	a := Build()
	for _, argv := range [][]string{{"rollback", "--entry", "1"}, {"rollback", "--all", "--last"}, {"rollback", "--last", "--entry", "x"},
		{"rollback", "20260101-000000-abcdef"}, {"rollback", "export"}} {
		tc := cli.NewTestCtx(t.TempDir(), "", false)
		if code := a.Execute(tc.Ctx, argv); code != cli.ExitUsage {
			t.Errorf("%v: exit %d %s", argv, code, tc.Stderr)
		}
	}
}
