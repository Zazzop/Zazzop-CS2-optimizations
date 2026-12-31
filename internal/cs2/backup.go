package cs2

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/steam"
)

// A config backup is a copy of every CS2 setting file of every Steam account
// on this PC and of the user's own .cfg files, in Data\cs2-backups\<id>.
// CS2 saves what an applied config sets, so undoing the files alone does not
// bring the old values back. This does.

const (
	backupManifest = "backup.json"
	maxBackupFile  = 4 << 20
	maxBackupFiles = 2000
	maxCfgDepth    = 5
	keepAuto       = 10 // automatic backups kept; the user's own are never removed
)

var backupIDRe = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}(-[0-9]{1,3})?$`)

var errNoSettingFiles = errors.New("there are no CS2 setting files yet: start CS2 once")

type backupFile struct {
	Account string `json:"account,omitempty"` // Steam account id; empty = game\csgo\cfg
	Rel     string `json:"rel"`               // path below that folder
	Stored  string `json:"stored"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
}

type configBackup struct {
	ID       string       `json:"id"`
	Created  time.Time    `json:"created"`
	Note     string       `json:"note,omitempty"`
	Auto     bool         `json:"auto"`
	Version  string       `json:"version"`
	CS2Build string       `json:"cs2Build,omitempty"`
	Files    []backupFile `json:"files"`
}

func backupRoot(c *cli.Ctx) string { return filepath.Join(c.Paths.Data, "cs2-backups") }

// userFiles lists what a backup contains. Links are not followed: they could
// lead out of the folder.
func userFiles(in *steam.Install) ([]backupFile, error) {
	var out []backupFile
	for _, u := range in.Users {
		ents, err := os.ReadDir(u.CfgDir)
		if err != nil {
			continue // CS2 never ran with this account
		}
		for _, e := range ents {
			if e.Type().IsRegular() && steam.IsManagedFile(filepath.Join(u.CfgDir, e.Name())) {
				out = append(out, backupFile{Account: u.AccountID, Rel: e.Name()})
			}
		}
	}
	if in.GameCfgDir == "" {
		return out, nil
	}
	err := filepath.WalkDir(in.GameCfgDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == in.GameCfgDir && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return err
		}
		rel, _ := filepath.Rel(in.GameCfgDir, p)
		if d.IsDir() {
			if strings.Count(rel, `\`) >= maxCfgDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && strings.EqualFold(filepath.Ext(p), ".cfg") && !shippedCfg(d.Name()) {
			out = append(out, backupFile{Rel: rel})
		}
		return nil
	})
	if len(out) > maxBackupFiles {
		return nil, fmt.Errorf("%d config files are more than a backup takes (%d)", len(out), maxBackupFiles)
	}
	return out, err
}

// target is where a file of a backup belongs in this installation. The
// backup folder is writable by the user, so nothing in it is trusted to name
// a place outside the two config folders.
func (f backupFile) target(in *steam.Install) (string, error) {
	if !filepath.IsLocal(f.Rel) || strings.Contains(f.Rel, ":") {
		return "", fmt.Errorf("%q is not a path inside the config folder", f.Rel)
	}
	if f.Account == "" {
		if in.GameCfgDir == "" {
			return "", errors.New("CS2 is not installed")
		}
		p := filepath.Join(in.GameCfgDir, f.Rel)
		if !isUserGameCfg(p) {
			return "", fmt.Errorf("%s is not a config of the user", f.Rel)
		}
		return p, nil
	}
	for _, u := range in.Users {
		if u.AccountID == f.Account {
			p := filepath.Join(u.CfgDir, f.Rel)
			if !steam.IsManagedFile(p) || filepath.Base(f.Rel) != f.Rel {
				return "", fmt.Errorf("%s is not a CS2 setting file", f.Rel)
			}
			return p, nil
		}
	}
	return "", fmt.Errorf("the Steam account %s is not on this PC", f.Account)
}

// createBackup copies the setting files. The folder gets its final name only
// when it is complete.
func createBackup(c *cli.Ctx, in *steam.Install, note string, auto bool) (configBackup, error) {
	b := configBackup{Created: time.Now(), Note: note, Auto: auto, Version: core.Version, CS2Build: in.BuildID}
	files, err := userFiles(in)
	if err != nil {
		return b, err
	}
	if len(files) == 0 {
		return b, errNoSettingFiles
	}
	root := backupRoot(c)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return b, err
	}
	base := b.Created.Format("20060102-150405")
	b.ID = base
	for n := 2; ; n++ {
		if _, err := os.Stat(filepath.Join(root, b.ID)); errors.Is(err, fs.ErrNotExist) {
			break
		}
		b.ID = fmt.Sprintf("%s-%d", base, n)
	}
	part := filepath.Join(root, b.ID+".part")
	if err := os.RemoveAll(part); err != nil {
		return b, err
	}
	if err := os.MkdirAll(part, 0o755); err != nil {
		return b, err
	}
	done := false
	defer func() {
		if !done {
			_ = os.RemoveAll(part)
		}
	}()
	for i, f := range files {
		src, err := f.target(in)
		if err != nil {
			return b, err
		}
		if st, err := os.Stat(src); err != nil {
			return b, err
		} else if st.Size() > maxBackupFile {
			return b, fmt.Errorf("%s is larger than a config file can be", src)
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return b, err
		}
		f.Stored = fmt.Sprintf("%04d-%s", i+1, filepath.Base(f.Rel))
		f.SHA256, f.Size = hashOf(data), int64(len(data))
		if err := core.AtomicWrite(filepath.Join(part, f.Stored), data); err != nil {
			return b, err
		}
		b.Files = append(b.Files, f)
	}
	if err := core.WriteJSONFile(filepath.Join(part, backupManifest), b); err != nil {
		return b, err
	}
	if err := os.Rename(part, filepath.Join(root, b.ID)); err != nil {
		return b, err
	}
	done = true
	if auto {
		pruneAuto(c)
	}
	return b, nil
}

// pruneAuto removes the oldest automatic backups.
func pruneAuto(c *cli.Ctx) {
	all, _ := listBackups(c)
	n := 0
	for _, b := range all {
		if !b.Auto {
			continue
		}
		if n++; n > keepAuto {
			_ = os.RemoveAll(filepath.Join(backupRoot(c), b.ID))
		}
	}
}

func loadBackup(c *cli.Ctx, id string) (configBackup, error) {
	var b configBackup
	if !backupIDRe.MatchString(id) {
		return b, fmt.Errorf("%w: %q is not a backup id (see 'cs2opt cs2 config backups')", cli.ErrUsage, id)
	}
	raw, err := os.ReadFile(filepath.Join(backupRoot(c), id, backupManifest))
	if errors.Is(err, fs.ErrNotExist) {
		return b, fmt.Errorf("%w: there is no backup %s (see 'cs2opt cs2 config backups')", cli.ErrUsage, id)
	}
	if err != nil {
		return b, err
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		return b, fmt.Errorf("backup %s: %w", id, err)
	}
	if b.ID != id {
		return b, fmt.Errorf("backup %s: its list of files belongs to another backup", id)
	}
	return b, nil
}

// listBackups returns the backups, newest first, and the unreadable ones.
func listBackups(c *cli.Ctx) ([]configBackup, []string) {
	ents, _ := os.ReadDir(backupRoot(c))
	var out []configBackup
	var bad []string
	for _, e := range ents {
		if !e.IsDir() || !backupIDRe.MatchString(e.Name()) {
			continue
		}
		b, err := loadBackup(c, e.Name())
		if err != nil {
			bad = append(bad, err.Error())
			continue
		}
		out = append(out, b)
	}
	slices.SortFunc(out, func(x, y configBackup) int { return y.Created.Compare(x.Created) })
	return out, bad
}

// read returns the content of one file after checking its hash.
func (b configBackup) read(c *cli.Ctx, f backupFile) ([]byte, error) {
	if filepath.Base(f.Stored) != f.Stored || !filepath.IsLocal(f.Stored) {
		return nil, fmt.Errorf("backup %s: invalid file name %q", b.ID, f.Stored)
	}
	data, err := os.ReadFile(filepath.Join(backupRoot(c), b.ID, f.Stored))
	if err != nil {
		return nil, fmt.Errorf("backup %s is not complete: %w", b.ID, err)
	}
	if hashOf(data) != f.SHA256 {
		return nil, fmt.Errorf("backup %s: %s was changed after the backup (SHA-256 check failed)", b.ID, f.Rel)
	}
	return data, nil
}

func (b configBackup) check(c *cli.Ctx) error {
	for _, f := range b.Files {
		if _, err := b.read(c, f); err != nil {
			return err
		}
	}
	return nil
}
