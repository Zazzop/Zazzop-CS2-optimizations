package journal

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

func set(t *testing.T, ss *Session, reg core.Registry, name string, v uint32) {
	t.Helper()
	if _, err := SetRegistry(context.Background(), ss, reg, "HKCU", testPath, name, core.Dword(v)); err != nil {
		t.Fatal(err)
	}
}

func TestPartialRollback(t *testing.T) {
	st, reg := newStore(t)
	ctx := context.Background()
	ss := st.Begin("x")
	set(t, ss, reg, "A", 1)
	mark := ss.Mark()
	set(t, ss, reg, "B", 2)
	set(t, ss, reg, "C", 3)
	if r := ss.RollbackSince(ctx, mark); len(r) != 2 || r[0].Seq != 3 {
		t.Fatalf("since mark: %+v", r)
	}
	if v, _ := reg.Get("HKCU", testPath, "A"); v.Num != 1 {
		t.Error("change before the mark was reverted")
	}
	set(t, ss, reg, "D", 4)
	loaded, _ := st.Load(ss.ID)
	if r := loaded.RollbackEntries(ctx, 1); len(r) != 1 || !r[0].OK {
		t.Fatalf("single entry: %+v", r)
	}
	if v, _ := reg.Get("HKCU", testPath, "D"); v.Num != 4 || loaded.Pending() != 1 {
		t.Error("unselected entry touched")
	}
}

func TestInspectDrift(t *testing.T) {
	st, reg := newStore(t)
	ctx := context.Background()
	_ = reg.Set("HKCU", testPath, "V", core.Dword(1))
	ss := st.Begin("x")
	set(t, ss, reg, "V", 2)
	e := ss.Entries[0]
	check := func(want Drift) {
		t.Helper()
		if got := ss.Inspect(ctx, e); got != want {
			t.Errorf("drift %s, want %s", got, want)
		}
	}
	check(DriftNone)
	_ = reg.Set("HKCU", testPath, "V", core.Dword(9))
	check(DriftChanged)
	_ = reg.Set("HKCU", testPath, "V", core.Dword(1))
	check(DriftRestored)
	// Absent before, absent now: original state.
	ss2 := st.Begin("y")
	set(t, ss2, reg, "New", 5)
	_ = reg.Delete("HKCU", testPath, "New")
	if got := ss2.Inspect(ctx, ss2.Entries[0]); got != DriftRestored {
		t.Errorf("absent value: %s", got)
	}
}

func TestRollbackKeepsNewerFileContent(t *testing.T) {
	dir := t.TempDir()
	AllowFile(func(p string) bool { return strings.HasPrefix(p, dir) })
	st, _ := newStore(t)
	ctx := context.Background()
	p := filepath.Join(dir, "cs2_video.txt")
	_ = os.WriteFile(p, []byte("original"), 0o644)
	ss := st.Begin("f")
	if err := WriteFile(ctx, ss, p, []byte("by cs2opt")); err != nil {
		t.Fatal(err)
	}
	if d := ss.Inspect(ctx, ss.Entries[0]); d != DriftNone {
		t.Errorf("drift right after apply: %s", d)
	}
	_ = os.WriteFile(p, []byte("edited in game"), 0o644)
	if d := ss.Inspect(ctx, ss.Entries[0]); d != DriftChanged {
		t.Errorf("drift after edit: %s", d)
	}
	if r := ss.Rollback(ctx); !r[0].OK {
		t.Fatalf("%+v", r)
	}
	if b, _ := os.ReadFile(p); string(b) != "original" {
		t.Errorf("restored %q", b)
	}
	blobs, _ := ss.BlobDir()
	kept, _ := filepath.Glob(filepath.Join(blobs, "before-rollback-*"))
	if len(kept) != 1 {
		t.Fatalf("newer content lost: %v", kept)
	}
	if b, _ := os.ReadFile(kept[0]); string(b) != "edited in game" {
		t.Errorf("kept copy %q", b)
	}
}

func TestVerifyFindsDamagedBackup(t *testing.T) {
	dir := t.TempDir()
	AllowFile(func(p string) bool { return strings.HasPrefix(p, dir) })
	st, reg := newStore(t)
	p := filepath.Join(dir, "a.cfg")
	_ = os.WriteFile(p, []byte("x"), 0o644)
	ss := st.Begin("f")
	_ = WriteFile(context.Background(), ss, p, []byte("y"))
	set(t, ss, reg, "V", 2)
	for _, c := range ss.Verify() {
		if !c.OK {
			t.Errorf("healthy entry reported: %+v", c)
		}
	}
	blobs, _ := ss.BlobDir()
	files, _ := os.ReadDir(blobs)
	_ = os.Remove(filepath.Join(blobs, files[0].Name()))
	if c := ss.Verify(); c[0].OK || !c[1].OK {
		t.Errorf("missing backup not reported: %+v", c)
	}
}

func TestCorruptSessionIsReported(t *testing.T) {
	st, reg := newStore(t)
	ss := st.Begin("good")
	set(t, ss, reg, "V", 2)
	_ = os.WriteFile(filepath.Join(st.Dir, "20200101-000000-abcdef.json"), []byte("{half"), 0o600)
	good, bad, err := st.AllSessions()
	if err != nil || len(good) != 1 || len(bad) != 1 {
		t.Fatalf("good %d bad %v err %v", len(good), bad, err)
	}
}

func TestNewerOwner(t *testing.T) {
	st, reg := newStore(t)
	a, b := st.Begin("a"), st.Begin("b")
	a.ID, b.ID = "20260101-000000-aaaaaa", "20260102-000000-bbbbbb"
	a.path, b.path = filepath.Join(st.Dir, a.ID+".json"), filepath.Join(st.Dir, b.ID+".json")
	set(t, a, reg, "V", 2)
	set(t, b, reg, "V", 3)
	all := []*Session{b, a}
	if got := NewerOwner(all, a, a.Entries[0]); got != b.ID {
		t.Errorf("newer owner %q", got)
	}
	if got := NewerOwner(all, b, b.Entries[0]); got != "" {
		t.Errorf("newest session has newer owner %q", got)
	}
	b.Rollback(context.Background())
	if got := NewerOwner(all, a, a.Entries[0]); got != "" {
		t.Errorf("rolled back session still blocks: %q", got)
	}
}

// A journal written by v1.0.0 must stay loadable and reversible. The JSON is
// the exact v1.0.0 layout.
func TestV100SessionRollsBack(t *testing.T) {
	st, reg := newStore(t)
	const id = "20261218-101112-a1b2c3"
	js := `{
  "id": "` + id + `",
  "command": "cs2opt windows tweaks apply --profile safe --apply",
  "created": "2026-12-18T10:11:12.1234567+03:00",
  "host": "PC",
  "entries": [
    {
      "seq": 1,
      "kind": "registry",
      "target": "HKCU\\Software\\CS2OptTest\\Old",
      "before": {"hive":"HKCU","path":"Software\\CS2OptTest","name":"Old","value":{"exists":true,"type":"DWORD","num":6}},
      "after": {"hive":"HKCU","path":"Software\\CS2OptTest","name":"Old","value":{"exists":true,"type":"DWORD"}},
      "state": "applied",
      "time": "2026-12-18T10:11:12.2234567+03:00"
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(st.Dir, id+".json"), []byte(js), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = reg.Set("HKCU", testPath, "Old", core.Dword(0))
	ss, err := st.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	if c := ss.Verify(); len(c) != 1 || !c[0].OK {
		t.Errorf("verify: %+v", c)
	}
	if d := ss.Inspect(context.Background(), ss.Entries[0]); d != DriftNone {
		t.Errorf("drift: %s", d)
	}
	if r := ss.Rollback(context.Background()); len(r) != 1 || !r[0].OK {
		t.Fatalf("rollback: %+v", r)
	}
	if v, _ := reg.Get("HKCU", testPath, "Old"); v.Num != 6 {
		t.Errorf("restored %v", v)
	}
}
