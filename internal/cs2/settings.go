package cs2

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Zazzop/Zazzop-CS2-optimizations/configs"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/vdf"
)

// convarInfo is one setting a config may contain.
type convarInfo struct {
	Default string   `json:"default"`
	Min     *float64 `json:"min"`
	Max     *float64 `json:"max"`
	Bool    bool     `json:"bool"`
	Why     string   `json:"why"`
}

type convarList struct {
	CS2Version string                `json:"cs2Version"`
	Date       string                `json:"date"`
	Convars    map[string]convarInfo `json:"convars"`
}

// settingsCatalog is the list of settings a player may change in a normal
// game. Everything else (cheat-protected, development-only, unknown) is
// refused in configs.
var settingsCatalog = sync.OnceValue(func() convarList {
	var l convarList
	b, err := configs.CS2.ReadFile("cs2/convars.json")
	if err == nil {
		err = json.Unmarshal(b, &l)
	}
	if err != nil {
		panic("embedded cs2/convars.json: " + err.Error()) // a unit test loads it
	}
	return l
})

// Setting is one line of a config.
type Setting struct {
	Name  string `json:"name"` // "sensitivity", or "bind mouse4"
	Value string `json:"value"`
	Why   string `json:"why,omitempty"`
}

const bindPrefix = "bind "

// line is the setting as CS2 reads it.
func (s Setting) line() string {
	if key, ok := strings.CutPrefix(s.Name, bindPrefix); ok {
		return fmt.Sprintf("bind %q %q", key, s.Value)
	}
	return s.Name + " " + s.Value
}

// bindActions are the commands a key may run besides changing a setting.
// Automation (alias, exec, loops) is not in it on purpose.
var bindActions = map[string]bool{
	"+jump": true, "+duck": true, "+sprint": true, "+voicerecord": true, "+use": true, "+reload": true, "+lookatweapon": true,
	"+showscores": true, "+attack2": true, "+spray_menu": true, "+radialradio": true, "player_ping": true,
	"invprev": true, "invnext": true, "lastinv": true, "drop": true, "switchhands": true, "buymenu": true,
	"slot1": true, "slot2": true, "slot3": true, "slot4": true, "slot5": true, "slot6": true, "slot7": true, "slot8": true,
	"slot9": true, "slot10": true, "slot11": true, "slot12": true, "slot13": true,
}

var (
	bindKeyRe  = regexp.MustCompile(`^[a-z0-9_]{1,20}$`)
	settingNum = regexp.MustCompile(`^-?[0-9]{1,9}(\.[0-9]{1,9})?$`)
)

// checkSetting validates one command and returns it in its normal form.
func checkSetting(cmd []string) (Setting, error) {
	name := strings.ToLower(cmd[0])
	if name == "bind" {
		return checkBind(cmd)
	}
	info, ok := settingsCatalog().Convars[name]
	if !ok {
		if use, old := obsoleteConvars[name]; old {
			return Setting{}, fmt.Errorf("%s has no effect in CS2: %s", cmd[0], use)
		}
		return Setting{}, fmt.Errorf("%s is refused: it is not a player setting of CS2 %s (unknown, cheat-protected or an account setting)", cmd[0], settingsCatalog().CS2Version)
	}
	if len(cmd) != 2 {
		return Setting{}, fmt.Errorf("%s needs exactly one value", name)
	}
	val, err := info.check(cmd[1])
	if err != nil {
		return Setting{}, fmt.Errorf("%s: %w", name, err)
	}
	return Setting{Name: name, Value: val, Why: info.Why}, nil
}

func (i convarInfo) check(v string) (string, error) {
	switch strings.ToLower(v) {
	case "true":
		v = "1"
	case "false":
		v = "0"
	}
	if !settingNum.MatchString(v) {
		return "", fmt.Errorf("%q is not a number", v)
	}
	f, _ := strconv.ParseFloat(v, 64)
	if i.Min != nil && f < *i.Min || i.Max != nil && f > *i.Max {
		return "", fmt.Errorf("%s is outside %s", v, i.rangeText())
	}
	if i.Bool && f != 0 && f != 1 {
		return "", fmt.Errorf("%s must be 0 or 1", v)
	}
	return normalValue(v), nil
}

func (i convarInfo) rangeText() string {
	f := func(p *float64) string {
		if p == nil {
			return "no limit"
		}
		return strconv.FormatFloat(*p, 'f', -1, 64)
	}
	return f(i.Min) + " to " + f(i.Max)
}

func checkBind(cmd []string) (Setting, error) {
	if len(cmd) != 3 {
		return Setting{}, fmt.Errorf("bind needs a key and one command text in quotes")
	}
	key := strings.ToLower(cmd[1])
	if !bindKeyRe.MatchString(key) {
		return Setting{}, fmt.Errorf("bind: %q is not a key name", cmd[1])
	}
	held := 0
	for _, in := range configCommands(cmd[2]) {
		verb := strings.ToLower(in[0])
		if strings.HasPrefix(verb, "+") {
			held++
		}
		switch {
		case len(in) == 1 && bindActions[verb]:
		case verb == "incrementvar" && len(in) == 5 || verb == "toggle" && len(in) >= 2:
			// incrementvar <setting> <min> <max> <step>, toggle <setting> [values]
			info, ok := settingsCatalog().Convars[strings.ToLower(in[1])]
			if !ok {
				return Setting{}, fmt.Errorf("bind %s: %s is refused, it is not a player setting", key, in[1])
			}
			for i, v := range in[2:] {
				if verb == "incrementvar" && i == 2 {
					if !settingNum.MatchString(v) {
						return Setting{}, fmt.Errorf("bind %s: %q is not a number", key, v)
					}
					continue // the step may be negative
				}
				if _, err := info.check(v); err != nil {
					return Setting{}, fmt.Errorf("bind %s: %s: %w", key, in[1], err)
				}
			}
		case verb == "bind":
			return Setting{}, fmt.Errorf("bind %s: a bind inside a bind is refused", key)
		default:
			if _, err := checkSetting(in); err != nil {
				return Setting{}, fmt.Errorf("bind %s: %w", key, err)
			}
		}
	}
	// Valve blocks keys that press more than one movement or attack button.
	if held > 1 {
		return Setting{}, fmt.Errorf("bind %s: more than one + command on one key is refused, Valve treats it as automation", key)
	}
	return Setting{Name: bindPrefix + key, Value: cmd[2], Why: "key"}, nil
}

// parseSettings reads a config text. Any command that is not an ordinary
// player setting is an error: nothing is skipped silently.
func parseSettings(text string) ([]Setting, error) {
	var out []Setting
	for i, line := range strings.Split(text, "\n") {
		for _, cmd := range configCommands(line) {
			s, err := checkSetting(cmd)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", i+1, err)
			}
			if why := lineComment(line); why != "" {
				s.Why = why
			}
			out = append(out, s)
		}
	}
	return out, nil
}

// lineComment returns the text after "//" outside quotes.
func lineComment(line string) string {
	quoted := false
	for i := 0; i+1 < len(line); i++ {
		switch {
		case line[i] == '"':
			quoted = !quoted
		case !quoted && line[i] == '/' && line[i+1] == '/':
			return strings.TrimSpace(line[i+2:])
		}
	}
	return ""
}

// normalValue writes numbers the same way whatever their source: CS2 saves
// 2.5 as "2.500000" and switches as "true".
func normalValue(v string) string {
	switch strings.ToLower(v) {
	case "true":
		return "1"
	case "false":
		return "0"
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		return v
	}
	return strconv.FormatFloat(math.Round(f*1e6)/1e6, 'f', -1, 64)
}

func sameValue(a, b string) bool {
	x, err1 := strconv.ParseFloat(normalValue(a), 64)
	y, err2 := strconv.ParseFloat(normalValue(b), 64)
	if err1 != nil || err2 != nil {
		return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
	}
	return math.Abs(x-y) < 1e-4 // CS2 stores 32-bit numbers
}

// ---------------------------------------------------------------- what is set now

const (
	fileUserConvars    = "cs2_user_convars_0_slot0.vcfg"
	fileMachineConvars = "cs2_machine_convars.vcfg"
	fileUserKeys       = "cs2_user_keys_0_slot0.vcfg"
	autoexecFile       = "autoexec.cfg"
)

// currentSettings is what CS2 will use at its next start.
type currentSettings struct {
	values map[string]string // name -> normal value; binds as "bind key"
	from   map[string]string // name -> file it comes from
}

// get returns the value of a setting; origin is empty when nothing is saved
// and the value is the default of the game.
func (cur currentSettings) get(name string) (value, origin string) {
	if v, ok := cur.values[name]; ok {
		return v, cur.from[name]
	}
	if info, ok := settingsCatalog().Convars[name]; ok {
		return normalValue(info.Default), ""
	}
	return "", ""
}

func (cur currentSettings) text(name string) string {
	v, origin := cur.get(name)
	switch {
	case v == "":
		return "(not set)"
	case origin == "":
		return v + " (default)"
	}
	return v
}

// readCurrent reads what CS2 saved for the account, then what autoexec.cfg
// (and the files it runs) sets on top at the next start.
func readCurrent(cfgDir, gameCfgDir string) currentSettings {
	cur := currentSettings{values: map[string]string{}, from: map[string]string{}}
	set := func(name, value, from string) {
		cur.values[name], cur.from[name] = normalValue(value), from
	}
	if cfgDir != "" {
		for _, f := range []string{fileMachineConvars, fileUserConvars} {
			for name, v := range savedValues(filepath.Join(cfgDir, f), "convars") {
				set(name, v, f)
			}
		}
		for key, v := range savedValues(filepath.Join(cfgDir, fileUserKeys), "bindings") {
			set(bindPrefix+key, v, fileUserKeys)
		}
	}
	if gameCfgDir != "" {
		walkConfig(gameCfgDir, autoexecFile, 0, map[string]bool{}, func(file string, cmd []string) {
			switch name := strings.ToLower(cmd[0]); {
			case name == "bind" && len(cmd) == 3:
				set(bindPrefix+strings.ToLower(cmd[1]), cmd[2], file)
			case len(cmd) == 2:
				set(name, cmd[1], file)
			}
		})
	}
	return cur
}

// savedValues reads the values under "config" / section of a .vcfg file.
func savedValues(path, section string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	root, err := vdf.ParseString(string(b))
	if err != nil {
		return out
	}
	if n := root.Path("config", section); n != nil {
		for _, ch := range n.Children {
			if !ch.IsObject {
				out[strings.ToLower(ch.Key)] = ch.Value
			}
		}
	}
	return out
}

// walkConfig calls f for every command in a config and the configs it runs.
func walkConfig(dir, name string, depth int, seen map[string]bool, f func(file string, cmd []string)) {
	key := strings.ToLower(filepath.Clean(name))
	if depth > maxExecDepth || seen[key] {
		return
	}
	seen[key] = true
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		for _, cmd := range configCommands(line) {
			if strings.EqualFold(cmd[0], "exec") && len(cmd) > 1 {
				target := cmd[1]
				if filepath.Ext(target) == "" {
					target += ".cfg"
				}
				if filepath.IsLocal(target) {
					walkConfig(dir, target, depth+1, seen, f)
				}
				continue
			}
			f(name, cmd)
		}
	}
}

// settingRank keeps groups together: crosshair, weapon position, the rest, keys.
func settingRank(name string) int {
	switch {
	case strings.HasPrefix(name, "cl_crosshair"):
		return 0
	case strings.HasPrefix(name, "viewmodel_"):
		return 1
	case strings.HasPrefix(name, bindPrefix):
		return 3
	}
	return 2
}

func sortSettings(names []string) {
	slices.SortFunc(names, func(a, b string) int {
		if d := settingRank(a) - settingRank(b); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
}
