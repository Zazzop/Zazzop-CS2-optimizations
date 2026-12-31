package display

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

const zowieWMI = `[{"Instance":"DISPLAY\\BNQ7F64\\5&1","Active":true,"Manufacturer":[66,78,81,0],"Product":[55,70,54,52],"Name":[90,79,87,73,69,32,88,76,32,76,67,68,0],"Year":2023}]`

func showProfile(t *testing.T, f *fakePC, id string) MonitorProfile {
	t.Helper()
	tc := setup(t, f, nil, "", false)
	tc.Runner.Responses["ps:WmiMonitorID"] = core.FakeResponse{Out: zowieWMI}
	tc.SetJSON(true)
	if err := runProfileShow(tc.Ctx, []string{id}); err != nil {
		t.Fatal(err)
	}
	var r ProfileReport
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil || len(r.Profiles) != 1 {
		t.Fatalf("%v %s", err, tc.Stdout)
	}
	return r.Profiles[0]
}

func TestProfileSteps(t *testing.T) {
	p := showProfile(t, newPC(), "black-bars-1024x768")
	if !p.Fits || !strings.Contains(p.Reason, "at most 144 Hz") {
		t.Errorf("%v %s", p.Fits, p.Reason)
	}
	var cmds []string
	for _, s := range p.Steps {
		if s.SetByHand == (s.Command != "") || s.SetByHand && s.Where == "" {
			t.Errorf("a step is either a command or by hand: %+v", s)
		}
		if s.Command != "" {
			cmds = append(cmds, s.Command)
		}
	}
	if want := "display scaling set --mode black-bars --monitor 1|cs2 resolution set --width 1024 --height 768 --mode fullscreen"; strings.Join(cmds, "|") != want {
		t.Errorf("commands %q", cmds)
	}
	z := showProfile(t, newPC(), "zowie")
	if !z.Fits || !strings.Contains(z.Reason, "XL2540K or XL2546K or XL2546X fits") {
		t.Errorf("240 Hz ZOWIE: %v %s", z.Fits, z.Reason)
	}
	for _, s := range z.Steps {
		if strings.Contains(s.Title, "DyAc") && (!s.SetByHand || len(s.Sources) == 0) {
			t.Errorf("DyAc cannot be set by a program: %+v", s)
		}
	}
}

func TestGuessMonitor(t *testing.T) {
	m := func(name string, hz int) MonitorModes { return MonitorModes{Monitor: 1, Name: name, MaxHz: hz} }
	if g := guessMonitor(m("DELL P2419H", 75), Display{Maker: "DEL"}); g.Zowie || !strings.Contains(g.Note, "not a ZOWIE") {
		t.Errorf("%+v", g)
	}
	if g := guessMonitor(m("BenQ EX2510", 144), Display{Maker: "BNQ"}); g.Zowie || !strings.Contains(g.Note, "BenQ") {
		t.Errorf("%+v", g)
	}
	if g := guessMonitor(m("ZOWIE XL LCD", 400), Display{}); len(g.Possible) != 1 || g.Possible[0].Model != "XL2566X+" {
		t.Errorf("%+v", g)
	}
	if g := guessMonitor(m("ZOWIE XL LCD", 60), Display{}); len(g.Possible) != 0 || !strings.Contains(g.Note, "cable") {
		t.Errorf("%+v", g)
	}
	if g := guessMonitor(m("ZOWIE XL2546X+", 240), Display{}); len(g.Possible) != 1 || g.Possible[0].Model != "XL2546X+" {
		t.Errorf("a full name decides: %+v", g)
	}
	for _, z := range zowieModels {
		if !strings.HasPrefix(z.Source, "https://zowie.benq.com/") {
			t.Errorf("%s has no source", z.Model)
		}
	}
}

func TestProfilesList(t *testing.T) {
	f := newPC()
	tc := setup(t, f, nil, "", false)
	tc.SetJSON(true)
	if err := runProfiles(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	var r ProfileReport
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil || len(r.Profiles) != len(monitorProfiles()) || r.Monitor == nil {
		t.Fatalf("%v %s", err, tc.Stdout)
	}
	if err := runProfileShow(tc.Ctx, []string{"nope"}); !errors.Is(err, cli.ErrUsage) {
		t.Error(err)
	}
	if len(f.log) != 0 {
		t.Errorf("read-only commands called %v", f.log)
	}
}
