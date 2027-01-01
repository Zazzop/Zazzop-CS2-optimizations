package display

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/gpu/nvapi"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

const testMonitor = `\\?\DISPLAY#BNQ7F64#5&1a2b3c&0&UID4352#{e6f07b5f-ee97-4a90-b076-33f57bf4eaa7}`

// fakePC is one monitor whose state really changes.
type fakePC struct {
	p       Path
	modes   []Mode
	hz      int
	log     []string
	stuck   bool  // the driver says yes and keeps its own scaling
	saveErr error // for Save of anything but the first state
	missing bool
	first   Scaling
}

func newPC() *fakePC {
	z := zowie()
	return &fakePC{p: Path{Device: z.Device, MonitorPath: testMonitor, Name: "ZOWIE XL LCD", Connector: "DisplayPort",
		Active: Size{1024, 768}, Signal: Size{1920, 1080}, Native: Size{1920, 1080}, RefreshHz: 144, Scaling: ScalingStretched},
		modes: z.Modes, hz: 144, first: ScalingStretched}
}

func (f *fakePC) Displays() ([]Display, error) {
	d := zowie()
	d.Current = Mode{Width: f.p.Active.Width, Height: f.p.Active.Height, RefreshHz: f.hz, BitsPerPixel: 32}
	return []Display{d}, nil
}
func (f *fakePC) DDCProbe(Display) (string, error) { return "", nil }
func (f *fakePC) Paths() ([]Path, error) {
	if f.missing {
		return nil, nil
	}
	return []Path{f.p}, nil
}
func (f *fakePC) SetScaling(mp string, s Scaling, ph Phase) error {
	if f.missing || mp != testMonitor {
		return errNoSuchMonitor
	}
	f.log = append(f.log, ph.String()+" "+s.String())
	if ph == Save && f.saveErr != nil && s != f.first {
		return f.saveErr
	}
	if ph != Validate && !f.stuck {
		f.p.Scaling = s
	}
	return nil
}
func (f *fakePC) SetMode(dev string, m Mode, ph Phase) error {
	f.log = append(f.log, ph.String()+" "+m.String())
	if ph != Validate {
		f.p.Active, f.hz = Size{m.Width, m.Height}, m.RefreshHz
	}
	return nil
}

type fakeGate struct {
	keepAfter int // polls; -1 = never
	acked     bool
}

func (g *fakeGate) Kept() bool { g.keepAfter--; return g.keepAfter == 0 }
func (g *fakeGate) Ack()       { g.acked = true }
func (g *fakeGate) Close()     {}

func setup(t *testing.T, f *fakePC, g *fakeGate, input string, interactive bool) *cli.TestCtx {
	t.Helper()
	a, c, n, p, v := api, cfg, newGate, pollEvery, nvidiaMode
	t.Cleanup(func() { api, cfg, newGate, pollEvery, nvidiaMode = a, c, n, p, v })
	api, cfg, pollEvery = f, f, time.Millisecond
	newGate = func() (gate, error) { return g, nil }
	nvidiaMode = func(string) (nvapi.ScalingMode, error) { return 2, nil }
	tc := cli.NewTestCtx(t.TempDir(), input, interactive)
	tc.Elevated, tc.Opts.Apply, tc.Opts.Yes = true, true, true
	return tc
}

func TestDescribe(t *testing.T) {
	native := Size{1920, 1080}
	small := Size{1024, 768}
	for _, x := range []struct {
		name       string
		p          Path
		by, result string
	}{
		{"native", Path{Active: native, Signal: native, Native: native, Scaling: 1}, "nobody", "native"},
		{"gpu bars", Path{Active: small, Signal: native, Native: native, Scaling: 4}, "gpu", "black-bars"},
		{"gpu stretched", Path{Active: small, Signal: native, Native: native, Scaling: 3}, "gpu", "stretched"},
		{"gpu centered", Path{Active: small, Signal: native, Native: native, Scaling: 2}, "gpu", "centered"},
		{"gpu same shape", Path{Active: Size{1280, 720}, Signal: native, Native: native, Scaling: 3}, "gpu", "full"},
		{"gpu 1366", Path{Active: Size{1366, 768}, Signal: native, Native: native, Scaling: 4}, "gpu", "full"},
		{"gpu vendor", Path{Active: small, Signal: native, Native: native, Scaling: 5}, "gpu", "unknown"},
		{"monitor", Path{Active: small, Signal: small, Native: native, Scaling: 1}, "monitor", "unknown"},
		{"monitor same shape", Path{Active: Size{1280, 720}, Signal: Size{1280, 720}, Native: native, Scaling: 1}, "monitor", "full"},
		{"both", Path{Active: small, Signal: Size{1280, 1024}, Native: native, Scaling: 4}, "gpu", "unknown"},
		{"rotated", Path{Active: Size{1080, 1920}, Signal: native, Native: native, Scaling: 1, Rotated: true}, "nobody", "native"},
		{"no data", Path{Active: small}, "unknown", "unknown"},
	} {
		if by, r, why := describe(x.p); by != x.by || r != x.result || why == "" {
			t.Errorf("%s: %s %s (%s)", x.name, by, r, why)
		}
	}
}

func TestScalingCommand(t *testing.T) {
	f := newPC()
	tc := setup(t, f, nil, "", false)
	tc.SetJSON(true)
	if err := runScaling(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	var r ScalingReport
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	m := r.Monitors[0]
	if m.Monitor != 1 || !m.Primary || m.Mode != "stretched" || m.ScaledBy != "gpu" || m.NVIDIA != "Force GPU - Full screen" || m.NVIDIAResult != "stretched" || !strings.Contains(m.ControlPanel, "NVIDIA") {
		t.Errorf("%+v", m)
	}
	if len(f.log) != 0 {
		t.Errorf("a read-only command called %v", f.log)
	}
}

func TestScalingPreviewChangesNothing(t *testing.T) {
	f := newPC()
	tc := setup(t, f, nil, "", false)
	tc.Opts.Apply = false
	if err := runScalingSet(tc.Ctx, []string{"--mode", "black-bars"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.log, []string{"check black-bars"}) || f.p.Scaling != ScalingStretched {
		t.Errorf("preview did %v", f.log)
	}
	tc.Opts.Apply, tc.Elevated = true, false
	if err := runScalingSet(tc.Ctx, []string{"--mode", "black-bars"}); !errors.Is(err, cli.ErrNeedAdmin) {
		t.Errorf("want admin error, got %v", err)
	}
	for _, bad := range [][]string{{}, {"--mode", "x"}, {"--mode", "centered", "--confirm-timeout", "0s"}, {"--mode", "centered", "--confirm-timeout", "1h"}, {"--mode", "centered", "--monitor", "7"}} {
		if err := runScalingSet(tc.Ctx, bad); !errors.Is(err, cli.ErrUsage) {
			t.Errorf("%v: %v", bad, err)
		}
	}
	// Already as wanted: no change, no gate.
	if err := runScalingSet(tc.Ctx, []string{"--mode", "stretched"}); err != nil {
		t.Errorf("no-op: %v", err)
	}
}

func TestScalingKeptAndRolledBack(t *testing.T) {
	f, g := newPC(), &fakeGate{keepAfter: 3}
	tc := setup(t, f, g, "", false)
	tc.SetJSON(true)
	if err := runScalingSet(tc.Ctx, []string{"--mode", "black-bars"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"check black-bars", "try black-bars", "save black-bars"}; !slices.Equal(f.log, want) {
		t.Errorf("did %v, want %v", f.log, want)
	}
	var r ScalingSetResult
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil || !r.Kept || r.Reverted || !r.Confirmed || r.Now.Result != "black-bars" || !g.acked {
		t.Errorf("%v %+v acked=%v", err, r, g.acked)
	}
	ss, _ := tc.Session()
	if d := ss.Inspect(context.Background(), ss.Entries[0]); d != journal.DriftNone {
		t.Errorf("drift %s", d)
	}
	for _, x := range ss.Rollback(context.Background()) {
		if !x.OK {
			t.Errorf("%+v", x)
		}
	}
	if f.p.Scaling != ScalingStretched {
		t.Errorf("rollback left %s", f.p.Scaling)
	}
}

func TestScalingGoesBack(t *testing.T) {
	run := func(name string, f *fakePC, g *fakeGate, input string, interactive bool, wantReason string) {
		t.Run(name, func(t *testing.T) {
			tc := setup(t, f, g, input, interactive)
			if name == "cancelled" {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				tc.Context = ctx
			}
			ss, err := tc.Session()
			if err != nil {
				t.Fatal(err)
			}
			o, err := guarded(tc.Ctx, ss, "x", "display scaling keep", 30*time.Millisecond, func() error {
				return ss.Do(tc.Ctx, kindScaling, testMonitor, scalingState{ScalingStretched}, scalingState{ScalingAspect}, func() error {
					return cfg.SetScaling(testMonitor, ScalingAspect, Try)
				})
			}, func() error { return cfg.SetScaling(testMonitor, ScalingAspect, Save) })
			if (err != nil) != (f.saveErr != nil) || o.Kept || !o.Reverted || o.Reason != wantReason || g.acked {
				t.Errorf("%+v %v", o, err)
			}
			if f.p.Scaling != ScalingStretched || ss.Entries[0].State != journal.Reverted {
				t.Errorf("scaling %s, entry %s", f.p.Scaling, ss.Entries[0].State)
			}
		})
	}
	run("timeout", newPC(), &fakeGate{keepAfter: -1}, "", false, "not confirmed in time")
	run("cancelled", newPC(), &fakeGate{keepAfter: -1}, "", false, "cancelled")
	run("answered no", newPC(), &fakeGate{keepAfter: -1}, "n\n", true, "you did not want to keep it")
	broken := newPC()
	broken.saveErr = errors.New("database locked")
	run("save fails", broken, &fakeGate{keepAfter: 1}, "", false, "the change could not be saved")
}

func TestScalingAnsweredYesInTerminal(t *testing.T) {
	f := newPC()
	tc := setup(t, f, &fakeGate{keepAfter: -1}, "y\n", true)
	if err := runScalingSet(tc.Ctx, []string{"--mode", "centered"}); err != nil || f.p.Scaling != ScalingCentered {
		t.Errorf("%v %s", err, f.p.Scaling)
	}
}

func TestDriverKeepsItsOwnScaling(t *testing.T) {
	f := newPC()
	f.stuck = true
	tc := setup(t, f, &fakeGate{keepAfter: 1}, "", false)
	err := runScalingSet(tc.Ctx, []string{"--mode", "black-bars"})
	if err == nil || !strings.Contains(err.Error(), "NVIDIA Control Panel") {
		t.Errorf("must name the control panel: %v", err)
	}
	f = newPC()
	f.p.Scaling = ScalingCustom
	tc = setup(t, f, nil, "", false)
	if err := runScalingSet(tc.Ctx, []string{"--mode", "black-bars"}); !errors.Is(err, errVendorScaling) || len(f.log) != 0 {
		t.Errorf("a setting that cannot be restored must not be changed: %v %v", err, f.log)
	}
}

func TestScalingAtNativeIsNotCalledConfirmed(t *testing.T) {
	f := newPC()
	f.p.Active, f.p.Scaling, f.stuck, f.first = f.p.Native, ScalingIdentity, true, ScalingIdentity
	tc := setup(t, f, &fakeGate{keepAfter: 1}, "", false)
	tc.SetJSON(true)
	if err := runScalingSet(tc.Ctx, []string{"--mode", "black-bars"}); err != nil {
		t.Fatal(err)
	}
	var r ScalingSetResult
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil || !r.Kept || r.Confirmed || len(r.Notes) == 0 {
		t.Errorf("%v %+v", err, r)
	}
}

func TestModeSet(t *testing.T) {
	f := newPC()
	tc := setup(t, f, &fakeGate{keepAfter: 2}, "", false)
	tc.SetJSON(true)
	if err := runModeSet(tc.Ctx, []string{"--width", "1280", "--height", "960"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"check 1280x960 @ 240 Hz", "try 1280x960 @ 240 Hz", "save 1280x960 @ 240 Hz"}
	var r ModeSetResult
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil || !slices.Equal(f.log, want) || !r.Kept || r.Now.RefreshHz != 240 || len(r.Notes) != 0 {
		t.Errorf("%v %+v\n%v", err, r, f.log)
	}
	ss, _ := tc.Session()
	ss.Rollback(context.Background())
	if f.p.Active != (Size{1024, 768}) || f.hz != 144 {
		t.Errorf("rollback left %s @ %d", f.p.Active, f.hz)
	}

	f = newPC()
	tc = setup(t, f, nil, "", false)
	for _, x := range []struct{ args, want string }{
		{"--width 1000 --height 700", "Customize"}, {"--width 1024 --height 768 --refresh 240", "possible: 60 144"}, {"--width 1024", "together"},
	} {
		if err := runModeSet(tc.Ctx, strings.Fields(x.args)); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%s: %v", x.args, err)
		}
	}
	if len(f.log) != 0 {
		t.Errorf("refused modes must not reach Windows: %v", f.log)
	}
	if err := runModeSet(tc.Ctx, []string{"--refresh", "144"}); err != nil || len(f.log) != 0 {
		t.Errorf("already set: %v %v", err, f.log)
	}
}

func TestModeList(t *testing.T) {
	f := newPC()
	tc := setup(t, f, nil, "", false)
	tc.SetJSON(true)
	if err := runMode(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	var r ModeReport
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	m := r.Monitors[0]
	if m.MaxHz != 240 || m.MaxHzNow != 144 || len(m.Resolutions) != 3 || m.Resolutions[0].Size != (Size{1920, 1080}) || m.Resolutions[2].Aspect != "4:3" || m.Resolutions[2].MaxHz != 144 {
		t.Errorf("%+v", m)
	}
}

func TestAspect(t *testing.T) {
	for want, s := range map[string][]Size{"4:3": {{1024, 768}, {1280, 960}, {1440, 1080}}, "16:9": {{1920, 1080}, {1366, 768}}, "16:10": {{1680, 1050}},
		"5:4": {{1280, 1024}}, "21:9": {{2560, 1080}, {3440, 1440}}, "32:9": {{5120, 1440}}, "3:2": {{2256, 1504}}, "1.00:1": {{800, 800}}, "": {{0, 1}}} {
		for _, x := range s {
			if got := Aspect(x.Width, x.Height); got != want {
				t.Errorf("%s: %q, want %q", x, got, want)
			}
		}
	}
}

func TestHandlersRefuse(t *testing.T) {
	e := func(target, b, a string) *journal.Entry {
		return &journal.Entry{Target: target, Before: json.RawMessage(b), After: json.RawMessage(a)}
	}
	for _, x := range []*journal.Entry{
		e(`C:\x`, `{"scaling":1}`, `{"scaling":4}`), e(testMonitor, `{"scaling":5}`, `{"scaling":4}`), e(testMonitor, `{"scaling":1}`, `{"scaling":99}`), e(testMonitor, `x`, `{}`),
	} {
		if (scalingHandler{}).Validate(x) == nil {
			t.Errorf("accepted %s %s %s", x.Target, x.Before, x.After)
		}
	}
	ok := `{"width":1920,"height":1080,"refreshHz":60,"bpp":32}`
	if err := (modeHandler{}).Validate(e(testMonitor, ok, ok)); err != nil {
		t.Error(err)
	}
	if (modeHandler{}).Validate(e(testMonitor, `{}`, ok)) == nil || (modeHandler{}).Validate(e("x", ok, ok)) == nil {
		t.Error("bad mode accepted")
	}
	f := newPC()
	f.missing = true
	setup(t, f, nil, "", false)
	if err := (modeHandler{}).Revert(context.Background(), journal.Env{}, e(testMonitor, ok, ok)); !errors.Is(err, errNoSuchMonitor) || journal.IsCannotUndo(err) {
		t.Errorf("an unplugged monitor can be undone later: %v", err)
	}
}

// Real events, but no display change: a named event is all this creates.
func TestKeepBetweenProcesses(t *testing.T) {
	if r, err := signalKeep(context.Background()); err != nil || r.Kept {
		t.Fatalf("nothing waits: %+v %v", r, err)
	}
	g, err := openGate()
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	if _, err := openGate(); !errors.Is(err, errGateBusy) {
		t.Errorf("a second change must be refused: %v", err)
	}
	if g.Kept() {
		t.Error("confirmed without a confirmation")
	}
	done := make(chan KeepResult)
	go func() { r, _ := signalKeep(context.Background()); done <- r }()
	for end := time.Now().Add(5 * time.Second); !g.Kept() && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	g.Ack()
	if r := <-done; !r.Kept {
		t.Errorf("%+v", r)
	}
}
