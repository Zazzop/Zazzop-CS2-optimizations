package gpu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/gpu/nvapi"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// The settings of NVIDIA's driver for CS2, read and written with the public
// NVAPI (docs/research/nvidia-driver-settings.md).

const kindDRS = "nvidia-driver-setting"

func init() { journal.Register(kindDRS, drsHandler{}) }

// driverSettings is the part of nvapi.DRS used here (faked in tests).
type driverSettings interface {
	ForApp(exe string) (nvapi.Profile, error)
	ByName(name string) (nvapi.Profile, error)
	Get(p nvapi.Profile, id uint32) (nvapi.Setting, error)
	Set(p nvapi.Profile, id, v uint32) error
	Restore(p nvapi.Profile, id uint32) error
	Save() error
	Close()
}

// openDRS is swapped in tests.
var openDRS = func() (driverSettings, error) {
	d, err := nvapi.OpenDRS()
	if err != nil {
		return nil, err
	}
	return d, nil
}

type drsValue struct {
	name string // word for --value
	v    uint32
}

// drsSettingInfo describes one setting. Numbers and values are from
// NvApiDriverSettings.h.
type drsSettingInfo struct {
	id, title string
	num       uint32
	values    []drsValue
	// guide is the row of NVIDIAProfileGuide with the recommendation.
	guide string
	// propose is the word that apply writes without --value. "" means that
	// there is no better value for everybody.
	propose string
	note    string
	number  func(uint32) (string, bool) // for settings that hold a number
}

const drsLimitNote = "NVIDIA's public list has no entry for 'Ultra', so the app cannot see or set it: check the NVIDIA App."

var drsSettings = []drsSettingInfo{
	{id: "power", title: "Power management mode", num: 0x1057EB71, guide: "Power management mode (CS2 profile only)", propose: "max-performance",
		values: []drsValue{{"adaptive", 0}, {"max-performance", 1}, {"driver-controlled", 2}, {"consistent-performance", 3}, {"min-power", 4}, {"optimal-power", 5}}},
	{id: "low-latency", title: "Low Latency Mode", num: 0x007BA09E, guide: "Low Latency Mode", note: drsLimitNote,
		values: []drsValue{{"off", 0}, {"on", 1}}},
	{id: "vsync", title: "Vertical sync", num: 0x00A879CF, guide: "Vertical sync", propose: "off",
		values: []drsValue{{"app-controlled", 0x60925292}, {"off", 0x08416747}, {"on", 0x47814940}, {"fast", 0x18888888},
			{"half-refresh", 0x32610244}, {"third-refresh", 0x71271021}, {"quarter-refresh", 0x13245256}}},
	{id: "gsync", title: "G-SYNC", num: 0x10A879CF, guide: "G-SYNC / VRR", values: []drsValue{{"allow", 0}, {"off", 1}}},
	{id: "max-fps", title: "Max Frame Rate", num: 0x10835002, guide: "Max Frame Rate", values: []drsValue{{"off", 0}},
		number: func(v uint32) (string, bool) { return fmt.Sprintf("%d FPS", v), v >= 20 && v <= 1000 }},
	{id: "texture-filtering", title: "Texture filtering - Quality", num: 0x00CE2691, guide: "Texture filtering - Quality",
		values: []drsValue{{"high-quality", 0xFFFFFFF6}, {"quality", 0}, {"performance", 10}, {"high-performance", 20}}},
	{id: "threaded", title: "Threaded optimization", num: 0x20C1221E, guide: "Threaded optimization", values: []drsValue{{"auto", 0}, {"on", 1}, {"off", 2}}},
	{id: "shader-cache", title: "Shader Cache Size", num: 0x00AC8497, guide: "Shader Cache Size", values: []drsValue{{"off", 0}, {"unlimited", 0xFFFFFFFF}},
		number: func(v uint32) (string, bool) { return fmt.Sprintf("%d MB", v), v >= 128 && v <= 1<<20 }},
}

func drsByNum(num uint32) *drsSettingInfo {
	for i := range drsSettings {
		if drsSettings[i].num == num {
			return &drsSettings[i]
		}
	}
	return nil
}

func (i *drsSettingInfo) word(v uint32) string {
	for _, x := range i.values {
		if x.v == v {
			return x.name
		}
	}
	if i.number != nil {
		if s, ok := i.number(v); ok {
			return s
		}
	}
	return fmt.Sprintf("unknown value 0x%X", v)
}

func (i *drsSettingInfo) known(v uint32) bool { return !strings.HasPrefix(i.word(v), "unknown") }

// parse reads a --value: one of the words, or a number where that is allowed.
func (i *drsSettingInfo) parse(s string) (uint32, error) {
	for _, x := range i.values {
		if strings.EqualFold(x.name, s) {
			return x.v, nil
		}
	}
	if n, err := strconv.ParseUint(s, 10, 32); err == nil && i.number != nil {
		if _, ok := i.number(uint32(n)); ok {
			return uint32(n), nil
		}
	}
	return 0, fmt.Errorf("%w: %q is not possible for %s; use %s", cli.ErrUsage, s, i.id, i.choices())
}

func (i *drsSettingInfo) choices() string {
	var w []string
	for _, x := range i.values {
		w = append(w, x.name)
	}
	if i.number != nil {
		w = append(w, "a number")
	}
	return strings.Join(append(w, "default"), ", ")
}

// DriverSetting is one setting as CS2 gets it.
type DriverSetting struct {
	ID    string `json:"id"` // for apply --id
	Title string `json:"title"`
	// Value is what the driver uses for CS2; Raw is its number.
	Value string `json:"value"`
	Raw   uint32 `json:"raw"`
	// From: "cs2 profile", "global settings" or "driver default".
	From string `json:"from"`
	// SetForCS2: somebody changed it in the profile of CS2.
	SetForCS2      bool     `json:"setForCs2"`
	Recommendation string   `json:"recommendation"`
	Class          string   `json:"class,omitempty"`
	Why            string   `json:"why,omitempty"`
	Proposed       string   `json:"proposed,omitempty"` // what apply writes without --value
	Choices        []string `json:"choices"`
	Note           string   `json:"note,omitempty"`
}

// DriverProfile is the result of gpu nvidia-profile read.
type DriverProfile struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"` // why it is not
	Profile   string `json:"profile,omitempty"`
	// FoundBy is the program path or name the driver was asked for.
	FoundBy  string          `json:"foundBy,omitempty"`
	Settings []DriverSetting `json:"settings"`
	Notes    []string        `json:"notes"`
}

// CSV implements the table export.
func (d DriverProfile) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, s := range d.Settings {
		rows = append(rows, []string{s.ID, s.Title, s.Value, s.From, strconv.FormatBool(s.SetForCS2), s.Recommendation, s.Class})
	}
	return []string{"id", "setting", "value", "from", "set_for_cs2", "recommendation", "class"}, rows
}

func locationName(l nvapi.Location) string {
	switch l {
	case nvapi.FromProfile:
		return "cs2 profile"
	case nvapi.FromGlobal, nvapi.FromBase:
		return "global settings"
	}
	return "driver default"
}

// cs2Profile finds the profile the driver uses for CS2.
func cs2Profile(c *cli.Ctx, d driverSettings) (nvapi.Profile, string, error) {
	if exe := cs2ExeFunc(c); exe != "" {
		if p, err := d.ForApp(exe); err == nil {
			return p, exe, nil
		}
	}
	p, err := d.ForApp("cs2.exe")
	return p, "cs2.exe", err
}

func guideRow(name string) ProfileSetting {
	for _, g := range NVIDIAProfileGuide {
		if g.Setting == name {
			return g
		}
	}
	return ProfileSetting{}
}

func readDriverProfile(c *cli.Ctx, d driverSettings) (DriverProfile, nvapi.Profile, error) {
	out := DriverProfile{Settings: []DriverSetting{}, Notes: []string{"Reflex is a setting of CS2, not of the driver: it takes precedence over Low Latency Mode."}}
	p, by, err := cs2Profile(c, d)
	if err != nil {
		return out, p, fmt.Errorf("the driver has no profile for CS2: %w", err)
	}
	out.Available, out.Profile, out.FoundBy = true, p.Name, by
	for i := range drsSettings {
		x := &drsSettings[i]
		g := guideRow(x.guide)
		s := DriverSetting{ID: x.id, Title: x.title, Recommendation: g.Recommendation, Class: g.Class, Why: g.Why, Proposed: x.propose,
			Choices: strings.Split(x.choices(), ", "), Note: x.note}
		v, err := d.Get(p, x.num)
		switch {
		case errors.Is(err, nvapi.StatusSettingNotFound):
			s.Value, s.From = "not set", "driver default"
		case err != nil:
			s.Value, s.Note = "unknown", err.Error()
		default:
			s.Value, s.Raw, s.From = x.word(v.Value), v.Value, locationName(v.From)
			s.SetForCS2 = v.From == nvapi.FromProfile && v.UserSet
		}
		out.Settings = append(out.Settings, s)
	}
	return out, p, nil
}

func runNVProfileRead(c *cli.Ctx, args []string) error {
	fs := c.Flags("gpu nvidia-profile read", "Read-only. The settings NVIDIA's driver uses for CS2, next to what this project recommends.")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	var res DriverProfile
	d, err := openDRS()
	switch {
	case errors.Is(err, nvapi.ErrNoDriver) || errors.Is(err, nvapi.StatusNoDevice):
		// No NVIDIA card is a normal answer, not a failure.
		res = DriverProfile{Reason: err.Error(), Settings: []DriverSetting{}, Notes: []string{}}
	case err != nil:
		return err
	default:
		defer d.Close()
		if res, _, err = readDriverProfile(c, d); err != nil {
			return err
		}
	}
	return c.Emit(res, func() {
		if !res.Available {
			c.UI.Info("%s", res.Reason)
			return
		}
		c.UI.Header("NVIDIA driver settings for CS2 (profile: " + res.Profile + ")")
		var rows [][]string
		for _, s := range res.Settings {
			rows = append(rows, []string{s.ID, s.Title, s.Value, s.From, s.Recommendation})
		}
		c.UI.Table([]string{"ID", "SETTING", "NOW", "FROM", "RECOMMENDATION"}, rows)
		for _, n := range res.Notes {
			c.UI.Info("%s", n)
		}
	})
}

// ---------------------------------------------------------------- writing

// drsState is one setting in one profile. Set false: the profile has no value
// of its own from the user, NVIDIA's value or the global one counts.
type drsState struct {
	Profile string `json:"profile"`
	Set     bool   `json:"set"`
	Value   uint32 `json:"value"`
}

func currentDRS(d driverSettings, p nvapi.Profile, num uint32) (drsState, error) {
	v, err := d.Get(p, num)
	if errors.Is(err, nvapi.StatusSettingNotFound) {
		return drsState{Profile: p.Name}, nil
	}
	if err != nil {
		return drsState{}, err
	}
	if v.From != nvapi.FromProfile || !v.UserSet {
		return drsState{Profile: p.Name}, nil
	}
	return drsState{p.Name, true, v.Value}, nil
}

// writeDRS brings one setting into a state and checks the result in a new
// session, because a session also answers with values that were never saved.
func writeDRS(num uint32, want drsState) error {
	d, err := openDRS()
	if err != nil {
		return err
	}
	err = func() error {
		defer d.Close()
		p, err := d.ByName(want.Profile)
		if err != nil {
			return err
		}
		if cur, err := currentDRS(d, p, num); err == nil && cur == want {
			return nil
		}
		if want.Set {
			err = d.Set(p, num, want.Value)
		} else {
			err = d.Restore(p, num)
		}
		if err != nil {
			return err
		}
		return d.Save()
	}()
	if err != nil {
		return err
	}
	d, err = openDRS()
	if err != nil {
		return err
	}
	defer d.Close()
	p, err := d.ByName(want.Profile)
	if err != nil {
		return err
	}
	got, err := currentDRS(d, p, num)
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("the driver did not keep the value")
	}
	return nil
}

func runNVProfileApply(c *cli.Ctx, args []string) error {
	var ids []string
	for i := range drsSettings {
		ids = append(ids, drsSettings[i].id)
	}
	fs := c.Flags("gpu nvidia-profile apply", "Changes settings in the driver's CS2 profile only, never the global ones.\nWithout --value the proposed value is used where there is one (see gpu nvidia-profile read); --value default takes a setting back.")
	id := fs.String("id", "", "settings, separated by commas: "+strings.Join(ids, ", "))
	val := fs.String("value", "", "value for one setting; 'default' removes your own value")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	want := strings.FieldsFunc(*id, func(r rune) bool { return r == ',' || r == ' ' })
	if len(want) == 0 {
		return fmt.Errorf("%w: give --id with one or more of: %s", cli.ErrUsage, strings.Join(ids, ", "))
	}
	if len(want) > 1 && *val != "" && !strings.EqualFold(*val, "default") {
		return fmt.Errorf("%w: --value needs exactly one --id", cli.ErrUsage)
	}
	d, err := openDRS()
	if err != nil {
		return err
	}
	defer d.Close()
	p, _, err := cs2Profile(c, d)
	if err != nil {
		return fmt.Errorf("the driver has no profile for CS2: %w", err)
	}
	type change struct {
		x             *drsSettingInfo
		before, after drsState
	}
	var todo []change
	plan := cli.Plan{Title: "NVIDIA driver settings for CS2 (profile: " + p.Name + ")",
		Warning: "Restart CS2 afterwards. No CS2 measurement shows a gain for every PC: compare with 'cs2opt benchmark run'."}
	for n, w := range want {
		at := slices.IndexFunc(drsSettings, func(x drsSettingInfo) bool { return strings.EqualFold(x.id, w) })
		if at < 0 {
			return fmt.Errorf("%w: unknown setting %q; known: %s", cli.ErrUsage, w, strings.Join(ids, ", "))
		}
		if slices.ContainsFunc(want[:n], func(o string) bool { return strings.EqualFold(o, w) }) {
			continue
		}
		x := &drsSettings[at]
		after := drsState{Profile: p.Name}
		if !strings.EqualFold(*val, "default") {
			word := *val
			if word == "" {
				word = x.propose
			}
			if word == "" {
				return fmt.Errorf("%w: there is no value for %s that is better for everybody; choose one with --value: %s", cli.ErrUsage, x.id, x.choices())
			}
			if after.Value, err = x.parse(word); err != nil {
				return err
			}
			after.Set = true
		}
		before, err := currentDRS(d, p, x.num)
		if err != nil {
			return fmt.Errorf("%s: %w", x.title, err)
		}
		if before.Set && !x.known(before.Value) {
			return fmt.Errorf("%s has the value 0x%X, which this app does not know and could not restore; change it in the NVIDIA App", x.title, before.Value)
		}
		if before == after {
			continue
		}
		from := describeDRS(x, before)
		if v, err := d.Get(p, x.num); err == nil && !before.Set {
			from = x.word(v.Value) + " (not set for CS2)"
		}
		todo = append(todo, change{x, before, after})
		plan.Changes = append(plan.Changes, cli.Change{Target: x.title, From: from, To: describeDRS(x, after), Note: guideRow(x.guide).Why})
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	mark := ss.Mark()
	for _, t := range todo {
		if err := ss.Do(c, kindDRS, fmt.Sprintf("0x%08X", t.x.num), t.before, t.after, func() error { return writeDRS(t.x.num, t.after) }); err != nil {
			ss.RollbackSince(context.WithoutCancel(c.Context), mark)
			return fmt.Errorf("%s: %w; nothing was kept", t.x.title, err)
		}
		c.UI.OK("%s: %s", t.x.title, describeDRS(t.x, t.after))
	}
	return nil
}

func describeDRS(x *drsSettingInfo, s drsState) string {
	if !s.Set {
		return "not set for CS2 (NVIDIA's or the global value)"
	}
	return x.word(s.Value)
}

type drsHandler struct{}

func drsEntry(e *journal.Entry) (x *drsSettingInfo, before, after drsState, err error) {
	n, perr := strconv.ParseUint(strings.TrimPrefix(e.Target, "0x"), 16, 32)
	if x = drsByNum(uint32(n)); perr != nil || x == nil {
		return nil, before, after, fmt.Errorf("not a driver setting of this app: %q", e.Target)
	}
	return x, before, after, errors.Join(json.Unmarshal(e.Before, &before), json.Unmarshal(e.After, &after))
}

func (drsHandler) Validate(e *journal.Entry) error {
	x, b, a, err := drsEntry(e)
	if err != nil {
		return err
	}
	if b.Profile == "" || b.Profile != a.Profile {
		return errors.New("driver profile missing")
	}
	for _, s := range []drsState{b, a} {
		if s.Set && !x.known(s.Value) {
			return fmt.Errorf("value 0x%X is not allowed for %s", s.Value, x.id)
		}
	}
	return nil
}

func (drsHandler) Revert(_ context.Context, _ journal.Env, e *journal.Entry) error {
	x, b, _, err := drsEntry(e)
	if err != nil {
		return err
	}
	err = writeDRS(x.num, b)
	if errors.Is(err, nvapi.StatusProfileNotFound) {
		return journal.CannotUndo("the driver profile %q no longer exists (a new driver was installed), and its settings are gone with it", b.Profile)
	}
	return err
}

func (drsHandler) Current(_ context.Context, _ journal.Env, e *journal.Entry) (any, error) {
	x, b, _, err := drsEntry(e)
	if err != nil {
		return nil, err
	}
	d, err := openDRS()
	if err != nil {
		return nil, err
	}
	defer d.Close()
	p, err := d.ByName(b.Profile)
	if err != nil {
		return nil, err
	}
	return currentDRS(d, p, x.num)
}
