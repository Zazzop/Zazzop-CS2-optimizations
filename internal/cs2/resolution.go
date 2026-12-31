package cs2

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// resolution is one entry of the list CS2 players choose from.
type resolution struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Aspect string `json:"aspect"`
}

// knownResolutions: the usual ones, narrow formats first because most
// competitive players use them.
var knownResolutions = []resolution{
	{1024, 768, "4:3"}, {1152, 864, "4:3"}, {1280, 960, "4:3"}, {1440, 1080, "4:3"}, {1600, 1200, "4:3"}, {1920, 1440, "4:3"},
	{1280, 1024, "5:4"},
	{1280, 800, "16:10"}, {1440, 900, "16:10"}, {1680, 1050, "16:10"}, {1728, 1080, "16:10"}, {1920, 1200, "16:10"}, {2560, 1600, "16:10"},
	{1280, 720, "16:9"}, {1600, 900, "16:9"}, {1920, 1080, "16:9"}, {2560, 1440, "16:9"}, {3840, 2160, "16:9"},
}

// resolutionPreset is a starting point, not a recommendation: which one is
// better is a matter of taste, see the notes.
type resolutionPreset struct {
	ID     string `json:"id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Title  string `json:"title"`
	Note   string `json:"note"`
}

var resolutionPresets = []resolutionPreset{
	{"1024x768", 1024, 768, "1024x768 (4:3)", "fewest pixels, coarse picture. With black bars or stretched: set that with the display scaling, not here"},
	{"1280x960", 1280, 960, "1280x960 (4:3)", "the most common choice of professional players, usually stretched"},
	{"1920x1080", 1920, 1080, "1920x1080 (16:9)", "sharp picture and the widest view; the most work for the graphics card"},
}

// aspectOf names the format of a resolution, "" for an unusual one.
func aspectOf(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	r := float64(w) / float64(h)
	for _, a := range []struct {
		name string
		r    float64
	}{{"5:4", 5.0 / 4}, {"4:3", 4.0 / 3}, {"16:10", 1.6}, {"16:9", 16.0 / 9}} {
		if math.Abs(r-a.r) < 0.012 { // 1366x768 counts as 16:9
			return a.name
		}
	}
	return ""
}

// aspectMode is the value of setting.aspectratiomode: the group in CS2's own
// menu. CS2 has no 5:4 group and lists those under 4:3.
func aspectMode(aspect string) (string, bool) {
	m, ok := map[string]string{"4:3": "0", "5:4": "0", "16:9": "1", "16:10": "2"}[aspect]
	return m, ok
}

// displayMode reads the window mode from cs2_video.txt.
func displayMode(v *VideoFile) string {
	full, coop := v.Get("setting.fullscreen"), v.Get("setting.coop_fullscreen")
	switch {
	case full == "" && coop == "":
		return ""
	case full == "1" && coop != "1":
		return "fullscreen"
	case full == "1", coop == "1", v.Get("setting.nowindowborder") == "1":
		return "fullscreen windowed"
	}
	return "windowed"
}

type currentResolution struct {
	resolution
	Mode      string  `json:"mode"`
	RefreshHz float64 `json:"refreshHz"`
	File      string  `json:"file"`
}

type resolutionOption struct {
	resolution
	MaxRefreshHz int   `json:"maxRefreshHz,omitempty"`
	Supported    *bool `json:"supported"` // nil = the monitor could not be asked
	Current      bool  `json:"current"`
}

type resolutionReport struct {
	Current *currentResolution `json:"current"`
	Options []resolutionOption `json:"options"`
	Presets []resolutionPreset `json:"presets"`
	Notes   []string           `json:"notes"`
}

func (r resolutionReport) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, o := range r.Options {
		sup := "unknown"
		if o.Supported != nil {
			sup = yesNo(*o.Supported)
		}
		rows = append(rows, []string{strconv.Itoa(o.Width), strconv.Itoa(o.Height), o.Aspect, sup, strconv.Itoa(o.MaxRefreshHz), yesNo(o.Current)})
	}
	return []string{"width", "height", "aspect", "supported", "maxRefreshHz", "current"}, rows
}

func resolutionCommands() []*cli.Command {
	return []*cli.Command{
		{Path: "cs2 resolution", Summary: "CS2's resolution, format, window mode and refresh rate, and what the monitor offers", Run: runResolution},
		{Path: "cs2 resolution set", Summary: "Write another resolution to cs2_video.txt; CS2 must be closed", Mutates: true, Run: runResolutionSet},
	}
}

func readResolution(path string) (*currentResolution, error) {
	v, err := LoadVideo(path)
	if err != nil {
		return nil, err
	}
	cur := &currentResolution{Mode: displayMode(v), File: path}
	cur.Width, _ = strconv.Atoi(v.Get("setting.defaultres"))
	cur.Height, _ = strconv.Atoi(v.Get("setting.defaultresheight"))
	cur.Aspect = aspectOf(cur.Width, cur.Height)
	num, _ := strconv.ParseFloat(v.Get("setting.refreshrate_numerator"), 64)
	den, _ := strconv.ParseFloat(v.Get("setting.refreshrate_denominator"), 64)
	if den == 0 {
		den = 1
	}
	cur.RefreshHz = math.Round(num/den*100) / 100
	return cur, nil
}

// monitorRefresh asks the monitor for its highest rate at w×h: 0 = not
// offered, ok=false = the monitor could not be asked.
func monitorRefresh(c *cli.Ctx, w, h int) (hz int, ok bool) {
	if MaxRefreshAtFunc == nil {
		return 0, false
	}
	hz, err := MaxRefreshAtFunc(c, w, h)
	return hz, err == nil
}

func runResolution(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 resolution", "Whether a lower resolution is stretched or shown with black bars is a setting of the graphics driver, not of CS2: see 'display scaling'.")
	account := fs.String("user", "", "Steam account id (default: most recent)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	rep := resolutionReport{Presets: resolutionPresets, Notes: []string{}}
	path, err := videoTarget(c, *account)
	if err == nil {
		rep.Current, err = readResolution(path)
	}
	if err != nil {
		rep.Notes = append(rep.Notes, "the resolution in CS2 is not known: "+err.Error())
	}
	list := slices.Clone(knownResolutions)
	if cur := rep.Current; cur != nil && cur.Width > 0 && !slices.ContainsFunc(list, func(r resolution) bool { return r.Width == cur.Width && r.Height == cur.Height }) {
		list = append(list, cur.resolution)
	}
	asked := false
	for _, r := range list {
		o := resolutionOption{resolution: r, Current: rep.Current != nil && rep.Current.Width == r.Width && rep.Current.Height == r.Height}
		if hz, ok := monitorRefresh(c, r.Width, r.Height); ok {
			sup := hz > 0
			o.Supported, o.MaxRefreshHz, asked = &sup, hz, true
		}
		rep.Options = append(rep.Options, o)
	}
	if !asked {
		rep.Notes = append(rep.Notes, "the main monitor could not be asked which resolutions it offers")
	} else {
		rep.Notes = append(rep.Notes, "\"not offered\" means the main monitor has no such mode: CS2 then shows it only if the graphics driver adds it (custom resolution).")
	}
	if cur := rep.Current; cur != nil {
		if hz, ok := monitorRefresh(c, cur.Width, cur.Height); ok && hz > 0 && cur.Mode == "fullscreen" && cur.RefreshHz > 0 && cur.RefreshHz < float64(hz)-1 {
			rep.Notes = append(rep.Notes, fmt.Sprintf("CS2 runs at %g Hz, the monitor offers %d Hz at %dx%d", cur.RefreshHz, hz, cur.Width, cur.Height))
		}
	}
	rep.Notes = append(rep.Notes, "black bars or stretched is a setting of the graphics driver, see: cs2opt display scaling")
	return c.Emit(rep, func() {
		u := c.UI
		u.Header("CS2 resolution")
		if cur := rep.Current; cur != nil {
			u.KV([][2]string{{"Resolution", fmt.Sprintf("%dx%d (%s)", cur.Width, cur.Height, orNA(cur.Aspect))}, {"Window mode", orNA(cur.Mode)}, {"Refresh rate", fmt.Sprintf("%g Hz", cur.RefreshHz)}})
		}
		var rows [][]string
		for _, o := range rep.Options {
			sup := "unknown"
			if o.Supported != nil {
				if sup = "not offered"; *o.Supported {
					sup = u.Green(fmt.Sprintf("up to %d Hz", o.MaxRefreshHz))
				}
			}
			mark := ""
			if o.Current {
				mark = "current"
			}
			rows = append(rows, []string{fmt.Sprintf("%dx%d", o.Width, o.Height), o.Aspect, sup, mark})
		}
		u.Table([]string{"RESOLUTION", "FORMAT", "MONITOR", ""}, rows)
		for _, n := range rep.Notes {
			u.Info("%s", n)
		}
	})
}

func runResolutionSet(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 resolution set", "Examples:\n  cs2opt cs2 resolution set --preset 1024x768 --apply\n  cs2opt cs2 resolution set --width 1280 --height 960 --mode fullscreen --apply")
	width := fs.Int("width", 0, "width in pixels")
	height := fs.Int("height", 0, "height in pixels")
	preset := fs.String("preset", "", "1024x768, 1280x960 or 1920x1080 instead of --width and --height")
	mode := fs.String("mode", "", "fullscreen (exclusive); without it the window mode stays")
	refresh := fs.Int("refresh", 0, "refresh rate in Hz (default: the highest the monitor offers at this resolution)")
	account := fs.String("user", "", "Steam account id (default: most recent)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	w, h := *width, *height
	if *preset != "" {
		i := slices.IndexFunc(resolutionPresets, func(p resolutionPreset) bool { return strings.EqualFold(p.ID, *preset) })
		if i < 0 || w != 0 || h != 0 {
			return fmt.Errorf("%w: --preset must be one of the ids in 'cs2opt cs2 resolution', without --width and --height", cli.ErrUsage)
		}
		w, h = resolutionPresets[i].Width, resolutionPresets[i].Height
	}
	if w < 640 || w > 7680 || h < 480 || h > 4320 {
		return fmt.Errorf("%w: give --width 640-7680 and --height 480-4320", cli.ErrUsage)
	}
	if *mode != "" && *mode != "fullscreen" {
		return fmt.Errorf("%w: only --mode fullscreen is written by cs2opt; choose the other window modes in the game", cli.ErrUsage)
	}
	if *refresh != 0 && (*refresh < 24 || *refresh > 1000) {
		return fmt.Errorf("%w: --refresh must be 24-1000", cli.ErrUsage)
	}
	path, err := videoTarget(c, *account)
	if err != nil {
		return err
	}
	v, err := LoadVideo(path)
	if err != nil {
		return fmt.Errorf("%w — start CS2 once so it creates its video config", err)
	}
	want := map[string]string{"setting.defaultres": strconv.Itoa(w), "setting.defaultresheight": strconv.Itoa(h)}
	warn := "CS2 must be closed."
	if m, ok := aspectMode(aspectOf(w, h)); ok {
		want["setting.aspectratiomode"] = m
	} else {
		warn += fmt.Sprintf(" %dx%d is an unusual format: the format group in CS2's menu stays as it is.", w, h)
	}
	if *mode == "fullscreen" {
		want["setting.fullscreen"], want["setting.coop_fullscreen"] = "1", "0"
	}
	hz, asked := monitorRefresh(c, w, h)
	switch {
	case asked && hz == 0:
		warn += fmt.Sprintf(" The main monitor does not offer %dx%d: CS2 may fall back to another resolution unless the graphics driver adds it.", w, h)
		if *refresh == 0 {
			warn += " The refresh rate stays as it is."
		}
	case asked && *refresh > hz+1: // 143.98 Hz counts as 144
		return fmt.Errorf("%w: the main monitor offers at most %d Hz at %dx%d", cli.ErrUsage, hz, w, h)
	case !asked && *refresh == 0:
		warn += " The monitor could not be asked, so the refresh rate stays as it is."
	}
	if *refresh != 0 {
		hz = *refresh
	}
	if hz > 0 {
		want["setting.refreshrate_numerator"], want["setting.refreshrate_denominator"] = strconv.Itoa(hz), "1"
	}
	plan := cli.Plan{Title: fmt.Sprintf("CS2 resolution %dx%d", w, h), Warning: warn}
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if d := rankKey(a) - rankKey(b); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	for _, k := range keys {
		cur := v.Get(k)
		if cur == want[k] {
			continue
		}
		m, _ := videoKey(k)
		label := m.Label
		if label == "" {
			label = k
		}
		plan.Changes = append(plan.Changes, cli.Change{Target: label, From: orNA(cur), To: want[k], Note: "cs2_video.txt " + k})
		v.Set(k, want[k])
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
	if err := journal.WriteFile(c, ss, path, v.Bytes()); err != nil {
		return err
	}
	c.UI.OK("written. If CS2 starts in another resolution, choose %dx%d once in its video menu", w, h)
	return nil
}
