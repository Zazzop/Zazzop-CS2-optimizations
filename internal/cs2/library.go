package cs2

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/configs"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// Kinds of config library entries, in the order they are written: a later one
// wins over an earlier one.
var configKinds = []string{"autoexec", "config", "crosshair", "viewmodel"}

// ConfigItem is one entry of the config library.
type ConfigItem struct {
	ID          string      `json:"id"`
	Kind        string      `json:"kind"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Source      string      `json:"source"`
	Sources     []string    `json:"sources,omitempty"`
	Verified    bool        `json:"verified"`
	Date        string      `json:"date"`
	Own         bool        `json:"own"`
	ShareCode   string      `json:"shareCode,omitempty"`
	Player      *PlayerInfo `json:"player,omitempty"`

	settings []Setting
}

// PlayerInfo is what a professional player publishes besides the config. It
// is shown and never applied: it depends on the player's mouse and monitor.
type PlayerInfo struct {
	Name            string `json:"name"`
	Team            string `json:"team"`
	DPI             int    `json:"dpi"`
	Sensitivity     string `json:"sensitivity"`
	PollingHz       int    `json:"pollingHz"`
	ZoomSensitivity string `json:"zoomSensitivity"`
	Resolution      string `json:"resolution"`
	Scaling         string `json:"scaling"`
}

type manifest struct {
	VerifiedMeans string `json:"verifiedMeans"`
	Items         []struct {
		ConfigItem
		Files []string `json:"files"`
	} `json:"items"`
}

// builtinConfigs loads the embedded library. Every file goes through the same
// checks as a config of the user.
var builtinConfigs = sync.OnceValues(func() ([]ConfigItem, error) {
	b, err := configs.CS2.ReadFile("cs2/manifest.json")
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("config library: %w", err)
	}
	out := make([]ConfigItem, 0, len(m.Items))
	for _, it := range m.Items {
		for _, f := range it.Files {
			text, err := configs.CS2.ReadFile("cs2/" + f)
			if err != nil {
				return nil, fmt.Errorf("config library: %w", err)
			}
			ss, err := parseSettings(string(text))
			if err != nil {
				return nil, fmt.Errorf("config library, %s: %w", f, err)
			}
			it.settings = append(it.settings, ss...)
		}
		out = append(out, it.ConfigItem)
	}
	return out, nil
})

// ---------------------------------------------------------------- own profiles

const ownPrefix = "own-"

var ownIDRe = regexp.MustCompile(`^own-[a-z0-9][a-z0-9-]{0,40}$`)

// ownConfig is a profile the user saved, stored in Data\cs2-configs.
type ownConfig struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	From     string    `json:"from"`
	Date     string    `json:"date"`
	CS2Build string    `json:"cs2Build,omitempty"`
	Settings []Setting `json:"settings"`
}

func ownDir(c *cli.Ctx) string { return filepath.Join(c.Paths.Data, "cs2-configs") }

func ownPath(c *cli.Ctx, id string) string { return filepath.Join(ownDir(c), id+".json") }

// ownConfigs loads the saved profiles. A profile that is damaged, or has a
// command that is refused, is reported and not offered.
func ownConfigs(c *cli.Ctx) (items []ConfigItem, problems []string) {
	files, _ := filepath.Glob(filepath.Join(ownDir(c), ownPrefix+"*.json"))
	for _, f := range files {
		it, err := readOwn(f)
		if err != nil {
			problems = append(problems, filepath.Base(f)+": "+err.Error())
			continue
		}
		items = append(items, it)
	}
	return items, problems
}

func readOwn(path string) (ConfigItem, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return ConfigItem{}, err
	}
	var o ownConfig
	if err := json.Unmarshal(b, &o); err != nil {
		return ConfigItem{}, err
	}
	if !ownIDRe.MatchString(o.ID) || o.ID+".json" != strings.ToLower(filepath.Base(path)) || !slices.Contains(configKinds, o.Kind) {
		return ConfigItem{}, errors.New("not a profile saved by cs2opt")
	}
	it := ConfigItem{ID: o.ID, Kind: o.Kind, Title: o.Name, Description: "Your own profile, saved from " + o.From + ".",
		Source: "you", Verified: true, Date: o.Date, Own: true}
	for _, s := range o.Settings {
		cmd := []string{s.Name, s.Value}
		if key, ok := strings.CutPrefix(s.Name, bindPrefix); ok {
			cmd = []string{"bind", key, s.Value}
		}
		// The file can be edited by hand, so it is checked like any config.
		if strings.ContainsAny(s.Name+s.Value, "\r\n\"") {
			return ConfigItem{}, fmt.Errorf("%q contains characters that are not allowed", s.Name)
		}
		checked, err := checkSetting(cmd)
		if err != nil {
			return ConfigItem{}, err
		}
		it.settings = append(it.settings, checked)
	}
	it.ShareCode, _ = EncodeShareCode(settingMap(it.settings))
	return it, nil
}

// allConfigs is the library followed by the user's own profiles.
func allConfigs(c *cli.Ctx) ([]ConfigItem, []string, error) {
	items, err := builtinConfigs()
	if err != nil {
		return nil, nil, err
	}
	own, problems := ownConfigs(c)
	return append(slices.Clone(items), own...), problems, nil
}

func findConfig(c *cli.Ctx, id string) (ConfigItem, error) {
	items, problems, err := allConfigs(c)
	if err != nil {
		return ConfigItem{}, err
	}
	for _, it := range items {
		if strings.EqualFold(it.ID, id) {
			return it, nil
		}
	}
	for _, p := range problems {
		if strings.HasPrefix(strings.ToLower(p), strings.ToLower(id)+".json") {
			return ConfigItem{}, errors.New(p)
		}
	}
	return ConfigItem{}, fmt.Errorf("%w: unknown config %q (see 'cs2opt cs2 config list')", cli.ErrUsage, id)
}

func settingMap(ss []Setting) map[string]string {
	m := make(map[string]string, len(ss))
	for _, s := range ss {
		m[s.Name] = s.Value
	}
	return m
}

func settingNames(ss []Setting) []string {
	var names []string
	for _, s := range ss {
		if !slices.Contains(names, s.Name) {
			names = append(names, s.Name)
		}
	}
	return names
}

var plainLetters = strings.NewReplacer("ı", "i", "İ", "i", "ş", "s", "Ş", "s", "ğ", "g", "Ğ", "g", "ç", "c", "Ç", "c", "ö", "o", "Ö", "o", "ü", "u", "Ü", "u")

func slug(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(plainLetters.Replace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String()[:min(b.Len(), 40)], "-")
}

// saveOwn stores a profile below Data. It is the user's own data, not a change
// of the PC, so it needs neither administrator rights nor the journal.
func saveOwn(c *cli.Ctx, o ownConfig, replace bool) (string, error) {
	if len(o.Settings) == 0 {
		return "", errors.New("there is nothing to save")
	}
	path := ownPath(c, o.ID)
	if _, err := os.Stat(path); err == nil && !replace {
		return "", fmt.Errorf("%w: a profile with this name exists. Choose another name or add --replace", cli.ErrUsage)
	}
	if err := os.MkdirAll(ownDir(c), 0o755); err != nil {
		return "", err
	}
	return path, core.WriteJSONFile(path, o)
}

// dropOwn moves a saved profile to the "removed" folder, so that a mistake
// can be undone by moving the file back.
func dropOwn(c *cli.Ctx, id string) error {
	dir := filepath.Join(ownDir(c), "removed")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.Rename(ownPath(c, id), filepath.Join(dir, id+"-"+time.Now().Format("20060102-150405.000")+".json"))
}
