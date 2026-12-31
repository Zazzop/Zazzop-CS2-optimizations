package cs2

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// Applied configs live in one file of our own, and autoexec.cfg gets one
// marked block that runs it. Every other byte of autoexec.cfg stays as it is.
const (
	managedName = "cs2opt_config"
	managedFile = managedName + ".cfg"
	itemMark    = "// item: "
	blockStart  = "// >>> cs2opt config >>> (written by cs2opt, undo: cs2opt cs2 config remove --all)"
	blockEnd    = "// <<< cs2opt config <<<"
)

// buildManaged writes the managed file for the given entries.
func buildManaged(items []ConfigItem) []byte {
	if len(items) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("// Written by cs2opt and replaced on the next apply: your own settings belong in autoexec.cfg.\n")
	for _, it := range items {
		fmt.Fprintf(&b, "\n%s%s\n", itemMark, it.ID)
		if it.Source != "" && !it.Own {
			fmt.Fprintf(&b, "// source: %s (%s)\n", it.Source, it.Date)
		}
		for _, s := range it.settings {
			b.WriteString(s.line() + "\n")
		}
	}
	return []byte(b.String())
}

// managedItems returns the ids in the managed file.
func managedItems(gameCfgDir string) []string {
	b, err := os.ReadFile(filepath.Join(gameCfgDir, managedFile))
	if err != nil {
		return nil
	}
	var ids []string
	for _, l := range strings.Split(string(b), "\n") {
		if id, ok := strings.CutPrefix(strings.TrimSpace(l), strings.TrimSpace(itemMark)); ok {
			ids = append(ids, strings.TrimSpace(id))
		}
	}
	return ids
}

// combineItems adds new entries to the ones already applied. An entry
// replaces the older one of its kind, and a whole config also replaces a
// crosshair or weapon position chosen before.
func combineItems(have, add []ConfigItem) []ConfigItem {
	out := slices.Clone(have)
	for _, n := range add {
		out = slices.DeleteFunc(out, func(o ConfigItem) bool {
			return o.ID == n.ID || o.Kind == n.Kind || n.Kind == "config" && (o.Kind == "crosshair" || o.Kind == "viewmodel")
		})
		out = append(out, n)
	}
	slices.SortStableFunc(out, func(a, b ConfigItem) int {
		return slices.Index(configKinds, a.Kind) - slices.Index(configKinds, b.Kind)
	})
	return out
}

var errUTF16 = errors.New("autoexec.cfg is saved as UTF-16, which CS2 cannot read. Save it as UTF-8 first")

// withExecBlock returns autoexec.cfg with the block at its end, so that the
// applied config wins over older lines. Without the block the text comes back
// byte for byte: see withoutExecBlock.
func withExecBlock(text []byte) ([]byte, error) {
	if bytes.HasPrefix(text, []byte{0xFF, 0xFE}) || bytes.HasPrefix(text, []byte{0xFE, 0xFF}) {
		return nil, errUTF16
	}
	if _, _, ok := execBlock(text); ok {
		return text, nil
	}
	eol := "\r\n"
	if len(text) > 0 && !bytes.Contains(text, []byte("\r\n")) {
		eol = "\n"
	}
	// A block without a line break at its end marks a file that had none.
	if len(text) > 0 && !bytes.HasSuffix(text, []byte("\n")) {
		return slices.Concat(text, []byte(eol+blockText(eol))), nil
	}
	return slices.Concat(text, []byte(blockText(eol)+eol)), nil
}

func blockText(eol string) string {
	return blockStart + eol + "exec " + managedName + eol + blockEnd
}

// withoutExecBlock removes the block and nothing else.
func withoutExecBlock(text []byte) []byte {
	from, to, ok := execBlock(text)
	if !ok {
		return text
	}
	return slices.Concat(text[:from], text[to:])
}

// execBlock finds the block, including the line break that came with it. Only
// an unchanged block counts: with other lines inside, removing it could take
// lines of the user with it.
func execBlock(text []byte) (from, to int, ok bool) {
	for _, eol := range []string{"\r\n", "\n"} {
		block := []byte(blockText(eol))
		for pos := 0; ; {
			i := bytes.Index(text[pos:], block)
			if i < 0 {
				break
			}
			from, to = pos+i, pos+i+len(block)
			rest := text[to:]
			atStart := from == 0 || text[from-1] == '\n'
			switch {
			case atStart && bytes.HasPrefix(rest, []byte("\r\n")):
				return from, to + 2, true
			case atStart && bytes.HasPrefix(rest, []byte("\n")):
				return from, to + 1, true
			case atStart && len(rest) == 0:
				before := bytes.TrimSuffix(bytes.TrimSuffix(text[:from], []byte("\n")), []byte("\r"))
				return len(before), to, true
			}
			pos = to
		}
	}
	return 0, 0, false
}

// ---------------------------------------------------------------- allowed files

// shippedCfg reports files that belong to the game. They are never saved or
// written: Steam restores them, and older copies could break the game.
func shippedCfg(name string) bool {
	name = strings.ToLower(name)
	for _, p := range []string{"gamemode_", "machine_convars_default", "user_keys_default", "user_keys_dev_default"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return slices.Contains([]string{"server.cfg", "server_default.cfg", "perftest.cfg"}, name)
}

// isUserGameCfg allows the configs of the user below the cfg folder of an
// installed CS2, which only 'cs2 config' writes and restores.
func isUserGameCfg(path string) bool {
	p := strings.ToLower(filepath.Clean(path))
	i := strings.Index(p, `\steamapps\common\`)
	j := strings.Index(p, `\game\csgo\cfg\`)
	if i < 0 || j < i || filepath.Ext(p) != ".cfg" || strings.Contains(p[2:], ":") {
		return false
	}
	return !shippedCfg(filepath.Base(p))
}

// ---------------------------------------------------------------- deleting a file

// kindFileDelete removes one small file that cs2opt itself wrote. The content
// is kept in the journal entry.
const kindFileDelete = "cs2-file-delete"

type deletedFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Data   []byte `json:"data,omitempty"`
}

type deleteHandler struct{}

func (deleteHandler) Validate(e *journal.Entry) error {
	var b deletedFile
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return err
	}
	p := strings.ToLower(filepath.Clean(b.Path))
	name := filepath.Base(p)
	if !filepath.IsAbs(p) || strings.Contains(b.Path, "..") || !strings.HasSuffix(filepath.Dir(p), `\game\csgo\cfg`) || (name != managedFile && name != gsiFileName) {
		return fmt.Errorf("file %s was not written by cs2opt", b.Path)
	}
	if hashOf(b.Data) != b.SHA256 {
		return errors.New("the saved content failed its SHA-256 check")
	}
	return nil
}

// Revert writes the file back. A newer file at the same place is kept in the
// session folder first.
func (deleteHandler) Revert(_ context.Context, env journal.Env, e *journal.Entry) error {
	var b deletedFile
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return err
	}
	cur, err := os.ReadFile(b.Path)
	switch {
	case err == nil && bytes.Equal(cur, b.Data):
		return nil
	case err == nil:
		if err := os.MkdirAll(env.Dir, 0o700); err != nil {
			return err
		}
		keep := "before-rollback-" + time.Now().Format("20060102-150405.000") + "-" + filepath.Base(b.Path)
		if err := os.WriteFile(filepath.Join(env.Dir, keep), cur, 0o600); err != nil {
			return err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	return core.AtomicWrite(b.Path, b.Data)
}

// Current implements journal.Inspector.
func (deleteHandler) Current(_ context.Context, _ journal.Env, e *journal.Entry) (any, error) {
	var b deletedFile
	if err := json.Unmarshal(e.Before, &b); err != nil {
		return nil, err
	}
	cur, err := os.ReadFile(b.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{"path": b.Path, "sha256": ""}, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]string{"path": b.Path, "sha256": hashOf(cur)}, nil
}

// deleteFile removes a file cs2opt wrote, through the journal.
func deleteFile(ctx context.Context, ss *journal.Session, path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return ss.Do(ctx, kindFileDelete, path, deletedFile{Path: path, SHA256: hashOf(data), Data: data},
		deletedFile{Path: path}, func() error { return os.Remove(path) })
}

func hashOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func init() {
	journal.AllowFile(isUserGameCfg)
	journal.Register(kindFileDelete, deleteHandler{})
}
