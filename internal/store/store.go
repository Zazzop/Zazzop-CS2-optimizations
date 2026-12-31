// Package store keeps cs2opt's local history (network tests, hardware
// snapshots, optimisation cycles, installed releases) in append-only JSON
// Lines files. It is deliberately not a database engine: one writer appends
// one checksummed line at a time, so a crash can damage at most the last
// line, every damaged line is detected, and the files stay readable with any
// text editor.
//
// Layout (Data\history):
//
//	meta.json          schema version
//	<kind>.jsonl       one Record per line
//	.lock              cross-process lock (LockFileEx)
//
// Benchmarks keep their own folder (Data\benchmarks) and the rollback journal
// its admin-only one; neither is duplicated here.
package store

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// SchemaVersion is the layout written by this release. Version 1 is the
// v1.0.x data folder, which had no history and no meta.json.
const SchemaVersion = 2

// Record kinds.
const (
	KindNetwork      = "network"      // network monitor / bufferbloat / server results
	KindHardware     = "hardware"     // hardware snapshots, stored when something changed
	KindOptimization = "optimization" // measure-apply-verify cycles
	KindRelease      = "release"      // cs2opt versions that used this data folder
	KindGPU          = "gpu"          // V/F and efficiency analyses
)

// Kinds lists every valid record kind.
func Kinds() []string {
	return []string{KindNetwork, KindHardware, KindOptimization, KindRelease, KindGPU}
}

// ErrNewerSchema means the data folder was written by a newer cs2opt.
var ErrNewerSchema = errors.New("history was written by a newer cs2opt version")

// Record is one stored line.
type Record struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Type    string          `json:"type"` // module-defined sub-type, e.g. "monitor", "bufferbloat"
	Time    time.Time       `json:"time"`
	Version string          `json:"version"` // cs2opt version that wrote it
	Data    json.RawMessage `json:"data"`
	Sum     string          `json:"sum"` // SHA-256 over the other fields
}

func (r Record) checksum() string {
	h := sha256.New()
	for _, s := range []string{r.ID, r.Kind, r.Type, r.Time.UTC().Format(time.RFC3339Nano), r.Version} {
		fmt.Fprintf(h, "%d:%s|", len(s), s)
	}
	h.Write(r.Data)
	return hex.EncodeToString(h.Sum(nil))
}

// Decode unmarshals the record's payload.
func (r Record) Decode(v any) error { return json.Unmarshal(r.Data, v) }

// Problem is one damaged line.
type Problem struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// Meta is meta.json.
type Meta struct {
	Schema   int       `json:"schemaVersion"`
	Created  time.Time `json:"created"`
	Migrated time.Time `json:"migrated,omitzero"`
	From     int       `json:"migratedFrom,omitempty"`
}

// Store is an opened history folder.
type Store struct {
	Dir  string
	Meta Meta
}

// Open opens (creating or migrating if needed) the history folder.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{Dir: dir}
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	m, err := readMeta(dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		m = Meta{Schema: 1, Created: time.Now()}
	case err != nil:
		return nil, fmt.Errorf("history meta.json is unreadable (%w) — run 'cs2opt data check'", err)
	}
	if m.Schema > SchemaVersion {
		return nil, fmt.Errorf("%w (schema %d, this version understands %d): update cs2opt", ErrNewerSchema, m.Schema, SchemaVersion)
	}
	if m.Schema < SchemaVersion {
		if m, err = s.migrate(m, migrations); err != nil {
			return nil, err
		}
	}
	s.Meta = m
	return s, nil
}

func metaPath(dir string) string { return filepath.Join(dir, "meta.json") }

func readMeta(dir string) (Meta, error) {
	var m Meta
	b, err := os.ReadFile(metaPath(dir))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, err
	}
	if m.Schema < 1 {
		return m, fmt.Errorf("invalid schema version %d", m.Schema)
	}
	return m, nil
}

// migration upgrades the folder from schema From to From+1. It must be
// idempotent: a crash before meta.json is rewritten runs it again.
type migration struct {
	From int
	Run  func(s *Store) error
}

var migrations = []migration{
	// 1 -> 2: v1.0.x kept no history. Nothing is converted; the previous
	// release is recorded so 'data status' can show the upgrade.
	{From: 1, Run: func(s *Store) error { return nil }},
}

// migrate runs every step in order and commits the version after each one.
// Existing files are copied to backup-schema-N first, so a failed step can
// be undone by hand.
func (s *Store) migrate(m Meta, steps []migration) (Meta, error) {
	from := m.Schema
	if files, _ := filepath.Glob(filepath.Join(s.Dir, "*.jsonl")); len(files) > 0 {
		bak := filepath.Join(s.Dir, fmt.Sprintf("backup-schema-%d", from))
		if err := os.MkdirAll(bak, 0o755); err != nil {
			return m, err
		}
		for _, f := range files {
			dst := filepath.Join(bak, filepath.Base(f))
			if _, err := os.Stat(dst); err == nil {
				continue // kept from an earlier, interrupted attempt: that copy is the original
			}
			b, err := os.ReadFile(f)
			if err != nil {
				return m, err
			}
			if err := core.AtomicWrite(dst, b); err != nil {
				return m, err
			}
		}
	}
	for _, st := range steps {
		if st.From != m.Schema {
			continue
		}
		if err := st.Run(s); err != nil {
			return m, fmt.Errorf("history migration %d to %d failed, nothing was committed: %w", st.From, st.From+1, err)
		}
		m.Schema, m.From, m.Migrated = st.From+1, from, time.Now()
		if err := core.WriteJSONFile(metaPath(s.Dir), m); err != nil {
			return m, err
		}
	}
	if m.Schema != SchemaVersion {
		return m, fmt.Errorf("no history migration from schema %d to %d", m.Schema, SchemaVersion)
	}
	return m, nil
}

func validKind(kind string) bool {
	for _, k := range Kinds() {
		if k == kind {
			return true
		}
	}
	return false
}

func (s *Store) file(kind string) string { return filepath.Join(s.Dir, kind+".jsonl") }

func newID(t time.Time) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return t.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

// Append stores one record and returns it. The line is flushed to disk
// before Append returns.
func (s *Store) Append(kind, typ string, data any) (Record, error) {
	if !validKind(kind) {
		return Record{}, fmt.Errorf("unknown history kind %q", kind)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return Record{}, err
	}
	now := time.Now()
	r := Record{ID: newID(now), Kind: kind, Type: typ, Time: now.UTC(), Version: core.Version, Data: raw}
	r.Sum = r.checksum()
	unlock, err := s.lock()
	if err != nil {
		return Record{}, err
	}
	defer unlock()
	return r, s.write(kind, []Record{r})
}

// write appends records; the caller holds the lock.
func (s *Store) write(kind string, rs []Record) error {
	var buf bytes.Buffer
	for _, r := range rs {
		b, err := json.Marshal(r)
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	f, err := os.OpenFile(s.file(kind), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	end, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if end > 0 {
		// A crash can leave a half-written last line: end it, so the damage
		// stays confined to that line.
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, end-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			buf = *bytes.NewBuffer(append([]byte{'\n'}, buf.Bytes()...))
		}
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		return err
	}
	return f.Sync()
}

// List returns the intact records of a kind, oldest first, plus any damaged
// lines. Damaged lines are never returned as data.
func (s *Store) List(kind string) ([]Record, []Problem, error) {
	if !validKind(kind) {
		return nil, nil, fmt.Errorf("unknown history kind %q", kind)
	}
	b, err := os.ReadFile(s.file(kind))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	rs, _, ps := parse(filepath.Base(s.file(kind)), kind, b)
	return rs, ps, nil
}

// Get finds one record by ID (or unique ID prefix of at least 8 characters).
func (s *Store) Get(kind, id string) (Record, error) {
	rs, _, err := s.List(kind)
	if err != nil {
		return Record{}, err
	}
	var hits []Record
	for _, r := range rs {
		if r.ID == id {
			return r, nil
		}
		if len(id) >= 8 && len(r.ID) > len(id) && r.ID[:len(id)] == id {
			hits = append(hits, r)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return Record{}, fmt.Errorf("no %s record %q", kind, id)
	}
	return Record{}, fmt.Errorf("%q matches %d %s records: use the full id", id, len(hits), kind)
}

func parse(name, kind string, b []byte) (good []Record, bad [][]byte, ps []Problem) {
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64*1024), 64<<20)
	seen := map[string]bool{}
	for n := 1; sc.Scan(); n++ {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		reason := ""
		var r Record
		switch {
		case json.Unmarshal(line, &r) != nil:
			reason = "not valid JSON (interrupted write or edit)"
		case r.checksum() != r.Sum:
			reason = "checksum mismatch (the line was altered)"
		case r.Kind != kind:
			reason = fmt.Sprintf("record of kind %q in the wrong file", r.Kind)
		case seen[r.ID]:
			reason = "duplicate id"
		}
		if reason != "" {
			ps = append(ps, Problem{File: name, Line: n, Reason: reason})
			bad = append(bad, append([]byte(nil), line...))
			continue
		}
		seen[r.ID] = true
		good = append(good, r)
	}
	if err := sc.Err(); err != nil {
		ps = append(ps, Problem{File: name, Reason: err.Error()})
	}
	sort.SliceStable(good, func(i, j int) bool { return good[i].Time.Before(good[j].Time) })
	return good, bad, ps
}

// KindStatus summarises one history file.
type KindStatus struct {
	Kind    string    `json:"kind"`
	Records int       `json:"records"`
	Bytes   int64     `json:"bytes"`
	Oldest  time.Time `json:"oldest,omitzero"`
	Newest  time.Time `json:"newest,omitzero"`
}

// Status reads every file and reports counts and damage.
func (s *Store) Status() ([]KindStatus, []Problem, error) {
	var out []KindStatus
	var probs []Problem
	for _, k := range Kinds() {
		rs, ps, err := s.List(k)
		if err != nil {
			return nil, nil, err
		}
		st := KindStatus{Kind: k, Records: len(rs)}
		if fi, err := os.Stat(s.file(k)); err == nil {
			st.Bytes = fi.Size()
		}
		if len(rs) > 0 {
			st.Oldest, st.Newest = rs[0].Time, rs[len(rs)-1].Time
		}
		out = append(out, st)
		probs = append(probs, ps...)
	}
	return out, probs, nil
}

// Repair moves damaged lines to <kind>.damaged-<time>.txt and rewrites the
// file with the intact records. Nothing is deleted. It returns the files
// that now hold the damaged lines.
func (s *Store) Repair() ([]string, error) {
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	var moved []string
	for _, k := range Kinds() {
		b, err := os.ReadFile(s.file(k))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return moved, err
		}
		good, bad, ps := parse(k, k, b)
		if len(ps) == 0 {
			continue
		}
		if len(bad) != len(ps) {
			return moved, fmt.Errorf("%s: %s — not repaired", s.file(k), ps[len(ps)-1].Reason)
		}
		q := filepath.Join(s.Dir, k+".damaged-"+time.Now().Format("20060102-150405.000")+".txt")
		if err := core.AtomicWrite(q, append(bytes.Join(bad, []byte("\n")), '\n')); err != nil {
			return moved, err
		}
		moved = append(moved, q)
		var buf bytes.Buffer
		for _, r := range good {
			line, err := json.Marshal(r)
			if err != nil {
				return moved, err
			}
			buf.Write(line)
			buf.WriteByte('\n')
		}
		if err := core.AtomicWrite(s.file(k), buf.Bytes()); err != nil {
			return moved, err
		}
	}
	return moved, nil
}

// Bundle is the portable export format.
type Bundle struct {
	Format   string    `json:"format"` // "cs2opt-history"
	Schema   int       `json:"schemaVersion"`
	Exported time.Time `json:"exported"`
	Version  string    `json:"version"`
	Records  []Record  `json:"records"`
}

const bundleFormat = "cs2opt-history"

// Export returns every intact record.
func (s *Store) Export() (Bundle, []Problem, error) {
	b := Bundle{Format: bundleFormat, Schema: SchemaVersion, Exported: time.Now(), Version: core.Version}
	var probs []Problem
	for _, k := range Kinds() {
		rs, ps, err := s.List(k)
		if err != nil {
			return b, nil, err
		}
		b.Records = append(b.Records, rs...)
		probs = append(probs, ps...)
	}
	return b, probs, nil
}

// ImportResult counts what an import did.
type ImportResult struct {
	Added   int `json:"added"`
	Skipped int `json:"alreadyPresent"`
}

// Import merges a bundle. Every record is verified before anything is
// written: one bad record rejects the whole bundle.
func (s *Store) Import(data []byte) (ImportResult, error) {
	var res ImportResult
	var b Bundle
	if err := json.Unmarshal(data, &b); err != nil {
		return res, fmt.Errorf("not a cs2opt history export: %w", err)
	}
	if b.Format != bundleFormat {
		return res, errors.New("not a cs2opt history export")
	}
	if b.Schema > SchemaVersion {
		return res, fmt.Errorf("%w (schema %d)", ErrNewerSchema, b.Schema)
	}
	for i := range b.Records {
		// The export is indented; checksums cover the compact payload.
		var c bytes.Buffer
		if err := json.Compact(&c, b.Records[i].Data); err != nil {
			return res, fmt.Errorf("record %d: %w", i+1, err)
		}
		b.Records[i].Data = c.Bytes()
		r := b.Records[i]
		if !validKind(r.Kind) {
			return res, fmt.Errorf("record %d has unknown kind %q", i+1, r.Kind)
		}
		if r.checksum() != r.Sum {
			return res, fmt.Errorf("record %d (%s) failed its checksum: nothing was imported", i+1, r.ID)
		}
	}
	unlock, err := s.lock()
	if err != nil {
		return res, err
	}
	defer unlock()
	add := map[string][]Record{}
	have := map[string]bool{}
	for _, k := range Kinds() {
		rs, _, err := s.List(k)
		if err != nil {
			return res, err
		}
		for _, r := range rs {
			have[k+"/"+r.ID] = true
		}
	}
	for _, r := range b.Records {
		key := r.Kind + "/" + r.ID
		if have[key] {
			res.Skipped++
			continue
		}
		have[key] = true
		add[r.Kind] = append(add[r.Kind], r)
		res.Added++
	}
	for _, k := range Kinds() {
		if len(add[k]) > 0 {
			if err := s.write(k, add[k]); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

// NoteRelease records the running version when it differs from the last one
// that used this folder. Returns the previous version ("" on first use).
func (s *Store) NoteRelease(b core.Build) (string, error) {
	rs, _, err := s.List(KindRelease)
	if err != nil {
		return "", err
	}
	prev := ""
	if len(rs) > 0 {
		prev = rs[len(rs)-1].Version
		if prev == core.Version {
			return prev, nil
		}
	}
	_, err = s.Append(KindRelease, "used", b)
	return prev, err
}
