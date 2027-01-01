package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	files "github.com/Zazzop/Zazzop-CS2-optimizations/engine"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// bundle is the content of the embedded engine: slash paths and SHA-256 sums.
type bundle struct {
	fsys  fs.FS
	names []string
	sums  map[string][32]byte
	id    string // names the folder: another content gets another folder
}

func newBundle(fsys fs.FS) (*bundle, error) {
	b := &bundle{fsys: fsys, sums: map[string][32]byte{}}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		b.names = append(b.names, p)
		b.sums[p] = sha256.Sum256(data)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(b.names)
	h := sha256.New()
	for _, n := range b.names {
		sum := b.sums[n]
		fmt.Fprintf(h, "%s\x00%x\n", n, sum)
	}
	b.id = hex.EncodeToString(h.Sum(nil))[:16]
	return b, nil
}

var embedded = sync.OnceValues(func() (*bundle, error) { return newBundle(files.Files) })

// tree is an unpacked engine whose files are open. Nobody can change, replace
// or delete one of them until it is closed, so what was checked is what runs.
type tree struct {
	dir   string
	files []*os.File
}

func (t *tree) Close() {
	for _, f := range t.files {
		_ = f.Close()
	}
	t.files = nil
}

// openLocked opens a file for reading and refuses writers and deletion.
func openLocked(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	// OPEN_REPARSE_POINT: a link is opened itself, and its content does not match.
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// open locks and checks every file below dir. A file too many counts as well:
// the engine loads every script it finds in its folders.
func (b *bundle) open(dir string) (*tree, error) {
	t := &tree{dir: dir}
	ok := false
	defer func() {
		if !ok {
			t.Close()
		}
	}()
	for _, n := range b.names {
		f, err := openLocked(filepath.Join(dir, filepath.FromSlash(n)))
		if err != nil {
			return nil, err
		}
		t.files = append(t.files, f)
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return nil, err
		}
		if [32]byte(h.Sum(nil)) != b.sums[n] {
			return nil, fmt.Errorf("%s was changed", f.Name())
		}
	}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return fmt.Errorf("%s is a link", p)
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if _, known := b.sums[filepath.ToSlash(rel)]; !known {
			return fmt.Errorf("%s does not belong to the engine", p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	ok = true
	return t, nil
}

// write unpacks into a new folder next to dir and renames it, so that another
// cs2opt that starts now never sees half an engine.
func (b *bundle) write(dir string) error {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, "new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, n := range b.names {
		data, err := fs.ReadFile(b.fsys, n)
		if err != nil {
			return err
		}
		p := filepath.Join(tmp, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			return err
		}
	}
	return os.Rename(tmp, dir)
}

var unpackMu sync.Mutex

// unpack returns the checked and locked engine. With administrator rights it
// lies below the admin-only state folder, next to the rollback journal: a
// script that runs as administrator must not be one that any program of the
// user can write to. Without them it lies in the user's own data folder.
func unpack(c *cli.Ctx) (*tree, error) {
	b, err := embedded()
	if err != nil {
		return nil, fmt.Errorf("the built-in Windows engine cannot be read: %w", err)
	}
	unpackMu.Lock()
	defer unpackMu.Unlock()
	base := c.Paths.Data
	if c.Elevated {
		// Opening the journal creates, checks and locks the state folder.
		if _, err := c.Journal(); err != nil {
			return nil, err
		}
		base = c.Paths.State
	}
	root := filepath.Join(base, "engine")
	dir := filepath.Join(root, b.id)
	open := func() (*tree, error) {
		t, err := b.open(dir)
		if err != nil || !c.Elevated {
			return t, err
		}
		for _, p := range append([]string{root, dir}, t.names()...) {
			if trusted, err := journal.OwnerTrusted(p); err != nil || !trusted {
				t.Close()
				return nil, fmt.Errorf("%s does not belong to Administrators", p)
			}
		}
		return t, nil
	}
	t, err := open()
	if err == nil {
		return t, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		c.UI.Warn("the unpacked Windows engine was damaged or changed (%v); it is unpacked again", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		return nil, fmt.Errorf("the unpacked Windows engine is not usable and cannot be replaced: %w. Close other cs2opt windows and delete %s", err, dir)
	}
	// Rename fails when another cs2opt was faster: then its copy is checked.
	werr := b.write(dir)
	if c.Elevated {
		// The files belong to the account that made them, which could then change
		// their permissions without administrator rights.
		_, _ = c.Run.Run(c, "icacls.exe", root, "/setowner", "*S-1-5-32-544", "/T", "/C", "/Q")
	}
	if t, err = open(); err != nil {
		return nil, fmt.Errorf("the Windows engine cannot be unpacked to %s: %w", dir, errors.Join(werr, err))
	}
	removeOld(root, b.id)
	return t, nil
}

func (t *tree) names() []string {
	var out []string
	for _, f := range t.files {
		out = append(out, f.Name())
	}
	return out
}

// removeOld deletes the engines of other versions. One that is in use stays,
// because its files are open; a recent one may be about to be used.
func removeOld(root, keep string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !e.IsDir() || strings.EqualFold(e.Name(), keep) || time.Since(info.ModTime()) < 24*time.Hour {
			continue
		}
		_ = os.RemoveAll(filepath.Join(root, e.Name()))
	}
}
