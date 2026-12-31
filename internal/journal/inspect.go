package journal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"
)

// ErrNotReadable means the journal exists but this process may not read it
// (it is restricted to Administrators and SYSTEM).
var ErrNotReadable = errors.New("the rollback journal is readable by administrators only: run this in an elevated terminal")

// BadSession is a session file that cannot be loaded. It is reported, never
// skipped silently: its changes cannot be rolled back automatically.
type BadSession struct {
	File  string `json:"file"`
	Error string `json:"error"`
}

// AllSessions lists sessions newest first, plus the files that could not be
// loaded.
func (s *Store) AllSessions() ([]*Session, []BadSession, error) {
	ents, err := os.ReadDir(s.Dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil, nil
	case errors.Is(err, fs.ErrPermission):
		return nil, nil, ErrNotReadable
	case err != nil:
		return nil, nil, err
	}
	var out []*Session
	var bad []BadSession
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			continue
		}
		ss, err := s.Load(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		if err != nil {
			bad = append(bad, BadSession{File: filepath.Join(s.Dir, e.Name()), Error: err.Error()})
			continue
		}
		out = append(out, ss)
	}
	// Newest first, by the exact creation time: undoing two changes to one
	// value in the wrong order would leave the older change in place. The ID
	// has local time (wrong order when the clocks change) and random digits.
	sort.Slice(out, func(i, j int) bool {
		if a, b := out[i], out[j]; !a.Created.Equal(b.Created) {
			return a.Created.After(b.Created)
		}
		return out[i].ID > out[j].ID
	})
	return out, bad, nil
}

// Verifier is an optional Handler extension that checks the stored backup
// (for example a file copy) without touching the system.
type Verifier interface {
	Verify(env Env, e *Entry) error
}

// EntryCheck is the verification or drift result of one entry.
type EntryCheck struct {
	Session string `json:"session"`
	Seq     int    `json:"seq"`
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail,omitempty"`
}

func (ss *Session) env() Env {
	env := ss.store.Env
	env.Dir = filepath.Join(ss.store.Dir, ss.ID+".files")
	return env
}

// Verify checks that every entry still needing a revert can be reverted:
// known kind, inside the allowlist, backup present and unmodified.
func (ss *Session) Verify() []EntryCheck {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	var out []EntryCheck
	for _, e := range ss.Entries {
		if !needsRevert(e.State) {
			continue
		}
		c := EntryCheck{Session: ss.ID, Seq: e.Seq, Kind: e.Kind, Target: e.Target, OK: true}
		h, ok := handler(e.Kind)
		var err error
		if !ok {
			err = errors.New("unknown change kind: written by a newer cs2opt?")
		} else if err = h.Validate(e); err == nil {
			if v, ok := h.(Verifier); ok {
				err = v.Verify(ss.env(), e)
			}
		}
		if err != nil {
			c.OK, c.Detail = false, err.Error()
		}
		out = append(out, c)
	}
	return out
}

// Drift classifies the live state of a changed target.
type Drift string

const (
	DriftNone     Drift = "as-applied"        // still what cs2opt set
	DriftRestored Drift = "already-original"  // back to the original value
	DriftChanged  Drift = "changed-elsewhere" // neither: something else wrote it
	DriftUnknown  Drift = "unknown"           // not inspectable for this kind
)

// Inspect compares the live state of an entry with what cs2opt recorded.
func (ss *Session) Inspect(ctx context.Context, e *Entry) Drift {
	h, ok := handler(e.Kind)
	if !ok || h.Validate(e) != nil {
		return DriftUnknown
	}
	in, ok := h.(Inspector)
	if !ok {
		return DriftUnknown
	}
	cur, err := in.Current(ctx, ss.env(), e)
	if err != nil {
		return DriftUnknown
	}
	switch {
	case sameState(cur, e.After):
		return DriftNone
	case sameState(cur, e.Before):
		return DriftRestored
	}
	return DriftChanged
}

// sameState compares the fields present in cur with recorded JSON. Fields
// missing on either side count as their zero value, so "omitempty" fields
// and extra bookkeeping (backup file names) do not matter.
func sameState(cur any, recorded json.RawMessage) bool {
	b, err := json.Marshal(cur)
	if err != nil {
		return false
	}
	var c, r any
	if decode(b, &c) != nil || decode(recorded, &r) != nil {
		return false
	}
	return subsetEqual(c, r)
}

func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber() // QWORD values do not fit in float64
	return d.Decode(v)
}

func subsetEqual(c, r any) bool {
	cm, ok1 := c.(map[string]any)
	rm, ok2 := r.(map[string]any)
	if !ok1 || !ok2 {
		return reflect.DeepEqual(c, r) || (isZero(c) && isZero(r))
	}
	for k, cv := range cm {
		if !subsetEqual(cv, rm[k]) {
			return false
		}
	}
	return true
}

func isZero(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case bool:
		return !x
	case json.Number:
		return x.String() == "0"
	case []any:
		return len(x) == 0
	case map[string]any:
		for _, y := range x {
			if !isZero(y) {
				return false
			}
		}
		return true
	}
	return false
}

// NewerOwner returns the newest session, other than ss, that changed the
// same target later and has not been rolled back. Reverting the older change
// first would restore a value the newer rollback then overwrites.
func NewerOwner(all []*Session, ss *Session, e *Entry) string {
	newest := ""
	for _, o := range all {
		if o.ID <= ss.ID {
			continue
		}
		for _, x := range o.Entries {
			if x.Kind == e.Kind && strings.EqualFold(x.Target, e.Target) && needsRevert(x.State) && o.ID > newest {
				newest = o.ID
			}
		}
	}
	return newest
}

// LatestFor reports whether e is the last unreverted change of its target in
// the session; only that one can be compared with the live state.
func (ss *Session) LatestFor(e *Entry) bool {
	for _, x := range ss.Entries {
		if x.Seq > e.Seq && x.Kind == e.Kind && strings.EqualFold(x.Target, e.Target) && needsRevert(x.State) {
			return false
		}
	}
	return true
}

// NeedsRevert reports whether rollback would act on the entry.
func (e *Entry) NeedsRevert() bool { return needsRevert(e.State) }

// Find returns the entry with the given sequence number.
func (ss *Session) Find(seq int) *Entry {
	for _, e := range ss.Entries {
		if e.Seq == seq {
			return e
		}
	}
	return nil
}

// ---------------------------------------------------------------- built-in kinds

// Current implements Inspector for registry values.
func (regHandler) Current(_ context.Context, env Env, e *Entry) (any, error) {
	var b RegState
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return nil, err
	}
	v, err := env.Reg.Get(b.Hive, b.Path, b.Name)
	if err != nil {
		return nil, err
	}
	b.Value = v
	return b, nil
}

// Current implements Inspector for files.
func (fileHandler) Current(_ context.Context, _ Env, e *Entry) (any, error) {
	var b FileState
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(b.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{"path": b.Path, "sha256": ""}, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]string{"path": b.Path, "sha256": sha(data)}, nil
}

// Verify implements Verifier: the backup copy must exist and be unmodified.
func (fileHandler) Verify(env Env, e *Entry) error {
	var b FileState
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return err
	}
	if !b.Existed {
		return nil // rollback deletes the file; there is no backup copy
	}
	data, err := os.ReadFile(filepath.Join(env.Dir, b.Blob))
	if err != nil {
		return fmt.Errorf("backup copy missing: %w", err)
	}
	if b.SHA256 != "" && sha(data) != b.SHA256 {
		return errors.New("backup copy failed its SHA-256 check")
	}
	return nil
}

// keepNewerContent saves the live file before rollback overwrites or deletes
// it, when its content is neither what cs2opt wrote nor the original. CS2
// rewrites its config on exit, so this is common and may hold settings the
// user changed in game.
func keepNewerContent(env Env, e *Entry, b FileState) error {
	cur, err := os.ReadFile(b.Path)
	if err != nil {
		return nil // nothing there to lose
	}
	var after struct {
		SHA256 string `json:"sha256"`
	}
	_ = json.Unmarshal(e.After, &after)
	if h := sha(cur); h == after.SHA256 || (b.Existed && h == b.SHA256) {
		return nil
	}
	if err := os.MkdirAll(env.Dir, 0o700); err != nil {
		return err
	}
	name := fmt.Sprintf("before-rollback-%s-%s", time.Now().Format("20060102-150405.000"), filepath.Base(b.Path))
	return copyBytes(filepath.Join(env.Dir, name), cur)
}
