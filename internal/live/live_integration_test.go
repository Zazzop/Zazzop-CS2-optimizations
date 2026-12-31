//go:build integration

package live

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

func cpuTime() time.Duration {
	var c, e, k, u windows.Filetime
	_ = windows.GetProcessTimes(windows.CurrentProcess(), &c, &e, &k, &u)
	f := func(t windows.Filetime) time.Duration {
		return time.Duration(uint64(t.HighDateTime)<<32|uint64(t.LowDateTime)) * 100
	}
	return f(k) + f(u)
}

// Read-only. Measures what the collector costs: go test -tags integration -run Cost -v ./internal/live/
func TestIntegrationCost(t *testing.T) {
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	tc.Run, tc.Reg, tc.Paths.Data = core.ExecRunner{}, core.WinRegistry{}, filepath.Join(t.TempDir(), "d")
	all := sources
	defer func() { sources = all }()
	sets := map[string][]Source{"all": all}
	for _, s := range all {
		sets[s.Name] = []Source{s}
	}
	const span, warm = 33 * time.Second, 3 // the first seconds open the sources
	for name, set := range sets {
		sources = set
		ctx, cancel := context.WithTimeout(context.Background(), span)
		var last Snapshot
		n := 0
		start := cpuTime()
		var before time.Duration
		var from time.Time
		Run(ctx, tc.Ctx, time.Second, func() bool { return true }, func(s Snapshot) {
			if last, n = s, n+1; n == warm {
				before, from = cpuTime(), time.Now()
			}
		})
		used, wall := cpuTime()-before, time.Since(from)
		cancel()
		t.Logf("%s: start %v, then %v CPU time in %.0f s = %.2f %% of one core", name, before-start, used, wall.Seconds(), 100*used.Seconds()/wall.Seconds())
		b, _ := json.Marshal(last)
		t.Logf("  %s", b)
	}
}
