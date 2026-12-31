package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

const stateBefore = `{"ToolVersion":"1.0.0","Created":"2026-12-31 10:00:00","Windows":"26200.1",
 "Sections":{"Services":{"A":"Manual","B":"Automatic","C":"Manual"},"Startup":{},"Features":null},"Missing":{"Features":"needs administrator rights"}}`
const stateAfter = `{"ToolVersion":"1.0.0","Created":"2026-12-31 11:00:00","Windows":"26200.2",
 "Sections":{"Services":{"A":"Disabled","B":"Automatic","D":"Manual"},"Startup":{"App":"on"},"Features":{"X":"Enabled"}},"Missing":{}}`

func TestSnapshotSaveListCompare(t *testing.T) {
	tc := testCtx(t)
	tc.Runner.Responses[`ps:"call":"state"`] = answer("", stateBefore)
	if code := run(tc, "windows snapshot --name before"); code != 0 {
		t.Fatal(tc.Stderr)
	}
	if !strings.Contains(tc.Stdout.String()+tc.Stderr.String(), "needs administrator rights") {
		t.Error("a section that could not be read must be named with its reason")
	}
	if code := run(tc, "windows snapshot --name before"); code == 0 {
		t.Error("a snapshot was overwritten")
	}

	tc.Runner.Responses[`ps:"call":"state"`] = answer("", stateAfter)
	tc.Stdout.Reset()
	if code := run(tc, "windows snapshot compare before --json"); code != 0 {
		t.Fatal(tc.Stderr)
	}
	var r SnapshotComparison
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	want := []Difference{{"Services", "A", "Manual", "Disabled"}, {"Services", "C", "Manual", "not there"}, {"Services", "D", "not there", "Manual"}, {"Startup", "App", "not there", "on"}}
	if len(r.Differences) != len(want) {
		t.Fatalf("got %v", r.Differences)
	}
	for i, w := range want {
		if r.Differences[i] != w {
			t.Errorf("got %v, want %v", r.Differences[i], w)
		}
	}
	notes := strings.Join(r.Notes, "\n")
	if !strings.Contains(notes, "Features is not compared") || !strings.Contains(notes, "26200.1 -> 26200.2") {
		t.Errorf("notes: %s", notes)
	}

	if code := run(tc, "windows snapshot --name after"); code != 0 {
		t.Fatal(tc.Stderr)
	}
	tc.Stdout.Reset()
	if code := run(tc, "windows snapshot list"); code != 0 || strings.Index(tc.Stdout.String(), "before") > strings.Index(tc.Stdout.String(), "after") {
		t.Errorf("exit code %d: %s", code, tc.Stdout)
	}
	calls := len(tc.Runner.Calls)
	if code := run(tc, "windows snapshot compare before after"); code != 0 || len(tc.Runner.Calls) != calls {
		t.Error("comparing two files must not start the engine")
	}
}

func TestSnapshotRefusesOtherNamesAndFiles(t *testing.T) {
	tc := testCtx(t)
	for _, line := range []string{`windows snapshot --name ..\evil`, `windows snapshot compare ..\evil`, "windows snapshot compare", "windows snapshot compare a b c"} {
		if code := run(tc, line); code != cli.ExitUsage {
			t.Errorf("%s: exit code %d, want %d", line, code, cli.ExitUsage)
		}
	}
	if code := run(tc, "windows snapshot compare missing"); code == 0 {
		t.Error("a missing snapshot was compared")
	}
	dir := filepath.Join(tc.Paths.Data, "snapshots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "foreign.json"), []byte(`{"a":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run(tc, "windows snapshot compare foreign"); code == 0 {
		t.Error("a file that is no snapshot was compared")
	}
}
