package hw

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/display"
)

func profileOf(t *testing.T, file string, mon *display.MainMonitor) (PCProfile, map[string]Option) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	in, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	p := BuildProfile(in, mon)
	m := map[string]Option{}
	for _, o := range p.Options {
		if o.Why == "" || o.Class == "" || strings.HasPrefix(o.Command, "cs2opt") {
			t.Errorf("incomplete option %+v", o)
		}
		m[o.ID] = o
	}
	return p, m
}

func wantFits(t *testing.T, got map[string]Option, want map[string]string) {
	t.Helper()
	for id, fit := range want {
		if got[id].Fit != fit {
			t.Errorf("%s: fit %q, want %q (%s)", id, got[id].Fit, fit, got[id].Why)
		}
	}
}

func fact(p PCProfile, id string) string {
	for _, f := range p.Facts {
		if f.ID == id {
			return f.Value + " | " + f.Meaning
		}
	}
	return ""
}

func TestProfileDesktopX3D(t *testing.T) {
	mon := &display.MainMonitor{Name: "SYNTHETIC", Current: display.Mode{Width: 1024, Height: 768, RefreshHz: 240}, Native: display.Size{Width: 1920, Height: 1080}, MaxHz: 400, MaxHzNow: 400}
	p, o := profileOf(t, "../gpu/testdata/SYNTHETIC-detect-desktop-5700x3d.json", mon)
	if p.Profile.ID != "competitive" || p.GPUTier != TierHigh || p.Laptop || p.Measured {
		t.Errorf("%+v", p)
	}
	wantFits(t, o, map[string]string{"gamemode": "leave", "power-plan": "try", "xmp": "leave", "undervolt": "try", "nvidia-driver": "try", "refresh": "do"})
	if o["refresh"].Command != "display mode set --refresh 400" {
		t.Errorf("%+v", o["refresh"])
	}
	for _, id := range []string{"memory-channels", "gpu-preference", "affinity", "anti-lag", "reflex-boost"} {
		if _, ok := o[id]; ok {
			t.Errorf("%s does not belong to this PC", id)
		}
	}
	if !strings.Contains(fact(p, "cpu"), "single-CCD") || !strings.Contains(fact(p, "memory"), "two channels") {
		t.Errorf("%+v", p.Facts)
	}
}

func TestProfileIntelHybridAMD(t *testing.T) {
	p, o := profileOf(t, "testdata/SYNTHETIC-detect-desktop-13600k-rx7800xt.json", nil)
	if p.Profile.ID != "competitive" || p.GPUTier != TierHigh {
		t.Errorf("%+v", p.Profile)
	}
	if !strings.Contains(fact(p, "cpu"), "6 fast and 8 efficiency cores") {
		t.Errorf("cpu: %s", fact(p, "cpu"))
	}
	wantFits(t, o, map[string]string{"affinity": "avoid", "anti-lag": "try", "xmp": "do"})
	for _, id := range []string{"nvidia-driver", "undervolt", "refresh"} {
		if _, ok := o[id]; ok {
			t.Errorf("%s does not belong to this PC", id)
		}
	}
	if !strings.Contains(strings.Join(p.Unknown, ";"), "monitor") {
		t.Error("the missing monitor must be named")
	}
}

func TestProfileLaptops(t *testing.T) {
	p, o := profileOf(t, "testdata/detect-laptop-t1000.json", nil)
	if !p.Laptop || p.GPUTier != TierUnknown || !strings.Contains(p.GPU, "T1000") {
		t.Errorf("%+v", p)
	}
	wantFits(t, o, map[string]string{"power-plan": "avoid", "reflex-boost": "avoid", "gpu-preference": "do", "memory-channels": "do"})
	if _, ok := o["undervolt"]; ok {
		t.Error("no power limit advice for laptops")
	}
	p, _ = profileOf(t, "testdata/detect-laptop-nogpu.json", nil)
	if p.Summary == "" || p.Profile.ID == "" {
		t.Errorf("%+v", p)
	}
}

func TestProfileSplitX3DAndEmpty(t *testing.T) {
	in := &Info{CPU: CPU{Name: "AMD Ryzen 9 7950X3D 16-Core Processor", Vendor: "AMD", Cores: 16, Threads: 32, X3D: true, X3DLayout: X3DOneOf2}}
	p := BuildProfile(in, nil)
	fits := map[string]string{}
	for _, o := range p.Options {
		fits[o.ID] = o.Fit
	}
	if fits["gamemode"] != "do" || fits["power-plan"] != "avoid" {
		t.Errorf("%v", fits)
	}
	p = BuildProfile(&Info{}, nil)
	if len(p.Unknown) < 4 || p.Profile.ID != "competitive" {
		t.Errorf("%+v", p)
	}
	if b, _ := json.Marshal(p); strings.Contains(string(b), "null") {
		t.Errorf("null list: %s", b)
	}
}

func TestTierOf(t *testing.T) {
	for name, want := range map[string]Tier{
		"NVIDIA GeForce RTX 3070": TierHigh, "NVIDIA GeForce RTX 4060 Laptop GPU": TierMid, "NVIDIA GeForce RTX 3050": TierEntry,
		"NVIDIA GeForce GTX 1080 Ti": TierMid, "NVIDIA GeForce GTX 1660 SUPER": TierEntry, "NVIDIA GeForce GTX 750 Ti": TierEntry,
		"AMD Radeon RX 7800 XT": TierHigh, "AMD Radeon RX 6600": TierMid, "AMD Radeon RX 580 Series": TierEntry, "AMD Radeon RX 9070 XT": TierHigh, "AMD Radeon RX 9060 XT": TierMid,
		"Intel(R) Arc(TM) B580 Graphics": TierMid, "Intel(R) Arc(TM) A380 Graphics": TierEntry,
		"NVIDIA Quadro T1000 with Max-Q Design": TierUnknown, "NVIDIA RTX A2000": TierUnknown, "": TierUnknown,
	} {
		if got := TierOf(GPU{Name: name}); got != want {
			t.Errorf("%q: %s, want %s", name, got, want)
		}
	}
	if TierOf(GPU{Name: "AMD Radeon(TM) Graphics", Integrated: true}) != TierIntegrated {
		t.Error("integrated")
	}
}

// The advice names commands of other packages: at least their form is checked.
func TestProfileCommandsLookRight(t *testing.T) {
	ok := regexp.MustCompile(`^[a-z0-9 =-]*$`)
	for _, f := range []string{"testdata/detect-laptop-t1000.json", "testdata/SYNTHETIC-detect-desktop-13600k-rx7800xt.json"} {
		p, _ := profileOf(t, f, nil)
		for _, o := range p.Options {
			if !ok.MatchString(o.Command) {
				t.Errorf("%s: %q", o.ID, o.Command)
			}
		}
	}
}
