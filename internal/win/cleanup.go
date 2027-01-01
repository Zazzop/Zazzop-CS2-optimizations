package win

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

const kindCleanup = "cleanup"

type cleanCat struct {
	ID, Title string
	Roots     func() []string
	Pattern   string // non-empty: only top-level files matching this glob
	MinAge    time.Duration
	Default   bool
	Special   string // "do" or "wucleanup"
	Warning   string
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func localAppData() string {
	return env("LOCALAPPDATA", filepath.Join(env("USERPROFILE", `C:\Users\Default`), `AppData\Local`))
}

var cleanCats = []cleanCat{
	{ID: "temp", Title: "User temp files", Default: true, MinAge: 24 * time.Hour,
		Roots: func() []string { return []string{os.TempDir()} }},
	{ID: "wintemp", Title: "Windows temp files", Default: true, MinAge: 24 * time.Hour,
		Roots: func() []string { return []string{filepath.Join(env("SystemRoot", `C:\Windows`), "Temp")} }},
	{ID: "wer", Title: "Windows Error Reporting archives/queue", Default: true,
		Roots: func() []string {
			pd := env("ProgramData", `C:\ProgramData`)
			la := localAppData()
			return []string{filepath.Join(pd, `Microsoft\Windows\WER\ReportArchive`), filepath.Join(pd, `Microsoft\Windows\WER\ReportQueue`),
				filepath.Join(pd, `Microsoft\Windows\WER\Temp`), filepath.Join(la, `Microsoft\Windows\WER\ReportArchive`),
				filepath.Join(la, `Microsoft\Windows\WER\ReportQueue`)}
		}},
	{ID: "thumbs", Title: "Explorer thumbnail cache", Default: true, Pattern: "thumbcache_*.db",
		Roots:   func() []string { return []string{filepath.Join(localAppData(), `Microsoft\Windows\Explorer`)} },
		Warning: "files in use by Explorer are skipped"},
	{ID: "dxcache", Title: "DirectX / GPU driver shader caches",
		Roots: func() []string {
			la := localAppData()
			return []string{filepath.Join(la, "D3DSCache"), filepath.Join(la, `NVIDIA\DXCache`), filepath.Join(la, `NVIDIA\GLCache`),
				filepath.Join(la, `AMD\DxCache`), filepath.Join(la, `AMD\DxcCache`), filepath.Join(la, `AMD\VkCache`), filepath.Join(la, `Intel\ShaderCache`)}
		},
		Warning: "NOT a performance tweak: CS2 recompiles shaders afterwards (stutter in the first matches). Only useful after a GPU/driver change or a corrupt cache."},
	{ID: "do", Title: "Delivery Optimization cache", Special: "do",
		Roots: func() []string {
			return []string{filepath.Join(env("SystemRoot", `C:\Windows`), `ServiceProfiles\NetworkService\AppData\Local\Microsoft\Windows\DeliveryOptimization\Cache`)}
		},
		Warning: "deleted through Delete-DeliveryOptimizationCache (never by hand)"},
	{ID: "wucleanup", Title: "Windows Update component store cleanup", Special: "wucleanup",
		Roots:   func() []string { return nil },
		Warning: "DISM /StartComponentCleanup (no /ResetBase, so installed updates stay uninstallable); takes minutes"},
}

// unsafeTemp explains why a temp folder must not be swept ("" = fine). %TEMP%
// is user-configurable: when it points to a drive root (common with RAM disks)
// or to a folder that holds the user profile, Windows or programs, a sweep
// would delete personal files, not temporary ones.
func unsafeTemp(root string) string {
	root = filepath.Clean(root)
	if !filepath.IsAbs(root) {
		return "not an absolute path"
	}
	if filepath.Dir(root) == root {
		return "it is a drive root"
	}
	for _, k := range []string{"USERPROFILE", "APPDATA", "LOCALAPPDATA", "PUBLIC", "SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
		p := os.Getenv(k)
		if p == "" {
			continue
		}
		if p = filepath.Clean(p); strings.EqualFold(p, root) || within(strings.ToLower(root), strings.ToLower(p)) {
			return "it contains " + p
		}
	}
	if p := os.Getenv("USERPROFILE"); p != "" {
		for _, d := range []string{"Desktop", "Documents", "Downloads", "Pictures", "Videos", "Music"} {
			if strings.EqualFold(filepath.Join(p, d), root) {
				return "it is your " + d + " folder"
			}
		}
	}
	return ""
}

// CleanStat is the scan/delete outcome for one category.
type CleanStat struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Roots   []string `json:"roots"`
	Files   int      `json:"files"`
	Bytes   uint64   `json:"bytes"`
	Skipped int      `json:"skipped"`
	Freed   uint64   `json:"freed"`
	Note    string   `json:"note,omitempty"`
	Failed  string   `json:"error,omitempty"`
}

// CleanReport is the result of `windows cleanup`.
type CleanReport struct {
	Categories []CleanStat `json:"categories"`
	Total      uint64      `json:"totalBytes"`
	Freed      uint64      `json:"freedBytes"`
	Applied    bool        `json:"applied"`
	Cancelled  bool        `json:"cancelled,omitempty"`
	Elapsed    string      `json:"elapsed,omitempty"`
}

func (r CleanReport) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, c := range r.Categories {
		rows = append(rows, []string{c.ID, c.Title, fmt.Sprint(c.Files), fmt.Sprint(c.Bytes), fmt.Sprint(c.Freed), fmt.Sprint(c.Skipped), c.Note})
	}
	return []string{"id", "title", "files", "bytes", "freed", "skipped", "note"}, rows
}

// reparseCheck is swapped in tests on non-Windows file systems (never in practice).
var reparseCheck = isReparse

// within reports whether p is inside root (never equal to it).
func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

// unsafeRoot refuses cleanup roots that cannot be a temp or cache folder.
// %TEMP% is an environment variable: a user or an installer can point it at
// D:\ or at Documents, and everything older than a day in there would go.
// path must already be resolved. "" means the root is acceptable.
func unsafeRoot(path string, needTemp bool) string {
	p := strings.ToUpper(filepath.Clean(path))
	vol := strings.ToUpper(filepath.VolumeName(p))
	if !filepath.IsAbs(p) || strings.HasPrefix(vol, `\\`) || strings.TrimRight(p, `\`) == vol {
		return "not a folder on a local drive"
	}
	for _, v := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "ProgramData", "USERPROFILE", "PUBLIC", "LOCALAPPDATA", "APPDATA"} {
		k := os.Getenv(v)
		if k == "" {
			continue
		}
		k = strings.ToUpper(longPath(filepath.Clean(k)))
		if p == k || strings.HasPrefix(k, p+`\`) {
			return "it is or contains the " + v + " folder"
		}
	}
	if needTemp {
		for _, part := range strings.Split(p[len(vol):], `\`) {
			if part == "TEMP" || part == "TMP" {
				return ""
			}
		}
		return "no part of its path is named Temp or Tmp"
	}
	return ""
}

// sameTail reports whether two paths end in the same two folder names. The
// resolved path of an opened root must still look like the root that was
// asked for; otherwise the folder was swapped for a link in the meantime.
func sameTail(a, b string) bool {
	tail := func(p string) string {
		parts := strings.Split(strings.ToUpper(filepath.Clean(p)), `\`)
		return strings.Join(parts[max(1, len(parts)-2):], `\`)
	}
	return tail(a) == tail(b)
}

// Sweep scans (and with del=true deletes) files under root. It never follows
// or deletes reparse points (symlinks/junctions), never leaves root, skips
// files newer than minAge and silently skips locked files.
func Sweep(root, pattern string, minAge time.Duration, now time.Time, del bool, st *CleanStat) {
	sweep(context.Background(), root, pattern, minAge, now, del, st)
}

// sweep is Sweep with cancellation between files. All directory reads and
// deletes go through os.Root, which resolves every path component relative
// to the opened root handle and refuses links that lead outside. cs2opt runs
// elevated here while %TEMP% is writable by every program of the user, so a
// folder could otherwise be swapped for a junction between check and delete.
func sweep(ctx context.Context, root, pattern string, minAge time.Duration, now time.Time, del bool, st *CleanStat) {
	root = longPath(filepath.Clean(root))
	fi, err := os.Lstat(root)
	if err != nil || !fi.IsDir() || reparseCheck(root) {
		return
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		st.Skipped++
		return
	}
	defer r.Close()
	refuse := func(why string) {
		st.Skipped++
		st.Note = strings.TrimPrefix(st.Note+"; refused "+root+": "+why, "; ")
	}
	top, err := r.Open(".")
	if err != nil {
		st.Skipped++
		return
	}
	real, err := finalPath(top)
	top.Close()
	if err != nil {
		refuse("cannot resolve its real path")
		return
	}
	if !sameTail(real, root) {
		refuse("it leads to " + real)
		return
	}
	if why := unsafeRoot(real, st.ID == "temp" || st.ID == "wintemp"); why != "" {
		refuse(why)
		return
	}
	var walk func(rel string, depth int)
	walk = func(rel string, depth int) {
		if depth > 64 || ctx.Err() != nil {
			return
		}
		d, err := r.Open(rel)
		if err != nil {
			st.Skipped++
			return
		}
		ents, err := d.ReadDir(-1)
		d.Close()
		if err != nil {
			st.Skipped++
			return
		}
		for _, e := range ents {
			if ctx.Err() != nil {
				return
			}
			child := filepath.Join(rel, e.Name())
			full := filepath.Join(root, child)
			if !within(root, full) {
				continue
			}
			if reparseCheck(full) || e.Type()&os.ModeSymlink != 0 {
				st.Skipped++
				continue
			}
			if e.IsDir() {
				if pattern != "" {
					continue
				}
				walk(child, depth+1)
				if del {
					_ = r.Remove(child) // only succeeds when empty
				}
				continue
			}
			if pattern != "" {
				if ok, _ := filepath.Match(strings.ToLower(pattern), strings.ToLower(e.Name())); !ok {
					continue
				}
			}
			info, err := e.Info()
			if err != nil {
				st.Skipped++
				continue
			}
			if minAge > 0 && now.Sub(info.ModTime()) < minAge {
				continue
			}
			size := uint64(info.Size())
			st.Files++
			st.Bytes += size
			if del {
				if err := r.Remove(child); err != nil {
					st.Skipped++
				} else {
					st.Freed += size
				}
			}
		}
	}
	walk(".", 0)
}

type cleanupHandler struct{}

func (cleanupHandler) Validate(e *journal.Entry) error {
	for _, c := range cleanCats {
		if e.Target == "cleanup "+c.ID {
			return nil
		}
	}
	return errors.New("unknown cleanup category")
}

func (cleanupHandler) Revert(_ context.Context, _ journal.Env, e *journal.Entry) error {
	if e.Target == "cleanup wucleanup" && (e.State == journal.Pending || e.State == journal.Failed) && !strings.Contains(e.Error, core.ErrNotFound.Error()) {
		return errors.New("the component cleanup did not finish; superseded update files already removed stay removed, installed updates keep working. Run it again to finish: cs2opt windows cleanup --categories wucleanup --apply")
	}
	if failedApply(e) {
		return nil
	}
	return journal.CannotUndo("deleted temporary/cache files cannot be restored (they are regenerated by Windows/apps as needed)")
}

func runCleanup(c *cli.Ctx, args []string) error {
	var ids []string
	for _, cc := range cleanCats {
		ids = append(ids, cc.ID)
	}
	fs := c.Flags("windows cleanup", "Size report by default; deletes with --apply. Categories: "+strings.Join(ids, ",")+
		"\nDefault: temp,wintemp,wer,thumbs. dxcache, do and wucleanup are opt-in. Downloads and the Recycle Bin are never touched.\n"+
		"Ctrl+C stops between two files; deleted files stay deleted and the command can be repeated.")
	cats := fs.String("categories", "temp,wintemp,wer,thumbs", "comma-separated categories")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	var sel []cleanCat
	for _, id := range splitList(*cats) {
		found := false
		for _, cc := range cleanCats {
			if strings.EqualFold(cc.ID, id) {
				sel = append(sel, cc)
				found = true
			}
		}
		if !found {
			return fmt.Errorf("%w: unknown category %q (valid: %s)", cli.ErrUsage, id, strings.Join(ids, ","))
		}
	}
	now := time.Now()
	rep := CleanReport{}
	plan := cli.Plan{Title: "Disk cleanup", PerUserProfile: true}
	var warns []string
	for _, cc := range sel {
		st := CleanStat{ID: cc.ID, Title: cc.Title, Roots: cc.Roots()}
		if cc.ID == "temp" {
			if why := unsafeTemp(st.Roots[0]); why != "" {
				c.UI.Warn("temp: not cleaning %s: %s. Point the TEMP variable to a folder of its own first", st.Roots[0], why)
				st.Note, st.Roots = "skipped: "+why, nil
			}
		}
		switch cc.Special {
		case "wucleanup":
			st.Note = "size not measured (use DISM /AnalyzeComponentStore)"
		default:
			for _, r := range st.Roots {
				sweep(c, r, cc.Pattern, cc.MinAge, now, false, &st)
			}
			if c.Err() != nil {
				return cli.ErrCancelled
			}
			if !c.Elevated && (cc.ID == "wintemp" || cc.ID == "wer" || cc.ID == "do") {
				st.Note = strings.TrimPrefix(st.Note+"; partial size (some folders need administrator rights to read)", "; ")
			}
		}
		if cc.Warning != "" {
			warns = append(warns, cc.ID+": "+cc.Warning)
		}
		rep.Total += st.Bytes
		rep.Categories = append(rep.Categories, st)
		if st.Bytes > 0 || cc.Special != "" {
			plan.Changes = append(plan.Changes, cli.Change{Target: cc.Title, From: human(st.Bytes), To: "deleted", Note: st.Note})
		}
	}
	plan.Warning = strings.Join(warns, "\n")
	if !c.Opts.Apply {
		if err := emitClean(c, rep); err != nil {
			return err
		}
		for _, w := range warns {
			c.UI.Warn("%s", w)
		}
		c.UI.Info("size report only — nothing deleted. Re-run with --apply (administrator) to delete.")
		return nil
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	start := time.Now()
	for i, cc := range sel {
		st := &rep.Categories[i]
		if c.Err() != nil {
			st.Note = strings.TrimPrefix(st.Note+"; not started (stopped by the user)", "; ")
			continue
		}
		if cc.Special == "" && len(st.Roots) == 0 {
			continue // skipped above
		}
		err := ss.Do(c, kindCleanup, "cleanup "+cc.ID, map[string]any{"category": cc.ID, "bytes": st.Bytes}, map[string]any{"category": cc.ID}, func() error {
			return runCategory(c, cc, st, now)
		})
		if err != nil {
			st.Failed = err.Error()
			c.UI.Warn("%s: %v", cc.ID, err)
		}
		rep.Freed += st.Freed
	}
	rep.Applied, rep.Cancelled = true, c.Err() != nil
	rep.Elapsed = time.Since(start).Round(time.Second).String()
	if err := emitClean(c, rep); err != nil {
		return err
	}
	if rep.Cancelled {
		return fmt.Errorf("stopped by the user after %s was freed; deleted files stay deleted, run the command again for the rest", human(rep.Freed))
	}
	return nil
}

// runCategory deletes one category.
func runCategory(c *cli.Ctx, cc cleanCat, st *CleanStat, now time.Time) error {
	switch cc.Special {
	case "do":
		// Short, and the service has no documented way to stop it halfway.
		sp := c.UI.Spin("clearing the Delivery Optimization cache")
		_, err := ps(context.WithoutCancel(c), c.Run, "Delete-DeliveryOptimizationCache -Force")
		sp.Stop()
		if err != nil {
			return err
		}
		st.Freed = st.Bytes
		st.Note = "freed amount = size measured before deletion"
	case "wucleanup":
		r, err := runLong(c, dismStep("/StartComponentCleanup"))
		if err != nil {
			return err
		}
		st.Note = "run log: " + r.LogFile
		switch {
		case r.Cancelled:
			return errors.New("component cleanup stopped. Microsoft's own scheduled cleanup is also cut off after an hour, so a partial cleanup is a normal state; run it again to finish")
		case r.ExitCode == 3010:
			st.Note = DISMExit(r.ExitCode) + "; " + st.Note
		case r.ExitCode != 0:
			return fmt.Errorf("DISM: %s. Next: %s", DISMExit(r.ExitCode), strings.Join(DISMNext(r.ExitCode), "; "))
		}
	default:
		st.Files, st.Bytes, st.Skipped = 0, 0, 0
		sp := c.UI.Spin("deleting " + cc.Title)
		for _, r := range st.Roots {
			sweep(c, r, cc.Pattern, cc.MinAge, now, true, st)
		}
		sp.Stop()
	}
	return nil
}

func emitClean(c *cli.Ctx, rep CleanReport) error {
	return c.Emit(rep, func() {
		c.UI.Header("Disk cleanup")
		var rows [][]string
		for _, s := range rep.Categories {
			rows = append(rows, []string{s.ID, s.Title, fmt.Sprint(s.Files), human(s.Bytes), human(s.Freed), fmt.Sprint(s.Skipped), s.Note})
		}
		c.UI.Table([]string{"ID", "CATEGORY", "FILES", "SIZE", "FREED", "SKIPPED", "NOTE"}, rows)
		if rep.Applied {
			c.UI.OK("freed %s in %s (locked/in-use files and links were skipped)", human(rep.Freed), rep.Elapsed)
		} else {
			c.UI.Info("reclaimable: %s", human(rep.Total))
		}
	})
}
