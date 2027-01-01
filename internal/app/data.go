package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/store"
)

// dataItems are the parts of the data folder worth keeping. Logs and the
// downloaded PresentMon are left out: one is disposable, the other is
// fetched again and verified by hash.
var dataItems = []string{"history", "benchmarks", "profiles", "reports", "config.json"}

func dataCommands() []*cli.Command {
	return []*cli.Command{
		{Path: "data status", Summary: "cs2opt's own history and settings: schema, record counts, sizes, damage", Run: runDataStatus},
		{Path: "data check", Summary: "Verify the checksum of every history record", Run: runDataCheck},
		{Path: "data repair", Summary: "Move damaged history lines aside (needs --apply; nothing is deleted)", Run: runDataRepair},
		{Path: "data export", Summary: "Export the history as one JSON file: data export --to FILE.json", Run: runDataExport},
		{Path: "data import", Summary: "Merge an exported history: data import FILE.json", Run: runDataImport},
		{Path: "data backup", Summary: "Zip history, benchmarks, profiles, reports and settings: data backup --to FILE.zip", Run: runDataBackup},
		{Path: "data restore", Summary: "Restore a data backup; the replaced files are kept (needs --apply)", Run: runDataRestore},
	}
}

type dataStatus struct {
	Folder   string             `json:"folder"`
	Meta     store.Meta         `json:"meta"`
	History  []store.KindStatus `json:"history"`
	Problems []store.Problem    `json:"problems"`
}

func (d dataStatus) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, k := range d.History {
		rows = append(rows, []string{k.Kind, strconv.Itoa(k.Records), strconv.FormatInt(k.Bytes, 10)})
	}
	return []string{"kind", "records", "bytes"}, rows
}

func readDataStatus(c *cli.Ctx) (dataStatus, *store.Store, error) {
	st, err := c.History()
	if err != nil {
		return dataStatus{}, nil, err
	}
	ks, ps, err := st.Status()
	if ps == nil {
		ps = []store.Problem{}
	}
	return dataStatus{Folder: c.Paths.Data, Meta: st.Meta, History: ks, Problems: ps}, st, err
}

func runDataStatus(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("data status", ""), args, false); err != nil {
		return err
	}
	d, _, err := readDataStatus(c)
	if err != nil {
		return err
	}
	return c.Emit(d, func() {
		c.UI.Header("Local data")
		c.UI.KV([][2]string{{"Folder", d.Folder}, {"History schema", strconv.Itoa(d.Meta.Schema)}, {"Damaged lines", strconv.Itoa(len(d.Problems))}})
		var rows [][]string
		for _, k := range d.History {
			newest := "-"
			if k.Records > 0 {
				newest = k.Newest.Local().Format("2006-01-02 15:04")
			}
			rows = append(rows, []string{k.Kind, strconv.Itoa(k.Records), fmt.Sprintf("%.1f KB", float64(k.Bytes)/1024), newest})
		}
		c.UI.Table([]string{"HISTORY", "RECORDS", "SIZE", "NEWEST"}, rows)
	})
}

func runDataCheck(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("data check", "Read-only."), args, false); err != nil {
		return err
	}
	d, _, err := readDataStatus(c)
	if err != nil {
		return err
	}
	if err := c.Emit(d, func() {
		for _, p := range d.Problems {
			c.UI.Warn("%s line %d: %s", p.File, p.Line, p.Reason)
		}
	}); err != nil {
		return err
	}
	if n := len(d.Problems); n > 0 {
		return fmt.Errorf("%d damaged history line(s); they are ignored. Move them aside with: cs2opt data repair --apply", n)
	}
	c.UI.OK("history is intact")
	return nil
}

// confirmOwn gates changes to cs2opt's own data folder. They need no
// administrator and no journal, but still a preview and a confirmation.
func confirmOwn(c *cli.Ctx, what string) (bool, error) {
	if !c.Opts.Apply {
		c.UI.Info("preview only — would %s. Re-run with --apply.", what)
		return false, nil
	}
	if !c.UI.Confirm(strings.ToUpper(what[:1])+what[1:]+"?", c.Opts.Yes) {
		return false, cli.ErrCancelled
	}
	return true, nil
}

func runDataRepair(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("data repair", ""), args, false); err != nil {
		return err
	}
	d, st, err := readDataStatus(c)
	if err != nil {
		return err
	}
	if len(d.Problems) == 0 {
		c.UI.OK("history is intact, nothing to repair")
		return c.Emit(d, nil)
	}
	ok, err := confirmOwn(c, fmt.Sprintf("move %d damaged history line(s) to separate files", len(d.Problems)))
	if err != nil {
		return err
	}
	moved := []string{}
	if ok {
		if moved, err = st.Repair(); err != nil {
			return err
		}
		c.UI.OK("damaged lines moved to %s", strings.Join(moved, ", "))
	}
	return c.Emit(map[string]any{"problems": d.Problems, "repaired": ok, "movedTo": moved}, nil)
}

// outFile validates an output path and asks before replacing a file.
func outFile(c *cli.Ctx, p, ext, usage string) error {
	if !strings.EqualFold(filepath.Ext(p), ext) {
		return fmt.Errorf("%w: %s", cli.ErrUsage, usage)
	}
	if _, err := os.Stat(p); err == nil && !c.UI.Confirm(p+" exists. Overwrite it?", c.Opts.Yes) {
		return cli.ErrCancelled
	}
	return nil
}

func runDataExport(c *cli.Ctx, args []string) error {
	fs := c.Flags("data export", "The export holds measurements and hardware snapshots of this PC. Read it before sharing.")
	to := fs.String("to", "", "target file (.json)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if err := outFile(c, *to, ".json", "data export --to FILE.json"); err != nil {
		return err
	}
	st, err := c.History()
	if err != nil {
		return err
	}
	b, probs, err := st.Export()
	if err != nil {
		return err
	}
	if len(probs) > 0 {
		c.UI.Warn("%d damaged line(s) were left out", len(probs))
	}
	if err := core.WriteJSONFile(*to, b); err != nil {
		return err
	}
	c.UI.OK("exported %d record(s) to %s", len(b.Records), *to)
	return c.Emit(map[string]any{"file": *to, "records": len(b.Records), "damagedSkipped": len(probs)}, nil)
}

func runDataImport(c *cli.Ctx, args []string) error {
	fs := c.Flags("data import", "Every record is verified first; one bad record rejects the file. Existing records are never changed.")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("%w: data import FILE.json", cli.ErrUsage)
	}
	b, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	st, err := c.History()
	if err != nil {
		return err
	}
	res, err := st.Import(b)
	if err != nil {
		return err
	}
	c.UI.OK("%d record(s) added, %d already present", res.Added, res.Skipped)
	return c.Emit(res, nil)
}

// ---------------------------------------------------------------- backup / restore

const manifestName = "cs2opt-backup.json"

type manifest struct {
	Format  string            `json:"format"`
	Version string            `json:"version"`
	Schema  int               `json:"schemaVersion"`
	Created time.Time         `json:"created"`
	Files   map[string]string `json:"files"` // path -> SHA-256
}

const manifestFormat = "cs2opt-data-backup"

func hash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// writeBackup zips dataItems of root into w.
func writeBackup(root string, w io.Writer) (manifest, error) {
	m := manifest{Format: manifestFormat, Version: core.Version, Schema: store.SchemaVersion, Created: time.Now(), Files: map[string]string{}}
	zw := zip.NewWriter(w)
	for _, item := range dataItems {
		base := filepath.Join(root, item)
		if _, err := os.Lstat(base); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.Type().IsRegular() || d.Name() == ".lock" || strings.HasSuffix(d.Name(), ".tmp") {
				return nil // directories, links and transient files
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			name := filepath.ToSlash(rel)
			f, err := zw.Create(name)
			if err != nil {
				return err
			}
			m.Files[name] = hash(b)
			_, err = f.Write(b)
			return err
		})
		if err != nil {
			return m, err
		}
	}
	f, err := zw.Create(manifestName)
	if err != nil {
		return m, err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return m, err
	}
	return m, zw.Close()
}

func runDataBackup(c *cli.Ctx, args []string) error {
	fs := c.Flags("data backup", "The rollback journal is not included: it is tied to this Windows installation and readable by administrators only.")
	to := fs.String("to", "", "target file (.zip)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if err := outFile(c, *to, ".zip", "data backup --to FILE.zip"); err != nil {
		return err
	}
	var buf bytes.Buffer
	m, err := writeBackup(c.Paths.Data, &buf)
	if err != nil {
		return err
	}
	// Prove the archive can be restored before calling it a backup.
	if _, _, err := readBackup(buf.Bytes()); err != nil {
		return fmt.Errorf("backup failed its own verification: %w", err)
	}
	if err := core.AtomicWrite(*to, buf.Bytes()); err != nil {
		return err
	}
	c.UI.OK("%d file(s) saved and verified: %s", len(m.Files), *to)
	return c.Emit(map[string]any{"file": *to, "files": len(m.Files), "bytes": buf.Len()}, nil)
}

const maxBackupFile = 1 << 30 // a single entry larger than this is refused (zip bomb)

// readBackup verifies a backup completely and returns its files.
func readBackup(b []byte) (manifest, map[string][]byte, error) {
	var m manifest
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return m, nil, err
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		if err := safeName(f.Name); err != nil {
			return m, nil, err
		}
		r, err := f.Open()
		if err != nil {
			return m, nil, err
		}
		data, err := io.ReadAll(io.LimitReader(r, maxBackupFile+1))
		r.Close()
		if err != nil {
			return m, nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		if len(data) > maxBackupFile {
			return m, nil, fmt.Errorf("%s is too large", f.Name)
		}
		if _, dup := files[f.Name]; dup {
			return m, nil, fmt.Errorf("%s appears twice", f.Name)
		}
		files[f.Name] = data
	}
	if err := json.Unmarshal(files[manifestName], &m); err != nil || m.Format != manifestFormat {
		return m, nil, errors.New("not a cs2opt data backup")
	}
	delete(files, manifestName)
	if m.Schema > store.SchemaVersion {
		return m, nil, fmt.Errorf("%w (schema %d)", store.ErrNewerSchema, m.Schema)
	}
	if len(files) != len(m.Files) {
		return m, nil, errors.New("file list does not match the manifest")
	}
	for n, d := range files {
		if m.Files[n] != hash(d) {
			return m, nil, fmt.Errorf("%s failed its SHA-256 check", n)
		}
	}
	return m, files, nil
}

// safeName accepts only relative paths below one of dataItems.
func safeName(n string) error {
	if n == manifestName {
		return nil
	}
	if n == "" || strings.ContainsAny(n, `\:`) || path.IsAbs(n) || path.Clean(n) != n || !filepath.IsLocal(filepath.FromSlash(n)) {
		return fmt.Errorf("unsafe path %q in the backup", n)
	}
	top, _, _ := strings.Cut(n, "/")
	for _, i := range dataItems {
		if top == i {
			return nil
		}
	}
	return fmt.Errorf("unexpected path %q in the backup", n)
}

// restoreFiles swaps the backup's items in. Files are written to a staging
// folder first; existing items are moved to keep, and moved back if a swap
// fails.
func restoreFiles(root string, files map[string][]byte, keep string) error {
	stage, err := os.MkdirTemp(root, ".restore-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	tops := map[string]bool{}
	for n, d := range files {
		p := filepath.Join(stage, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := core.AtomicWrite(p, d); err != nil {
			return err
		}
		top, _, _ := strings.Cut(n, "/")
		tops[top] = true
	}
	if err := os.MkdirAll(keep, 0o755); err != nil {
		return err
	}
	var items []string
	for t := range tops {
		items = append(items, t)
	}
	sort.Strings(items)
	type move struct{ from, to string }
	var done []move
	step := func(from, to string) error {
		if err := os.Rename(from, to); err != nil {
			return err
		}
		done = append(done, move{from, to})
		return nil
	}
	for _, t := range items {
		live := filepath.Join(root, t)
		var err error
		if _, serr := os.Lstat(live); serr == nil {
			err = step(live, filepath.Join(keep, t))
		}
		if err == nil {
			err = step(filepath.Join(stage, t), live)
		}
		if err != nil {
			for i := len(done) - 1; i >= 0; i-- {
				err = errors.Join(err, os.Rename(done[i].to, done[i].from))
			}
			return fmt.Errorf("restore failed, the previous data was put back: %w", err)
		}
	}
	return nil
}

func runDataRestore(c *cli.Ctx, args []string) error {
	fs := c.Flags("data restore", "Usage: cs2opt data restore FILE.zip --apply\nThe archive is verified completely before anything is replaced.")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("%w: data restore FILE.zip", cli.ErrUsage)
	}
	b, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	m, files, err := readBackup(b)
	if err != nil {
		return fmt.Errorf("%s: %w — nothing was changed", fs.Arg(0), err)
	}
	c.UI.Info("backup from %s, cs2opt %s, %d file(s), all hashes verified", m.Created.Local().Format("2006-01-02 15:04"), m.Version, len(files))
	ok, err := confirmOwn(c, "replace history, benchmarks, profiles, reports and settings with this backup")
	if err != nil {
		return err
	}
	out := map[string]any{"restored": false, "files": len(files)}
	if ok {
		if err := os.MkdirAll(c.Paths.Data, 0o755); err != nil {
			return err
		}
		keep := filepath.Join(c.Paths.Data, "replaced-"+time.Now().Format("20060102-150405.000"))
		if err := restoreFiles(c.Paths.Data, files, keep); err != nil {
			return err
		}
		out["restored"], out["previousData"] = true, keep
		c.UI.OK("restored; the previous data is in %s", keep)
	}
	return c.Emit(out, nil)
}
