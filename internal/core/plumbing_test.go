package core

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestVersionFile(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(Version) {
		t.Errorf("VERSION %q is not X.Y.Z", Version)
	}
	if b := BuildInfo(); b.Version != Version || b.Go == "" || !strings.HasPrefix(b.Platform, "windows/") {
		t.Errorf("build info %+v", b)
	}
}

func TestRunStreaming(t *testing.T) {
	var w bytes.Buffer
	out, err := RunStreaming(context.Background(), ExecRunner{}, &w, "cmd.exe", "/c", "echo one& echo two")
	if err != nil || !strings.Contains(string(out), "two") || w.String() != string(out) {
		t.Errorf("stream %q out %q err %v", w.String(), out, err)
	}
	// Runners without streaming support still deliver the output.
	w.Reset()
	fr := &FakeRunner{Responses: map[string]FakeResponse{"x": {Out: "hello"}}}
	if _, err := RunStreaming(context.Background(), fr, &w, "x"); err != nil || w.String() != "hello" {
		t.Errorf("fallback %q %v", w.String(), err)
	}
}

func TestAtomicWriteIgnoresPlantedTemp(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "cfg.json")
	// v1.0.0 used the predictable name path+".tmp" and would truncate it.
	if err := os.WriteFile(p+".tmp", []byte("planted"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWrite(p, []byte("data")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p + ".tmp"); string(b) != "planted" {
		t.Error("planted file was overwritten")
	}
	if err := AtomicWrite(filepath.Join(dir, "missing", "x"), nil); err == nil {
		t.Error("missing directory accepted")
	}
	if l, _ := filepath.Glob(filepath.Join(dir, ".cfg*")); len(l) != 0 {
		t.Errorf("temp files left behind: %v", l)
	}
}
