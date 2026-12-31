package system

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/win/pnp"
)

// syncRunner serialises a FakeRunner, which is not safe for concurrent use.
type syncRunner struct {
	mu sync.Mutex
	r  core.Runner
}

func (s *syncRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.r.Run(ctx, name, args...)
}

func infoCtx(t *testing.T) *cli.TestCtx {
	tc := newCtx(t, false)
	det, err := os.ReadFile("../hw/testdata/detect-laptop-t1000.json")
	if err != nil {
		t.Fatal(err)
	}
	dev, _ := os.ReadFile("../hw/testdata/devices.json")
	tc.Runner.Responses["ps:Win32_PhysicalMemory"] = core.FakeResponse{Out: string(det)}
	tc.Runner.Responses["ps:MSFT_PhysicalDisk"] = core.FakeResponse{Out: string(dev)}
	tc.Runner.Responses["powercfg.exe /list"] = core.FakeResponse{Out: "Power Scheme GUID: 381b4222-f694-41f0-9685-ff5bb260df2e  (Dengeli) *\r\n"}
	tc.Runner.Responses["powercfg.exe /getactivescheme"] = core.FakeResponse{Out: "Güç Düzeni GUID'si: 381b4222-f694-41f0-9685-ff5bb260df2e  (Dengeli)\r\n"}
	tc.Run = &syncRunner{r: tc.Runner}
	tc.SetJSON(true)
	orig := pnp.Enumerate
	pnp.Enumerate = func(bool) ([]pnp.Device, error) { return nil, nil }
	hw.ResetCache()
	t.Cleanup(func() { pnp.Enumerate = orig; hw.ResetCache() })
	return tc
}

func runInfoJSON(t *testing.T, tc *cli.TestCtx) SystemInfo {
	t.Helper()
	tc.Stdout.Reset()
	hw.ResetCache()
	if err := runInfo(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	var r SystemInfo
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatalf("%v: %s", err, tc.Stdout.String())
	}
	return r
}

func TestSystemInfoRemembersOnlyChanges(t *testing.T) {
	tc := infoCtx(t)
	count := func() int {
		st, err := tc.History()
		if err != nil {
			t.Fatal(err)
		}
		rs, _, _ := st.List("hardware")
		return len(rs)
	}
	r := runInfoJSON(t, tc)
	if r.PowerPlan == "" || len(r.Disks) != 3 || len(r.Changes) != 0 || !r.ComparedTo.IsZero() || count() != 1 {
		t.Fatalf("first run: %+v, %d records", r, count())
	}
	if r = runInfoJSON(t, tc); len(r.Changes) != 0 || r.ComparedTo.IsZero() || count() != 1 {
		t.Fatalf("unchanged run stored a snapshot or found changes: %+v", r.Changes)
	}
	dev := tc.Runner.Responses["ps:MSFT_PhysicalDisk"]
	tc.Runner.Responses["ps:MSFT_PhysicalDisk"] = core.FakeResponse{Out: strings.Replace(dev.Out, "4.20.2.0", "4.21.0.0", 1)}
	r = runInfoJSON(t, tc)
	if len(r.Changes) != 1 || r.Changes[0].Before != "driver 4.20.2.0" || r.Changes[0].After != "driver 4.21.0.0" || count() != 2 {
		t.Fatalf("driver update: %+v", r.Changes)
	}
	// A failed query must not look like removed hardware.
	tc.Runner.Responses["ps:MSFT_PhysicalDisk"] = core.FakeResponse{Err: errors.New("access denied")}
	r = runInfoJSON(t, tc)
	if len(r.Changes) != 0 || len(r.Incomplete) != 1 || count() != 2 {
		t.Fatalf("incomplete run: %+v", r)
	}
	if h, rows := r.CSV(); len(h) != 5 || len(rows) < 6 {
		t.Fatal("csv")
	}
}
