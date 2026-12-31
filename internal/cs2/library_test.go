package cs2

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/configs"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

func TestLibraryIsComplete(t *testing.T) {
	items, err := builtinConfigs()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	used := map[string]bool{}
	for _, it := range items {
		if seen[it.ID] || !idRe.MatchString(it.ID) || strings.HasPrefix(it.ID, ownPrefix) || it.ID == currentRef {
			t.Errorf("bad or double id %q", it.ID)
		}
		seen[it.ID] = true
		if it.Title == "" || it.Description == "" || it.Source == "" || len(it.Date) != 10 || len(it.settings) == 0 {
			t.Errorf("%s: incomplete entry", it.ID)
		}
		for _, s := range it.settings {
			if s.Why == "" {
				t.Errorf("%s: %s has no explanation", it.ID, s.Name)
			}
		}
		if it.Player != nil && it.Verified && (len(it.Sources) < 2 || it.ShareCode == "") {
			t.Errorf("%s is marked verified without two sources", it.ID)
		}
	}
	for _, kind := range configKinds {
		if !slices.ContainsFunc(items, func(i ConfigItem) bool { return i.Kind == kind }) {
			t.Errorf("no entry of kind %s", kind)
		}
	}
	var m manifest
	b, _ := configs.CS2.ReadFile("cs2/manifest.json")
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, it := range m.Items {
		for _, f := range it.Files {
			used[f] = true
		}
	}
	files, _ := configs.CS2.ReadDir("cs2")
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".cfg") && !used[f.Name()] {
			t.Errorf("%s is not in the manifest", f.Name())
		}
	}
	for name := range settingsCatalog().Convars {
		if _, old := obsoleteConvars[name]; old {
			t.Errorf("%s is both a setting and obsolete", name)
		}
	}
}

// The published settings of every verified player must equal what the public
// share code decodes to, and our own encoder must write the same code.
func TestShareCodesMatchThePublishedSettings(t *testing.T) {
	items, err := builtinConfigs()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range items {
		if it.ShareCode == "" {
			continue
		}
		n++
		m := settingMap(it.settings)
		got, err := DecodeShareCode(it.ShareCode)
		if err != nil {
			t.Errorf("%s: %v", it.ID, err)
			continue
		}
		for name, v := range got {
			if !sameValue(m[name], v) {
				t.Errorf("%s: %s is %s in the config and %s in the code", it.ID, name, m[name], v)
			}
		}
		if code, err := EncodeShareCode(m); err != nil || code != it.ShareCode {
			t.Errorf("%s: encoded %s (%v), want %s", it.ID, code, err, it.ShareCode)
		}
	}
	if n < 20 {
		t.Errorf("only %d entries with a code", n)
	}
}

func TestShareCodeErrors(t *testing.T) {
	good := "CSUxjvBKxbaTKG5sfdufqzDvzeAiaTuveQmT6XFOvWmvAc"
	for _, bad := range []string{"", "CS", good[:45], good + "A", "CSGO-abcde-fghij-kmnop-qrstu-vwxyz", good[:10] + "b" + good[11:], good[:10] + "I" + good[11:], "CS" + strings.Repeat("9", 44)} {
		if _, err := DecodeShareCode(bad); !errors.Is(err, ErrShareCode) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	m, err := DecodeShareCode(good)
	if err != nil {
		t.Fatal(err)
	}
	m["cl_crosshair_gap"] = "-5"
	code, err := EncodeShareCode(m)
	if err != nil {
		t.Fatal(err)
	}
	if back, err := DecodeShareCode(code); err != nil || back["cl_crosshair_gap"] != "-5" {
		t.Errorf("negative gap: %v %v", back, err)
	}
	m["cl_crosshair_drawoutline"] = "1"
	if _, err := EncodeShareCode(m); err == nil {
		t.Error("an outline must not be dropped silently")
	}
}

func TestSettingsAreChecked(t *testing.T) {
	for text, want := range map[string]string{
		"sensitivity 2.50 // mine":                "",
		`bind "k" "viewmodel_fov 68; +jump"`:      "",
		`bind h "incrementvar volume 0 0.5 -0.5"`: "",
		"cl_crosshairsize 2":                      "cl_crosshair_length",
		"sv_cheats 1":                             "refused",
		"mat_fullbright 1":                        "refused",
		"password hunter2":                        "refused",
		"exec other":                              "refused",
		"alias a b":                               "refused",
		"quit":                                    "refused",
		"sensitivity 99":                          "outside",
		"cl_crosshairdot 2":                       "outside",
		"sensitivity":                             "exactly one",
		"sensitivity fast":                        "not a number",
		`bind k "sv_cheats 1"`:                    "refused",
		`bind k "+jump; +duck"`:                   "automation",
		`bind k "bind j +jump"`:                   "inside a bind",
		`bind k "toggle sv_cheats"`:               "refused",
		"volume 1; r_drawothermodels 2":           "refused",
	} {
		_, err := parseSettings(text)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
	ss, err := parseSettings("sensitivity 2.50 // mine\ncon_enable true")
	if err != nil || ss[0] != (Setting{"sensitivity", "2.5", "mine"}) || ss[1].Value != "1" {
		t.Errorf("%+v %v", ss, err)
	}
}

func TestExecBlockKeepsEveryByte(t *testing.T) {
	block := func(eol string) string { return blockText(eol) }
	for _, text := range []string{
		"", "a 1", "a 1\n", "a 1\r\n", "a 1\r\nb 2", "\xef\xbb\xbfbind \"k\" \"ü\"\r\n\r\n\r\n", "\n\n", "a\nb\r\nc",
		"  // " + blockStart + "\nfps_max 1\n",                   // a comment that only looks like the block
		blockStart + "\nfps_max 300\n" + blockEnd + "\nvolume 1", // the user wrote into the block
	} {
		with, err := withExecBlock([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(with, []byte(text)) || !bytes.Contains(with[len(text):], []byte("exec "+managedName)) {
			t.Errorf("%q became %q", text, with)
		}
		again, _ := withExecBlock(with)
		if !bytes.Equal(again, with) {
			t.Errorf("%q: the block was added twice", text)
		}
		if back := withoutExecBlock(with); string(back) != text {
			t.Errorf("%q came back as %q", text, back)
		}
	}
	if got := withoutExecBlock([]byte("a 1\r\n" + block("\r\n") + "\r\nb 2")); string(got) != "a 1\r\nb 2" {
		t.Errorf("lines after the block: %q", got)
	}
	if _, err := withExecBlock([]byte{0xFF, 0xFE, 'a', 0}); err == nil {
		t.Error("UTF-16 must be refused")
	}
}

// userConfigs adds saved settings to the fake installation.
func userConfigs(t *testing.T, video, gameCfg string) (cfgDir string) {
	t.Helper()
	cfgDir = filepath.Dir(video)
	write := func(p, s string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(cfgDir, fileUserConvars), "\"config\"\n{\n\t\"convars\"\n\t{\n\t\t\"sensitivity\"\t\t\"1.250000\"\n\t\t\"cl_crosshairdot\"\t\t\"true\"\n\t\t\"viewmodel_fov\"\t\t\"68.000000\"\n\t}\n}\n")
	write(filepath.Join(cfgDir, fileMachineConvars), `"config" { "convars" { "fps_max" "400" } }`)
	write(filepath.Join(cfgDir, fileUserKeys), `"config" { "bindings" { "MOUSE4" "+voicerecord" } }`)
	write(filepath.Join(gameCfg, "autoexec.cfg"), "// mine\r\nsensitivity 2\r\nexec practice/aim\r\n")
	write(filepath.Join(gameCfg, "practice", "aim.cfg"), "cl_radar_scale 0.4\n")
	write(filepath.Join(gameCfg, "gamemode_competitive.cfg"), "mp_roundtime 2\n")
	return cfgDir
}

func applyMode(tc *cli.TestCtx) { tc.Opts.Apply, tc.Opts.Yes, tc.Elevated = true, true, true }

func TestConfigApplyRemoveAndRollback(t *testing.T) {
	tc, video, _, gameCfg := fakeInstall(t)
	userConfigs(t, video, gameCfg)
	auto := filepath.Join(gameCfg, "autoexec.cfg")
	managed := filepath.Join(gameCfg, managedFile)
	orig, _ := os.ReadFile(auto)

	// Preview writes nothing, not even a backup.
	tc.SetJSON(true)
	if err := runConfigApply(tc.Ctx, []string{"player-donk"}); err != nil {
		t.Fatal(err)
	}
	var plan cli.Plan
	if err := json.Unmarshal(tc.Stdout.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	find := func(target string) *cli.Change {
		for i := range plan.Changes {
			if plan.Changes[i].Target == target {
				return &plan.Changes[i]
			}
		}
		return nil
	}
	if ch := find("cl_crosshairdot"); ch == nil || ch.From != "1" || ch.To != "0" {
		t.Errorf("crosshair dot: %+v", ch)
	}
	if ch := find("viewmodel_fov"); ch != nil {
		t.Errorf("unchanged setting listed: %+v", ch)
	}
	if fileThere(managed) || fileThere(backupRoot(tc.Ctx)) {
		t.Fatal("the preview wrote files")
	}
	tc.SetJSON(false)

	applyMode(tc)
	if err := runConfigApply(tc.Ctx, []string{"player-donk", "autoexec-competitive"}); err != nil {
		t.Fatal(err)
	}
	if got := managedItems(gameCfg); !slices.Equal(got, []string{"autoexec-competitive", "player-donk"}) {
		t.Errorf("applied = %v", got)
	}
	b, _ := os.ReadFile(auto)
	if !bytes.HasPrefix(b, orig) || bytes.Count(b, []byte("exec "+managedName)) != 1 {
		t.Errorf("autoexec = %q", b)
	}
	text, _ := os.ReadFile(managed)
	if _, err := parseSettings(string(text)); err != nil {
		t.Errorf("the written file does not pass our own check: %v", err)
	}
	if all, _ := listBackups(tc.Ctx); len(all) != 1 || !all[0].Auto || len(all[0].Files) != 6 {
		t.Errorf("backup before apply: %+v", all)
	}
	a := activeState(tc.Ctx, mustItems(t, tc.Ctx), "")
	if !slices.Contains(a.Matches, "crosshair-donk") || !slices.Contains(a.Matches, "player-donk") || slices.Contains(a.Matches, "crosshair-zywoo") {
		t.Errorf("active = %+v", a)
	}

	// A new crosshair joins; a new player config replaces both.
	if err := runConfigApply(tc.Ctx, []string{"crosshair-ropz"}); err != nil {
		t.Fatal(err)
	}
	if got := managedItems(gameCfg); !slices.Equal(got, []string{"autoexec-competitive", "player-donk", "crosshair-ropz"}) {
		t.Errorf("applied = %v", got)
	}
	if err := runConfigApply(tc.Ctx, []string{"player-sh1ro"}); err != nil {
		t.Fatal(err)
	}
	if got := managedItems(gameCfg); !slices.Equal(got, []string{"autoexec-competitive", "player-sh1ro"}) {
		t.Errorf("applied = %v", got)
	}
	if err := runConfigRemove(tc.Ctx, []string{"player-sh1ro"}); err != nil {
		t.Fatal(err)
	}
	if got := managedItems(gameCfg); !slices.Equal(got, []string{"autoexec-competitive"}) {
		t.Errorf("after remove = %v", got)
	}
	if err := runConfigRemove(tc.Ctx, []string{"--all"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(auto); !bytes.Equal(b, orig) || fileThere(managed) {
		t.Errorf("remove left %q", b)
	}
	if err := runConfigRemove(tc.Ctx, []string{"player-donk"}); !errors.Is(err, cli.ErrUsage) {
		t.Errorf("removing an unused library entry: %v", err)
	}

	// The journal restores the state before all of it, deleted file included.
	st, _ := tc.Journal()
	ss, _ := st.Sessions()
	for _, s := range ss {
		for _, r := range s.Rollback(tc) {
			if !r.OK {
				t.Fatalf("rollback: %+v", r)
			}
		}
	}
	if b, _ := os.ReadFile(auto); !bytes.Equal(b, orig) || fileThere(managed) {
		t.Error("rollback did not restore the start")
	}
}

func mustItems(t *testing.T, c *cli.Ctx) []ConfigItem {
	t.Helper()
	items, problems, err := allConfigs(c)
	if err != nil || len(problems) > 0 {
		t.Fatal(err, problems)
	}
	return items
}

func fileThere(p string) bool { _, err := os.Stat(p); return err == nil }

func TestConfigApplyRefuses(t *testing.T) {
	tc, _, _, _ := fakeInstall(t)
	for _, args := range [][]string{{}, {"nope"}, {"crosshair-donk", "crosshair-ropz"}} {
		if err := runConfigApply(tc.Ctx, args); !errors.Is(err, cli.ErrUsage) {
			t.Errorf("%v: %v", args, err)
		}
	}
	tc.Opts.Apply, tc.Opts.Yes = true, true
	if err := runConfigApply(tc.Ctx, []string{"crosshair-donk"}); !errors.Is(err, cli.ErrNeedAdmin) {
		t.Errorf("without administrator rights: %v", err)
	}
}

func TestOwnProfiles(t *testing.T) {
	tc, video, _, gameCfg := fakeInstall(t)
	userConfigs(t, video, gameCfg)
	if err := runConfigSave(tc.Ctx, []string{"--name", "Maç Ayarlarım"}); err != nil {
		t.Fatal(err)
	}
	it, err := findConfig(tc.Ctx, "own-mac-ayarlarim")
	if err != nil {
		t.Fatal(err)
	}
	m := settingMap(it.settings)
	if !it.Own || m["sensitivity"] != "2" || m["cl_crosshairdot"] != "1" || m["cl_radar_scale"] != "0.4" || m["cl_crosshair_length"] != "8" {
		t.Errorf("saved = %+v", m)
	}
	if err := runConfigSave(tc.Ctx, []string{"--name", "Maç Ayarlarım"}); !errors.Is(err, cli.ErrUsage) {
		t.Errorf("silent overwrite: %v", err)
	}
	if err := runConfigSave(tc.Ctx, []string{"--name", "ropz x", "--from", "CSUxjvBKxbaTKG5sfdufqzDvzeAiaTuveQmT6XFOvWmvAc"}); err != nil {
		t.Fatal(err)
	}
	if it, err := findConfig(tc.Ctx, "own-ropz-x"); err != nil || it.Kind != "crosshair" || it.ShareCode == "" {
		t.Errorf("from code: %+v %v", it, err)
	}
	// A profile edited by hand is checked again.
	bad := strings.Replace(readText(t, ownPath(tc.Ctx, "own-ropz-x")), `"cl_crosshairdot"`, `"sv_cheats"`, 1)
	if err := os.WriteFile(ownPath(tc.Ctx, "own-ropz-x"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := findConfig(tc.Ctx, "own-ropz-x"); err == nil || !strings.Contains(err.Error(), "sv_cheats") {
		t.Errorf("edited profile: %v", err)
	}
	applyMode(tc)
	if err := runConfigApply(tc.Ctx, []string{"own-mac-ayarlarim"}); err != nil {
		t.Fatal(err)
	}
	if err := runConfigRemove(tc.Ctx, []string{"own-mac-ayarlarim"}); err != nil {
		t.Fatal(err)
	}
	if len(managedItems(gameCfg)) != 0 || fileThere(ownPath(tc.Ctx, "own-mac-ayarlarim")) {
		t.Error("the profile is still there")
	}
	if kept, _ := filepath.Glob(filepath.Join(ownDir(tc.Ctx), "removed", "*.json")); len(kept) != 1 {
		t.Errorf("removed profile not kept: %v", kept)
	}
	if err := runConfigRemove(tc.Ctx, []string{`..\..\x`}); !errors.Is(err, cli.ErrUsage) {
		t.Errorf("path as id: %v", err)
	}
}

func readText(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestConfigCompareAndShow(t *testing.T) {
	tc, video, _, gameCfg := fakeInstall(t)
	userConfigs(t, video, gameCfg)
	tc.SetJSON(true)
	if err := runConfigCompare(tc.Ctx, []string{"current", "player-flamez"}); err != nil {
		t.Fatal(err)
	}
	var res configCompare
	if err := json.Unmarshal(tc.Stdout.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	rows := map[string]compareRow{}
	for _, r := range res.Rows {
		rows[r.Setting] = r
	}
	if !rows["cl_crosshairdot"].Same || !rows["viewmodel_fov"].Same || rows["cl_crosshair_length"].A != "8 (default)" || rows["cl_crosshair_length"].Same {
		t.Errorf("rows = %+v", rows)
	}
	if _, ok := rows["sensitivity"]; ok {
		t.Error("settings the config does not touch are listed")
	}
	tc.Stdout.Reset()
	if err := runConfigShow(tc.Ctx, []string{"current"}); err != nil {
		t.Fatal(err)
	}
	var d configDetails
	if err := json.Unmarshal(tc.Stdout.Bytes(), &d); err != nil || len(d.Commands) < 40 {
		t.Errorf("show current: %v, %d commands", err, len(d.Commands))
	}
	// Without Steam the library still works and says why the rest is missing.
	tc.Stdout.Reset()
	tc.Cfg.SteamPath = filepath.Join(t.TempDir(), "none")
	if err := runConfigList(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	var l configList
	if err := json.Unmarshal(tc.Stdout.Bytes(), &l); err != nil || len(l.Items) < 30 || l.Active.Available || l.Active.Reason == "" {
		t.Errorf("list without Steam: %v %+v", err, l.Active)
	}
}

func TestBackupAndRestore(t *testing.T) {
	tc, video, _, gameCfg := fakeInstall(t)
	cfgDir := userConfigs(t, video, gameCfg)
	if err := runConfigBackup(tc.Ctx, []string{"--note", "clean"}); err != nil {
		t.Fatal(err)
	}
	all, bad := listBackups(tc.Ctx)
	if len(all) != 1 || len(bad) != 0 {
		t.Fatalf("%+v %v", all, bad)
	}
	b := all[0]
	var rels []string
	for _, f := range b.Files {
		rels = append(rels, f.Rel)
	}
	for _, want := range []string{"cs2_video.txt", fileUserConvars, fileUserKeys, fileMachineConvars, "autoexec.cfg", `practice\aim.cfg`} {
		if !slices.Contains(rels, want) {
			t.Errorf("%s is not in the backup: %v", want, rels)
		}
	}
	if slices.Contains(rels, "gamemode_competitive.cfg") {
		t.Error("a file of the game is in the backup")
	}
	before := map[string]string{}
	for _, p := range []string{video, filepath.Join(cfgDir, fileUserConvars), filepath.Join(gameCfg, "autoexec.cfg")} {
		before[p] = readText(t, p)
	}
	applyMode(tc)
	if err := runConfigApply(tc.Ctx, []string{"player-donk"}); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(cfgDir, fileUserConvars), []byte(`"config" { "convars" { "sensitivity" "9" } }`), 0o644)
	_ = os.Remove(video)

	processLister = func() ([]core.Proc, error) { return []core.Proc{{Name: "cs2.exe"}}, nil }
	if err := runConfigRestore(tc.Ctx, []string{b.ID}); err == nil || !strings.Contains(err.Error(), "CS2 is running") {
		t.Fatalf("restore while CS2 runs: %v", err)
	}
	processLister = func() ([]core.Proc, error) { return nil, nil }
	if err := runConfigRestore(tc.Ctx, []string{b.ID}); err != nil {
		t.Fatal(err)
	}
	for p, want := range before {
		if got := readText(t, p); got != want {
			t.Errorf("%s = %q", p, got)
		}
	}
	if fileThere(filepath.Join(gameCfg, managedFile)) {
		t.Error("the config applied after the backup is still there")
	}
	// Changed content is refused before anything is written.
	stored := filepath.Join(backupRoot(tc.Ctx), b.ID, b.Files[0].Stored)
	_ = os.WriteFile(stored, []byte("x"), 0o644)
	if err := runConfigRestore(tc.Ctx, []string{b.ID}); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("tampered backup: %v", err)
	}
	if err := runConfigRestore(tc.Ctx, []string{`..\x`}); !errors.Is(err, cli.ErrUsage) {
		t.Errorf("path as id: %v", err)
	}
}

func TestBackupNeverPointsOutside(t *testing.T) {
	tc, _, _, gameCfg := fakeInstall(t)
	in, err := detect(tc.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []backupFile{
		{Rel: `..\..\bin\win64\cs2.exe`}, {Rel: "gamemode_casual.cfg"}, {Rel: "notes.txt"}, {Rel: `C:\x.cfg`}, {Rel: "a.cfg:s"},
		{Account: "39734274", Rel: `sub\cs2_video.txt`}, {Account: "39734274", Rel: "localconfig.vdf"}, {Account: "1", Rel: "cs2_video.txt"},
	} {
		if p, err := f.target(in); err == nil {
			t.Errorf("%+v is accepted as %s", f, p)
		}
	}
	for p, want := range map[string]bool{
		filepath.Join(gameCfg, "my_crosshair.cfg"): true, filepath.Join(gameCfg, "gamemode_casual.cfg"): false,
		filepath.Join(gameCfg, "x.dll"): false, `C:\game\csgo\cfg\x.cfg`: false,
	} {
		if isUserGameCfg(p) != want {
			t.Errorf("isUserGameCfg(%s) != %v", p, want)
		}
	}
}

func TestAutomaticBackupsArePruned(t *testing.T) {
	tc, video, _, gameCfg := fakeInstall(t)
	userConfigs(t, video, gameCfg)
	in, _ := detect(tc.Ctx)
	if _, err := createBackup(tc.Ctx, in, "mine", false); err != nil {
		t.Fatal(err)
	}
	for range keepAuto + 3 {
		if _, err := createBackup(tc.Ctx, in, "auto", true); err != nil {
			t.Fatal(err)
		}
	}
	all, _ := listBackups(tc.Ctx)
	if len(all) != keepAuto+1 || all[len(all)-1].Note != "mine" {
		t.Errorf("%d backups left", len(all))
	}
}
