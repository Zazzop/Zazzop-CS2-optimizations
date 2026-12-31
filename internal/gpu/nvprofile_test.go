package gpu

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/gpu/nvapi"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

const cs2ProfileName = "Counter-strike 2"

// fakeDriver is the driver's settings on disk. Like the real one, a session
// works on a copy until Save.
type fakeDriver struct {
	nvidia  map[uint32]uint32 // NVIDIA's own values in the CS2 profile
	user    map[uint32]uint32 // the user's values in the CS2 profile
	global  map[uint32]uint32
	noCS2   bool
	saveErr error
	ignore  bool // says yes to Save and keeps nothing
	saves   int
	lastExe string
}

type fakeSession struct {
	f    *fakeDriver
	user map[uint32]uint32
}

func (s *fakeSession) ForApp(exe string) (nvapi.Profile, error) {
	s.f.lastExe = exe
	return s.ByName(cs2ProfileName)
}
func (s *fakeSession) ByName(n string) (nvapi.Profile, error) {
	if s.f.noCS2 || n != cs2ProfileName {
		return nvapi.Profile{}, nvapi.StatusProfileNotFound
	}
	return nvapi.Profile{Name: n, Predefined: true}, nil
}
func (s *fakeSession) Get(_ nvapi.Profile, id uint32) (nvapi.Setting, error) {
	if v, ok := s.user[id]; ok {
		return nvapi.Setting{ID: id, Value: v, From: nvapi.FromProfile, UserSet: true}, nil
	}
	if v, ok := s.f.nvidia[id]; ok {
		return nvapi.Setting{ID: id, Value: v, From: nvapi.FromProfile}, nil
	}
	if v, ok := s.f.global[id]; ok {
		return nvapi.Setting{ID: id, Value: v, From: nvapi.FromGlobal, UserSet: true}, nil
	}
	return nvapi.Setting{}, nvapi.StatusSettingNotFound
}
func (s *fakeSession) Set(_ nvapi.Profile, id, v uint32) error  { s.user[id] = v; return nil }
func (s *fakeSession) Restore(_ nvapi.Profile, id uint32) error { delete(s.user, id); return nil }
func (s *fakeSession) Close()                                   {}
func (s *fakeSession) Save() error {
	if s.f.saveErr != nil {
		return s.f.saveErr
	}
	s.f.saves++
	if !s.f.ignore {
		s.f.user = maps.Clone(s.user)
	}
	return nil
}

func withDriver(t *testing.T, f *fakeDriver) *cli.TestCtx {
	t.Helper()
	tc := newCtx(t)
	old := openDRS
	t.Cleanup(func() { openDRS = old })
	openDRS = func() (driverSettings, error) {
		u := maps.Clone(f.user)
		if u == nil {
			u = map[uint32]uint32{}
		}
		return &fakeSession{f, u}, nil
	}
	return tc
}

const (
	idPower = 0x1057EB71
	idVsync = 0x00A879CF
	idCache = 0x00AC8497
)

func TestDriverProfileRead(t *testing.T) {
	f := &fakeDriver{nvidia: map[uint32]uint32{0x20C1221E: 1}, user: map[uint32]uint32{idPower: 1}, global: map[uint32]uint32{idVsync: 0x60925292, idCache: 8192, 0x10835002: 77777}}
	tc := withDriver(t, f)
	cs2ExeFunc = func(*cli.Ctx) string { return `D:\Steam\cs2.exe` }
	tc.SetJSON(true)
	if err := runNVProfileRead(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	var r DriverProfile
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil || !r.Available || r.FoundBy != `D:\Steam\cs2.exe` {
		t.Fatalf("%v %+v", err, r)
	}
	got := map[string]string{}
	for _, s := range r.Settings {
		got[s.ID] = s.Value + "/" + s.From
		if s.SetForCS2 != (s.ID == "power") {
			t.Errorf("%s: setForCs2 = %v", s.ID, s.SetForCS2)
		}
		if s.Recommendation == "" || s.Class == "" {
			t.Errorf("%s has no recommendation: does the guide row exist?", s.ID)
		}
	}
	for id, want := range map[string]string{"power": "max-performance/cs2 profile", "vsync": "app-controlled/global settings", "shader-cache": "8192 MB/global settings",
		"threaded": "on/cs2 profile", "gsync": "not set/driver default", "max-fps": "unknown value 0x12FD1/global settings"} {
		if got[id] != want {
			t.Errorf("%s: %q, want %q", id, got[id], want)
		}
	}
}

func TestDriverProfileWithoutNVIDIA(t *testing.T) {
	tc := withDriver(t, &fakeDriver{})
	openDRS = func() (driverSettings, error) { return nil, nvapi.ErrNoDriver }
	tc.SetJSON(true)
	if err := runNVProfileRead(tc.Ctx, nil); err != nil || !strings.Contains(tc.Stdout.String(), `"available": false`) {
		t.Errorf("%v %s", err, tc.Stdout)
	}
	if err := runNVProfileApply(tc.Ctx, []string{"--id", "power"}); !errors.Is(err, nvapi.ErrNoDriver) {
		t.Error(err)
	}
}

func TestDriverProfileApplyAndRollback(t *testing.T) {
	// power: NVIDIA has an own value; vsync: the user has one; cache: only global.
	f := &fakeDriver{nvidia: map[uint32]uint32{idPower: 5}, user: map[uint32]uint32{idVsync: 0x47814940}, global: map[uint32]uint32{idCache: 8192}}
	tc := withDriver(t, f)
	args := []string{"--id", "power,vsync"}
	if err := runNVProfileApply(tc.Ctx, args); err != nil || f.saves != 0 {
		t.Fatalf("preview: %v, saves %d", err, f.saves)
	}
	tc.Opts.Apply, tc.Opts.Yes = true, true
	if err := runNVProfileApply(tc.Ctx, args); !errors.Is(err, cli.ErrNeedAdmin) || f.saves != 0 {
		t.Fatalf("without admin: %v", err)
	}
	tc.Elevated = true
	if err := runNVProfileApply(tc.Ctx, args); err != nil {
		t.Fatal(err)
	}
	if err := runNVProfileApply(tc.Ctx, []string{"--id", "shader-cache", "--value", "10240"}); err != nil {
		t.Fatal(err)
	}
	if f.user[idPower] != 1 || f.user[idVsync] != 0x08416747 || f.user[idCache] != 10240 {
		t.Errorf("user values %x", f.user)
	}
	ss, _ := tc.Session()
	if d := ss.Inspect(context.Background(), ss.Entries[0]); d != journal.DriftNone {
		t.Errorf("drift %s", d)
	}
	for _, r := range ss.Rollback(context.Background()) {
		if !r.OK {
			t.Errorf("%+v", r)
		}
	}
	if len(f.user) != 1 || f.user[idVsync] != 0x47814940 {
		t.Errorf("rollback must restore the user's value and leave no other: %x", f.user)
	}
	before := f.saves
	ss.Entries[0].State = journal.Applied
	ss.Rollback(context.Background())
	if f.saves != before {
		t.Error("a second rollback must do nothing")
	}
}

func TestDriverProfileApplyFails(t *testing.T) {
	for name, f := range map[string]*fakeDriver{"save refused": {saveErr: nvapi.StatusNeedsAdmin}, "value not kept": {ignore: true}} {
		tc := withDriver(t, f)
		tc.Opts.Apply, tc.Opts.Yes, tc.Elevated = true, true, true
		if err := runNVProfileApply(tc.Ctx, []string{"--id", "power"}); err == nil {
			t.Errorf("%s: no error", name)
		}
		if ss, _ := tc.Session(); ss.Entries[0].State != journal.Reverted {
			t.Errorf("%s: %s", name, ss.Entries[0].State)
		}
	}
}

func TestDriverProfileArguments(t *testing.T) {
	f := &fakeDriver{user: map[uint32]uint32{idVsync: 0xDEAD}}
	tc := withDriver(t, f)
	for args, want := range map[string]string{
		"": "--id", "--id nope": "unknown setting", "--id low-latency": "choose one", "--id power,vsync --value off": "exactly one", "--id power --value fast": "not possible",
		"--id max-fps --value 5": "not possible", "--id power --value 1": "not possible",
	} {
		if err := runNVProfileApply(tc.Ctx, strings.Fields(args)); !errors.Is(err, cli.ErrUsage) || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", args, err)
		}
	}
	if err := runNVProfileApply(tc.Ctx, []string{"--id", "vsync"}); err == nil || !strings.Contains(err.Error(), "could not restore") {
		t.Errorf("an unknown value cannot be journaled: %v", err)
	}
	f.noCS2 = true
	if err := runNVProfileApply(tc.Ctx, []string{"--id", "power"}); !errors.Is(err, nvapi.StatusProfileNotFound) {
		t.Error(err)
	}
}

func TestDriverHandlerRefuses(t *testing.T) {
	ok := `{"profile":"Counter-strike 2","set":true,"value":1}`
	for _, x := range [][3]string{
		{"0x12345678", ok, ok}, {"power", ok, ok}, {"0x1057EB71", ok, `{"profile":"Counter-strike 2","set":true,"value":77}`},
		{"0x1057EB71", ok, `{"profile":"Base Profile","set":true,"value":1}`}, {"0x1057EB71", `{}`, `{}`}, {"0x1057EB71", `[`, ok},
	} {
		if (drsHandler{}).Validate(&journal.Entry{Target: x[0], Before: json.RawMessage(x[1]), After: json.RawMessage(x[2])}) == nil {
			t.Errorf("accepted %v", x)
		}
	}
	e := &journal.Entry{Target: "0x1057EB71", Before: json.RawMessage(ok), After: json.RawMessage(ok)}
	if err := (drsHandler{}).Validate(e); err != nil {
		t.Error(err)
	}
	withDriver(t, &fakeDriver{noCS2: true})
	if err := (drsHandler{}).Revert(context.Background(), journal.Env{}, e); !journal.IsCannotUndo(err) {
		t.Errorf("a profile that is gone cannot be restored: %v", err)
	}
}
