package cs2

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/steam"
)

func configLibraryCommands() []*cli.Command {
	return []*cli.Command{
		{Path: "cs2 config list", Summary: "Config library: players, crosshairs, weapon positions, autoexec bases and your own profiles", Run: runConfigList},
		{Path: "cs2 config show", Summary: "Every command of one config with its meaning, source and crosshair code", Run: runConfigShow},
		{Path: "cs2 config compare", Summary: "Compare two configs, or one with what you use now", Run: runConfigCompare},
		{Path: "cs2 config apply", Summary: "Use configs: writes " + managedFile + " and one marked block in autoexec.cfg", Mutates: true, Run: runConfigApply},
		{Path: "cs2 config save", Summary: "Save your current settings, a library entry or a crosshair code as your own profile", Run: runConfigSave},
		{Path: "cs2 config remove", Summary: "Stop using an applied config, or remove one of your own profiles", Mutates: true, Run: runConfigRemove},
		{Path: "cs2 config backup", Summary: "Copy all CS2 setting files (video, settings, keys, own .cfg files) of every account", Run: runConfigBackup},
		{Path: "cs2 config backups", Summary: "List the config backups and check them", Run: runConfigBackups},
		{Path: "cs2 config restore", Summary: "Put the files of a config backup back; CS2 must be closed", Mutates: true, Run: runConfigRestore},
	}
}

// activeConfig tells which entries are in use.
type activeConfig struct {
	Available bool     `json:"available"`
	Applied   []string `json:"applied"` // written by 'cs2 config apply'
	Matches   []string `json:"matches"` // every setting equals what CS2 uses now
	File      string   `json:"file,omitempty"`
	Reason    string   `json:"reason,omitempty"`
}

const currentRef = "current"

// place is the installation and the account whose settings are read.
type place struct {
	in      *steam.Install
	cfgDir  string // "" when CS2 never ran with an account
	account string
}

func findPlace(c *cli.Ctx, account string) (place, error) {
	in, err := detect(c)
	if err != nil {
		return place{in: in}, err
	}
	p := place{in: in}
	u, err := in.PrimaryUser(account)
	if err != nil {
		if account != "" {
			return p, err
		}
		return p, nil
	}
	p.cfgDir, p.account = u.CfgDir, u.AccountID
	return p, nil
}

func (p place) current() currentSettings { return readCurrent(p.cfgDir, p.in.GameCfgDir) }

func activeState(c *cli.Ctx, items []ConfigItem, account string) activeConfig {
	a := activeConfig{Applied: []string{}, Matches: []string{}}
	p, err := findPlace(c, account)
	if err != nil {
		a.Reason = err.Error()
		return a
	}
	a.Available = true
	a.File = filepath.Join(p.in.GameCfgDir, managedFile)
	a.Applied = append(a.Applied, managedItems(p.in.GameCfgDir)...)
	if p.cfgDir == "" {
		a.Reason = "CS2 has not saved any settings yet: start it once"
		return a
	}
	cur := p.current()
	for _, it := range items {
		if !slices.ContainsFunc(it.settings, func(s Setting) bool {
			v, _ := cur.get(s.Name)
			return !sameValue(v, s.Value)
		}) {
			a.Matches = append(a.Matches, it.ID)
		}
	}
	return a
}

type configList struct {
	Items    []ConfigItem `json:"items"`
	Active   activeConfig `json:"active"`
	Problems []string     `json:"problems,omitempty"`
}

func (l configList) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, i := range l.Items {
		rows = append(rows, []string{i.ID, i.Kind, i.Title, i.Source, yesNo(i.Verified), i.Date, yesNo(i.Own)})
	}
	return []string{"id", "kind", "title", "source", "verified", "date", "own"}, rows
}

func runConfigList(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 config list", "Player entries are read from public pages, with source and date. \"verified: no\" means that the sources disagree.")
	kind := fs.String("kind", "", "only one kind: "+strings.Join(configKinds, ", "))
	account := fs.String("user", "", "Steam account id (default: most recent)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *kind != "" && !slices.Contains(configKinds, *kind) {
		return fmt.Errorf("%w: --kind must be one of %s", cli.ErrUsage, strings.Join(configKinds, ", "))
	}
	items, problems, err := allConfigs(c)
	if err != nil {
		return err
	}
	if *kind != "" {
		items = slices.DeleteFunc(items, func(i ConfigItem) bool { return i.Kind != *kind })
	}
	res := configList{Items: items, Active: activeState(c, items, *account), Problems: problems}
	return c.Emit(res, func() {
		u := c.UI
		u.Header("Config library")
		var rows [][]string
		for _, i := range items {
			state := ""
			switch {
			case slices.Contains(res.Active.Applied, i.ID):
				state = u.Green("applied")
			case slices.Contains(res.Active.Matches, i.ID):
				state = u.Cyan("same as now")
			}
			ver := "yes"
			if !i.Verified {
				ver = u.Yellow("no")
			}
			rows = append(rows, []string{i.ID, i.Kind, i.Title, i.Date, ver, state})
		}
		u.Table([]string{"ID", "KIND", "TITLE", "DATE", "VERIFIED", ""}, rows)
		if res.Active.Reason != "" {
			u.Info("%s", res.Active.Reason)
		}
		for _, p := range problems {
			u.Warn("own profile not usable: %s", p)
		}
		u.Info("details: cs2opt cs2 config show ID    use: cs2opt cs2 config apply ID --apply")
	})
}

// resolveConfig accepts a library id, "current" or a crosshair share code.
func resolveConfig(c *cli.Ctx, ref, account string) (ConfigItem, *currentSettings, error) {
	switch {
	case strings.EqualFold(ref, currentRef):
		p, err := findPlace(c, account)
		if err != nil {
			return ConfigItem{}, nil, err
		}
		cur := p.current()
		it := ConfigItem{ID: currentRef, Kind: "config", Title: "Your current settings", Source: "this PC", Date: time.Now().Format("2006-01-02"), Verified: true,
			Description: "What CS2 uses at its next start: its saved settings and your autoexec.cfg on top."}
		it.settings = documented(cur)
		it.ShareCode, _ = EncodeShareCode(settingMap(it.settings))
		return it, &cur, nil
	case strings.HasPrefix(ref, "CS") && len(ref) == codeChars+2, strings.HasPrefix(ref, "CSGO-"):
		m, err := DecodeShareCode(ref)
		if err != nil {
			return ConfigItem{}, nil, err
		}
		it := ConfigItem{ID: ref, Kind: "crosshair", Title: "Crosshair code", Source: "share code", ShareCode: ref, Verified: true, Date: time.Now().Format("2006-01-02"),
			Description: "The settings in this crosshair code."}
		it.settings = toSettings(m)
		return it, nil, nil
	}
	it, err := findConfig(c, ref)
	return it, nil, err
}

// documented lists the settings that belong in a profile (those with an
// explanation in the catalog) with the value in use.
func documented(cur currentSettings) []Setting {
	m := map[string]string{}
	for name, info := range settingsCatalog().Convars {
		if info.Why != "" {
			m[name], _ = cur.get(name)
		}
	}
	return toSettings(m)
}

func toSettings(m map[string]string) []Setting {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sortSettings(names)
	out := make([]Setting, 0, len(m))
	for _, n := range names {
		out = append(out, Setting{Name: n, Value: m[n], Why: settingsCatalog().Convars[n].Why})
	}
	return out
}

type configDetails struct {
	ConfigItem
	Commands []Setting `json:"commands"`
	Text     string    `json:"text"`
	// CodeNote says why there is no crosshair code.
	CodeNote string `json:"shareCodeNote,omitempty"`
}

func (d configDetails) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, s := range d.Commands {
		rows = append(rows, []string{s.Name, s.Value, s.Why})
	}
	return []string{"name", "value", "why"}, rows
}

func runConfigShow(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 config show", "Usage: cs2opt cs2 config show <id | current | crosshair code>")
	account := fs.String("user", "", "Steam account id (default: most recent)")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("%w: give one config id (see 'cs2opt cs2 config list')", cli.ErrUsage)
	}
	it, _, err := resolveConfig(c, fs.Arg(0), *account)
	if err != nil {
		return err
	}
	d := configDetails{ConfigItem: it, Commands: it.settings}
	var text strings.Builder
	for _, s := range it.settings {
		text.WriteString(s.line() + "\n")
	}
	d.Text = text.String()
	if m := settingMap(it.settings); d.ShareCode == "" && m["cl_crosshairstyle"] != "" {
		if d.ShareCode, err = EncodeShareCode(m); err != nil {
			d.CodeNote = "no crosshair code: " + err.Error()
		}
	}
	return c.Emit(d, func() {
		u := c.UI
		u.Header(it.Title + " (" + it.ID + ")")
		u.Println("  " + it.Description)
		kv := [][2]string{{"Source", it.Source}, {"Date", it.Date}, {"Verified", yesNo(it.Verified)}}
		if d.ShareCode != "" {
			kv = append(kv, [2]string{"Crosshair code", d.ShareCode})
		}
		if p := it.Player; p != nil {
			kv = append(kv, [2]string{"Mouse (not applied)", fmt.Sprintf("%d DPI, sensitivity %s, %d Hz", p.DPI, p.Sensitivity, p.PollingHz)},
				[2]string{"Resolution (not applied)", p.Resolution + " " + p.Scaling})
		}
		u.KV(kv)
		var rows [][]string
		for _, s := range it.settings {
			rows = append(rows, []string{s.Name, s.Value, s.Why})
		}
		u.Table([]string{"COMMAND", "VALUE", "WHAT IT DOES"}, rows)
		if d.CodeNote != "" {
			u.Info("%s", d.CodeNote)
		}
	})
}

type compareRow struct {
	Setting string `json:"setting"`
	A       string `json:"a"`
	B       string `json:"b"`
	Same    bool   `json:"same"`
	Why     string `json:"why,omitempty"`
}

type configCompare struct {
	A         string       `json:"a"`
	B         string       `json:"b"`
	Rows      []compareRow `json:"rows"`
	Different int          `json:"different"`
	Note      string       `json:"note,omitempty"`
}

func (r configCompare) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, x := range r.Rows {
		rows = append(rows, []string{x.Setting, x.A, x.B, yesNo(x.Same)})
	}
	return []string{"setting", "a", "b", "same"}, rows
}

const notInConfig = "(not in this config)"

func runConfigCompare(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 config compare", "Usage: cs2opt cs2 config compare <a> <b>   (an id, \"current\" or a crosshair code)")
	account := fs.String("user", "", "Steam account id (default: most recent)")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return fmt.Errorf("%w: give two configs, for example: current player-donk", cli.ErrUsage)
	}
	a, curA, err := resolveConfig(c, fs.Arg(0), *account)
	if err != nil {
		return err
	}
	b, curB, err := resolveConfig(c, fs.Arg(1), *account)
	if err != nil {
		return err
	}
	res := compareConfigs(a, curA, b, curB)
	return c.Emit(res, func() {
		c.UI.Header(a.Title + " vs " + b.Title)
		var rows [][]string
		for _, r := range res.Rows {
			mark := c.UI.Yellow("differs")
			if r.Same {
				mark = c.UI.Green("same")
			}
			rows = append(rows, []string{r.Setting, r.A, r.B, mark})
		}
		c.UI.Table([]string{"SETTING", strings.ToUpper(a.ID), strings.ToUpper(b.ID), ""}, rows)
		if res.Note != "" {
			c.UI.Info("%s", res.Note)
		}
	})
}

// compareConfigs lists the settings of both. When one side is the current
// state, only what the other one sets is of interest.
func compareConfigs(a ConfigItem, curA *currentSettings, b ConfigItem, curB *currentSettings) configCompare {
	res := configCompare{A: a.ID, B: b.ID, Rows: []compareRow{}}
	names := slices.Concat(settingNames(a.settings), settingNames(b.settings))
	switch {
	case curA != nil && curB == nil:
		names = settingNames(b.settings)
	case curB != nil && curA == nil:
		names = settingNames(a.settings)
	}
	sortSettings(names)
	names = slices.Compact(names)
	am, bm := settingMap(a.settings), settingMap(b.settings)
	side := func(m map[string]string, cur *currentSettings, name string) (value, text string) {
		if cur != nil {
			value, _ = cur.get(name)
			return value, cur.text(name)
		}
		if v, ok := m[name]; ok {
			return v, v
		}
		return "", notInConfig
	}
	for _, n := range names {
		av, at := side(am, curA, n)
		bv, bt := side(bm, curB, n)
		r := compareRow{Setting: n, A: at, B: bt, Same: av != "" && sameValue(av, bv), Why: settingsCatalog().Convars[n].Why}
		if !r.Same {
			res.Different++
		}
		res.Rows = append(res.Rows, r)
	}
	if curA != nil || curB != nil {
		res.Note = "\"current\" is what CS2 uses at its next start: its saved settings and your autoexec.cfg on top. Changes made in a running game are saved when it closes."
	}
	return res
}

// ---------------------------------------------------------------- apply and remove

func runConfigApply(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 config apply", "Usage: cs2opt cs2 config apply <id> [<id>...] --apply\nWrites game\\csgo\\cfg\\"+managedFile+" and adds one marked block to autoexec.cfg; your own lines stay as they are. A backup of all CS2 setting files is made first.")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("%w: give one or more config ids (see 'cs2opt cs2 config list')", cli.ErrUsage)
	}
	var add []ConfigItem
	for _, id := range fs.Args() {
		it, err := findConfig(c, id)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(add, func(o ConfigItem) bool { return o.Kind == it.Kind }) {
			return fmt.Errorf("%w: give at most one config of each kind; two of the kind %q would overwrite each other", cli.ErrUsage, it.Kind)
		}
		add = append(add, it)
	}
	p, err := findPlace(c, "")
	if err != nil {
		return err
	}
	have, gone := appliedItems(c, p.in.GameCfgDir)
	if len(gone) > 0 {
		c.UI.Warn("no longer in the library, left out: %s", strings.Join(gone, ", "))
	}
	items := combineItems(have, add)
	plan := cli.Plan{Title: "CS2 config", Warning: "CS2 saves these values when it runs: to get the old ones back later, use 'cs2opt cs2 config restore' with the backup made now."}
	w, err := planManaged(p, items, &plan)
	if err != nil {
		return err
	}
	if len(plan.Changes) > 0 {
		cur := p.current()
		for _, it := range add {
			for _, s := range it.settings {
				if v, _ := cur.get(s.Name); !sameValue(v, s.Value) {
					plan.Changes = append(plan.Changes, cli.Change{Target: s.Name, From: cur.text(s.Name), To: s.Value, Note: s.Why})
				}
			}
		}
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	switch b, err := createBackup(c, p.in, "before config apply "+strings.Join(fs.Args(), " "), true); {
	case errors.Is(err, errNoSettingFiles):
	case err != nil:
		return fmt.Errorf("nothing changed, the backup before the change failed: %w", err)
	default:
		c.UI.OK("backup %s made", b.ID)
	}
	if err := w.write(c, ss); err != nil {
		return err
	}
	c.UI.OK("written. CS2 uses it at the next start; in a running game type: exec %s", managedName)
	return nil
}

// appliedItems returns the entries in use that still exist.
func appliedItems(c *cli.Ctx, gameCfgDir string) (items []ConfigItem, gone []string) {
	for _, id := range managedItems(gameCfgDir) {
		it, err := findConfig(c, id)
		if err != nil {
			gone = append(gone, id)
			continue
		}
		items = append(items, it)
	}
	return items, gone
}

// managedWrite is the new content of the two files; nil means no change.
type managedWrite struct {
	managedPath, autoexecPath string
	managed, autoexec         []byte
	remove                    bool // delete the managed file
}

// planManaged works out the files for the given entries (none = clean up).
func planManaged(p place, items []ConfigItem, plan *cli.Plan) (managedWrite, error) {
	w := managedWrite{managedPath: filepath.Join(p.in.GameCfgDir, managedFile), autoexecPath: filepath.Join(p.in.GameCfgDir, autoexecFile)}
	cur, err := os.ReadFile(w.managedPath)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return w, err
	}
	auto, err := os.ReadFile(w.autoexecPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return w, err
	}
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	want := buildManaged(items)
	from := "(absent)"
	if exists {
		from = orNA(strings.Join(managedItems(p.in.GameCfgDir), ", "))
	}
	switch {
	case want == nil && exists:
		w.remove = true
		plan.Changes = append(plan.Changes, cli.Change{Target: w.managedPath, From: from, To: "(deleted)", Note: "a copy stays in the rollback journal"})
	case want != nil && !bytes.Equal(cur, want):
		w.managed = want
		plan.Changes = append(plan.Changes, cli.Change{Target: w.managedPath, From: from, To: strings.Join(ids, ", "), Note: "file of cs2opt, replaced as a whole"})
	}
	newAuto := auto
	if want == nil {
		newAuto = withoutExecBlock(auto)
	} else if newAuto, err = withExecBlock(auto); err != nil {
		return w, err
	}
	if !bytes.Equal(newAuto, auto) {
		w.autoexec = newAuto
		ch := cli.Change{Target: w.autoexecPath, From: "your lines", To: "your lines + one block that runs " + managedFile, Note: "every other byte stays"}
		if len(auto) == 0 {
			ch.From = "(absent or empty)"
		}
		if want == nil {
			ch.From, ch.To = ch.To, ch.From
		}
		plan.Changes = append(plan.Changes, ch)
	}
	return w, nil
}

func (w managedWrite) write(c *cli.Ctx, ss *journal.Session) error {
	if w.managed != nil {
		if err := journal.WriteFile(c, ss, w.managedPath, w.managed); err != nil {
			return err
		}
	}
	if w.autoexec != nil {
		if err := journal.WriteFile(c, ss, w.autoexecPath, w.autoexec); err != nil {
			return err
		}
	}
	if w.remove {
		return deleteFile(c, ss, w.managedPath)
	}
	return nil
}

func runConfigRemove(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 config remove", "Usage: cs2opt cs2 config remove <id> --apply   or   cs2opt cs2 config remove --all --apply\nCS2 has saved the values of a used config; removing it stops writing them, and the old values come back with 'cs2 config restore'.")
	all := fs.Bool("all", false, "stop using every applied config (own profiles stay saved)")
	keep := fs.Bool("keep-profile", false, "only stop using an own profile, keep it saved")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if (fs.NArg() == 1) == *all || fs.NArg() > 1 {
		return fmt.Errorf("%w: give one config id, or --all", cli.ErrUsage)
	}
	id := strings.ToLower(fs.Arg(0))
	plan := cli.Plan{Title: "Remove CS2 config", Warning: "CS2 keeps the values it has saved. The old ones come back with 'cs2opt cs2 config restore'."}
	_, statErr := os.Stat(ownPath(c, id))
	own := !*all && !*keep && ownIDRe.MatchString(id) && statErr == nil

	var w managedWrite
	p, perr := findPlace(c, "")
	used := false
	if perr == nil {
		have, gone := appliedItems(c, p.in.GameCfgDir)
		used = *all || slices.Contains(managedItems(p.in.GameCfgDir), id)
		if used {
			var left []ConfigItem
			for _, it := range have {
				if !*all && it.ID != id {
					left = append(left, it)
				}
			}
			if len(gone) > 0 && !*all {
				c.UI.Warn("no longer in the library, left out: %s", strings.Join(gone, ", "))
			}
			var err error
			if w, err = planManaged(p, left, &plan); err != nil {
				return err
			}
		}
	} else if !own {
		return perr
	}
	if !own && !used {
		if _, err := findConfig(c, id); err != nil {
			return err
		}
		return fmt.Errorf("%w: %s is part of the library and is not in use, there is nothing to remove", cli.ErrUsage, id)
	}
	if own {
		plan.Changes = append(plan.Changes, cli.Change{Target: ownPath(c, id), From: "saved", To: "moved to the \"removed\" folder", Note: "your own profile; move the file back to undo"})
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	if err := w.write(c, ss); err != nil {
		return err
	}
	if own {
		if err := dropOwn(c, id); err != nil {
			return err
		}
	}
	c.UI.OK("removed")
	return nil
}

// ---------------------------------------------------------------- save

type saveResult struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	File     string   `json:"file"`
	Settings int      `json:"settings"`
	Skipped  []string `json:"skipped,omitempty"`
}

func runConfigSave(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 config save", "Example: cs2opt cs2 config save --name \"My settings\"\nThe profile is stored in your user folder; the game is not changed. Keys are part of 'cs2 config backup', not of a profile.")
	name := fs.String("name", "", "name of the profile (required)")
	from := fs.String("from", currentRef, "current, a config id or a crosshair code")
	kind := fs.String("kind", "", "what to save from the current settings: config (all), crosshair, viewmodel or autoexec (the rest)")
	replace := fs.Bool("replace", false, "overwrite a profile with the same name")
	account := fs.String("user", "", "Steam account id (default: most recent)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	title := strings.TrimSpace(*name)
	if s := slug(title); s == "" || len(title) > 60 || strings.ContainsAny(title, "\r\n\t\"") {
		return fmt.Errorf("%w: --name needs letters or digits, at most 60 characters", cli.ErrUsage)
	}
	if *kind != "" && !slices.Contains(configKinds, *kind) {
		return fmt.Errorf("%w: --kind must be one of %s", cli.ErrUsage, strings.Join(configKinds, ", "))
	}
	src, _, err := resolveConfig(c, *from, *account)
	if err != nil {
		return err
	}
	o := ownConfig{ID: ownPrefix + slug(title), Kind: src.Kind, Name: title, From: src.Title, Date: time.Now().Format("2006-01-02")}
	if *kind != "" {
		o.Kind = *kind
	}
	if in, err := detect(c); err == nil {
		o.CS2Build = in.BuildID
	}
	res := saveResult{ID: o.ID, Kind: o.Kind}
	for _, s := range src.settings {
		if !kindHas(o.Kind, s.Name) {
			continue
		}
		cmd := []string{s.Name, s.Value}
		if key, ok := strings.CutPrefix(s.Name, bindPrefix); ok {
			cmd = []string{"bind", key, s.Value}
		}
		checked, err := checkSetting(cmd)
		if err != nil {
			res.Skipped = append(res.Skipped, err.Error())
			continue
		}
		o.Settings = append(o.Settings, checked)
	}
	if res.File, err = saveOwn(c, o, *replace); err != nil {
		return err
	}
	res.Settings = len(o.Settings)
	return c.Emit(res, func() {
		c.UI.OK("saved as %s (%d settings) in %s", res.ID, res.Settings, res.File)
		for _, s := range res.Skipped {
			c.UI.Warn("left out: %s", s)
		}
	})
}

// kindHas reports whether a setting belongs into a profile of that kind.
func kindHas(kind, name string) bool {
	switch kind {
	case "crosshair":
		return settingRank(name) == 0
	case "viewmodel":
		return settingRank(name) == 1
	case "autoexec":
		return settingRank(name) > 1
	}
	return true
}

// ---------------------------------------------------------------- backup and restore

type backupInfo struct {
	ID       string    `json:"id"`
	Created  time.Time `json:"created"`
	Note     string    `json:"note,omitempty"`
	Auto     bool      `json:"auto"`
	Files    int       `json:"files"`
	Bytes    int64     `json:"bytes"`
	CS2Build string    `json:"cs2Build,omitempty"`
	OK       bool      `json:"ok"`
	Problem  string    `json:"problem,omitempty"`
	Folder   string    `json:"folder"`
}

func (b configBackup) info(c *cli.Ctx) backupInfo {
	i := backupInfo{ID: b.ID, Created: b.Created, Note: b.Note, Auto: b.Auto, Files: len(b.Files), CS2Build: b.CS2Build, OK: true, Folder: filepath.Join(backupRoot(c), b.ID)}
	for _, f := range b.Files {
		i.Bytes += f.Size
	}
	if err := b.check(c); err != nil {
		i.OK, i.Problem = false, err.Error()
	}
	return i
}

func runConfigBackup(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 config backup", "Copies cs2_video.txt, the saved settings and keys of every Steam account, and your .cfg files. Nothing in the game is changed.")
	note := fs.String("note", "", "a note to find the backup again")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if len(*note) > 200 {
		return fmt.Errorf("%w: --note may have 200 characters", cli.ErrUsage)
	}
	in, err := detect(c)
	if in == nil {
		return err
	}
	b, err := createBackup(c, in, *note, false)
	if err != nil {
		return err
	}
	info := b.info(c)
	return c.Emit(info, func() {
		c.UI.OK("backup %s: %d files, %d KB", info.ID, info.Files, (info.Bytes+1023)/1024)
		c.UI.Info("%s", info.Folder)
		if cs2Run, _ := Running(); cs2Run {
			c.UI.Warn("CS2 is running: changes made in this session are saved when it closes, so they are not in this backup")
		}
	})
}

type backupList struct {
	Items    []backupInfo `json:"items"`
	Folder   string       `json:"folder"`
	Problems []string     `json:"problems,omitempty"`
}

func runConfigBackups(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("cs2 config backups", "Automatic backups are made before a config is applied or restored; the newest "+fmt.Sprint(keepAuto)+" are kept."), args, false); err != nil {
		return err
	}
	all, bad := listBackups(c)
	res := backupList{Items: []backupInfo{}, Folder: backupRoot(c), Problems: bad}
	for _, b := range all {
		res.Items = append(res.Items, b.info(c))
	}
	return c.Emit(res, func() {
		c.UI.Header("CS2 config backups")
		if len(res.Items) == 0 {
			c.UI.Info("none yet. Make one with: cs2opt cs2 config backup")
		}
		var rows [][]string
		for _, b := range res.Items {
			state := c.UI.Green("ok")
			if !b.OK {
				state = c.UI.Red(b.Problem)
			}
			rows = append(rows, []string{b.ID, fmt.Sprint(b.Files), b.Note, state})
		}
		c.UI.Table([]string{"ID", "FILES", "NOTE", "STATE"}, rows)
		for _, p := range bad {
			c.UI.Warn("%s", p)
		}
	})
}

func runConfigRestore(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 config restore", "Usage: cs2opt cs2 config restore <backup id> --apply\nFiles that did not exist at the time of the backup stay. The present state is backed up first.")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("%w: give one backup id (see 'cs2opt cs2 config backups')", cli.ErrUsage)
	}
	b, err := loadBackup(c, fs.Arg(0))
	if err != nil {
		return err
	}
	in, err := detect(c)
	if err != nil {
		return err
	}
	type write struct {
		path string
		data []byte
	}
	var writes []write
	plan := cli.Plan{Title: "Restore CS2 config backup " + b.ID, Warning: "CS2 must be closed. If Steam asks which settings to keep at the next start, choose the ones on this PC."}
	when := "as of " + b.Created.Local().Format("2006-01-02 15:04")
	has := map[string]bool{}
	for _, f := range b.Files {
		// Read and check every file before anything is changed.
		data, err := b.read(c, f)
		if err != nil {
			return err
		}
		path, err := f.target(in)
		if err != nil {
			c.UI.Warn("not restored: %s", err)
			continue
		}
		has[strings.ToLower(path)] = true
		cur, err := os.ReadFile(path)
		if err == nil && bytes.Equal(cur, data) {
			continue
		}
		ch := cli.Change{Target: path, From: "different", To: when}
		if errors.Is(err, os.ErrNotExist) {
			ch.From = "(absent)"
		} else if err != nil {
			return err
		}
		plan.Changes = append(plan.Changes, ch)
		writes = append(writes, write{path, data})
	}
	// A config applied after the backup would set its values again.
	var w managedWrite
	if managed := filepath.Join(in.GameCfgDir, managedFile); !has[strings.ToLower(managed)] {
		if w, err = planManaged(place{in: in}, nil, &plan); err != nil {
			return err
		}
		if has[strings.ToLower(w.autoexecPath)] {
			w.autoexec = nil // it comes back from the backup, without the block
			plan.Changes = slices.DeleteFunc(plan.Changes, func(ch cli.Change) bool {
				return ch.Target == w.autoexecPath && ch.To != when
			})
		}
	}
	if c.Opts.Apply && len(plan.Changes) > 0 {
		if err := requireClosed(c, false); err != nil {
			return err
		}
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	switch now, err := createBackup(c, in, "before restore of "+b.ID, true); {
	case errors.Is(err, errNoSettingFiles):
	case err != nil:
		return fmt.Errorf("nothing changed, the backup of the present state failed: %w", err)
	default:
		c.UI.OK("present state saved as backup %s", now.ID)
	}
	for _, x := range writes {
		if err := journal.WriteFile(c, ss, x.path, x.data); err != nil {
			return err
		}
	}
	if err := w.write(c, ss); err != nil {
		return err
	}
	c.UI.OK("restored %d file(s)", len(writes))
	return nil
}
