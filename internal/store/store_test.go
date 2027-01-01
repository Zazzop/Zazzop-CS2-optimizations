package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

type payload struct {
	N    int    `json:"n"`
	Text string `json:"text"`
}

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "history"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAppendListGet(t *testing.T) {
	s := open(t)
	// <, & and non-ASCII must survive JSON escaping without breaking the checksum.
	want := payload{7, `a<b & "ğüş" İ`}
	r, err := s.Append(KindNetwork, "monitor", want)
	if err != nil {
		t.Fatal(err)
	}
	rs, ps, err := s.List(KindNetwork)
	if err != nil || len(ps) != 0 || len(rs) != 1 {
		t.Fatalf("list: %v %v %v", rs, ps, err)
	}
	var got payload
	if err := rs[0].Decode(&got); err != nil || got != want {
		t.Fatalf("got %+v err %v", got, err)
	}
	if g, err := s.Get(KindNetwork, r.ID[:18]); err != nil || g.ID != r.ID {
		t.Fatalf("prefix lookup: %v %v", g, err)
	}
	if _, err := s.Get(KindNetwork, "nope"); err == nil {
		t.Error("unknown id found")
	}
	if _, err := s.Append("../evil", "x", 1); err == nil {
		t.Error("unknown kind accepted (would escape the folder)")
	}
}

func TestCorruptionIsDetectedIsolatedAndRepaired(t *testing.T) {
	s := open(t)
	for i := range 3 {
		if _, err := s.Append(KindNetwork, "monitor", payload{i, "x"}); err != nil {
			t.Fatal(err)
		}
	}
	f := s.file(KindNetwork)
	b, _ := os.ReadFile(f)
	lines := strings.SplitAfter(string(b), "\n")
	// Line 2 edited by hand; last line cut off by a crash (no newline).
	lines[1] = strings.Replace(lines[1], `"n":1`, `"n":999`, 1)
	lines[2] = lines[2][:len(lines[2])/2]
	if err := os.WriteFile(f, []byte(strings.Join(lines, "")), 0o644); err != nil {
		t.Fatal(err)
	}
	// Appending after a truncated line must not damage the new record.
	if _, err := s.Append(KindNetwork, "monitor", payload{4, "after crash"}); err != nil {
		t.Fatal(err)
	}
	rs, ps, _ := s.List(KindNetwork)
	if len(rs) != 2 || len(ps) != 2 {
		t.Fatalf("want 2 good / 2 damaged, got %d / %v", len(rs), ps)
	}
	if ps[0].Line != 2 || !strings.Contains(ps[0].Reason, "checksum") || ps[1].Line != 3 {
		t.Errorf("problems %v", ps)
	}
	moved, err := s.Repair()
	if err != nil || len(moved) != 1 {
		t.Fatalf("repair: %v %v", moved, err)
	}
	if q, _ := os.ReadFile(moved[0]); !bytes.Contains(q, []byte("999")) {
		t.Error("damaged lines were not preserved")
	}
	if rs, ps, _ = s.List(KindNetwork); len(rs) != 2 || len(ps) != 0 {
		t.Errorf("after repair: %d good, %v", len(rs), ps)
	}
	if moved, _ = s.Repair(); len(moved) != 0 {
		t.Error("repair of a healthy store moved something")
	}
}

func TestMigration(t *testing.T) {
	dir := t.TempDir()
	s := &Store{Dir: dir}
	os.WriteFile(filepath.Join(dir, "network.jsonl"), []byte("old\n"), 0o644)
	// A failing step commits nothing and keeps the original file copy.
	boom := errors.New("boom")
	m, err := s.migrate(Meta{Schema: 1}, []migration{{1, func(s *Store) error {
		os.WriteFile(filepath.Join(dir, "network.jsonl"), []byte("half converted\n"), 0o644)
		return boom
	}}})
	if !errors.Is(err, boom) || m.Schema != 1 {
		t.Fatalf("failed step: %v %v", m, err)
	}
	if _, err := os.Stat(metaPath(dir)); err == nil {
		t.Error("meta.json committed after a failed step")
	}
	// The retry must not overwrite the original backup with converted data.
	m, err = s.migrate(Meta{Schema: 1}, []migration{{1, func(*Store) error { return nil }}})
	if err != nil || m.Schema != SchemaVersion || m.From != 1 {
		t.Fatalf("retry: %+v %v", m, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "backup-schema-1", "network.jsonl")); string(b) != "old\n" {
		t.Errorf("original not preserved: %q", b)
	}
	if got, err := readMeta(dir); err != nil || got.Schema != SchemaVersion {
		t.Errorf("meta %+v %v", got, err)
	}
	if _, err := s.migrate(Meta{Schema: 1}, nil); err == nil {
		t.Error("missing migration step not reported")
	}
}

func TestOpenRefusesNewerOrBrokenMeta(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(metaPath(dir), []byte(`{"schemaVersion":99}`), 0o644)
	if _, err := Open(dir); !errors.Is(err, ErrNewerSchema) {
		t.Errorf("newer schema: %v", err)
	}
	os.WriteFile(metaPath(dir), []byte(`{oops`), 0o644)
	if _, err := Open(dir); err == nil {
		t.Error("broken meta.json accepted")
	}
	if b, _ := os.ReadFile(metaPath(dir)); string(b) != `{oops` {
		t.Error("broken meta.json was overwritten")
	}
}

func TestExportImport(t *testing.T) {
	a, b := open(t), open(t)
	a.Append(KindNetwork, "monitor", payload{1, "<&>"})
	a.Append(KindHardware, "snapshot", payload{2, "y"})
	bun, _, err := a.Export()
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.MarshalIndent(bun, "", "  ") // as written by --out file.json
	res, err := b.Import(data)
	if err != nil || res.Added != 2 {
		t.Fatalf("import %+v %v", res, err)
	}
	if res, _ = b.Import(data); res.Added != 0 || res.Skipped != 2 {
		t.Errorf("second import not idempotent: %+v", res)
	}
	if rs, ps, _ := b.List(KindNetwork); len(rs) != 1 || len(ps) != 0 {
		t.Errorf("imported records damaged: %v %v", rs, ps)
	}
	// One altered record rejects everything.
	c := open(t)
	bad := bytes.Replace(data, []byte(`"n": 2`), []byte(`"n": 3`), 1)
	if _, err := c.Import(bad); err == nil {
		t.Error("altered bundle accepted")
	}
	if rs, _, _ := c.List(KindNetwork); len(rs) != 0 {
		t.Error("partial import")
	}
	if _, err := c.Import([]byte(`{"foo":1}`)); err == nil {
		t.Error("foreign JSON accepted")
	}
}

func TestConcurrentAppend(t *testing.T) {
	s := open(t)
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// A second handle on the same folder behaves like another process.
			o := &Store{Dir: s.Dir}
			if _, err := o.Append(KindGPU, "t", payload{i, strings.Repeat("z", 2000)}); err != nil {
				errs <- fmt.Errorf("append %d: %w", i, err)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if rs, ps, _ := s.List(KindGPU); len(rs) != 40 || len(ps) != 0 {
		t.Errorf("%d records, problems %v", len(rs), ps)
	}
}

func TestNoteRelease(t *testing.T) {
	s := open(t)
	for range 2 {
		if _, err := s.NoteRelease(core.BuildInfo()); err != nil {
			t.Fatal(err)
		}
	}
	if rs, _, _ := s.List(KindRelease); len(rs) != 1 || rs[0].Version != core.Version {
		t.Errorf("release records %v", rs)
	}
}
