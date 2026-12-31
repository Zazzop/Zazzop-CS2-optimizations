package cs2

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/live"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// SYNTHETIC game state, in the form Valve documents.
func gsiPost(t *testing.T, port int, token, mapName string) {
	t.Helper()
	body := fmt.Sprintf(`{"auth":{"token":%q},"map":{"name":%q,"mode":"competitive","phase":"live","round":7,"team_ct":{"score":5},"team_t":{"score":2}},"round":{"phase":"live"},"player":{"activity":"playing","state":{"health":87},"match_stats":{"kills":9,"assists":1,"deaths":4}}}`, token, mapName)
	resp, err := http.Post(fmt.Sprintf("http://127.0.0.1:%d/gsi", port), "application/json", bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timeout: " + what)
}

func TestGSIInstallStatusRemove(t *testing.T) {
	tc, _, _, gameCfg := fakeInstall(t)
	tc.SetJSON(true)
	status := func() (s gsiStatus) {
		tc.Stdout.Reset()
		if err := runGSIStatus(tc.Ctx, nil); err != nil {
			t.Fatal(err)
		}
		mustJSON(t, tc.Stdout.String(), &s)
		return s
	}
	if s := status(); s.Installed || s.Reason == "" || s.Listener != "none" {
		t.Errorf("before install: %+v", s)
	}
	applyMode(tc)
	port := freePort(t)
	if err := runGSIInstall(tc.Ctx, []string{"--port", fmt.Sprint(port)}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(gameCfg, gsiFileName)
	orig := readText(t, file)
	if s := status(); !s.Installed || s.Port != port {
		t.Errorf("installed: %+v", s)
	}
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	if s := status(); s.Listener != "another program" {
		t.Errorf("port in use: %+v", s)
	}
	ln.Close()
	if err := runGSIRemove(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	if fileThere(file) {
		t.Fatal("the config is still there")
	}
	st, _ := tc.Journal()
	ss, _ := st.Sessions()
	for _, e := range ss[0].Entries {
		if d := ss[0].Inspect(tc, e); e.Kind == kindFileDelete && d != "as-applied" {
			t.Errorf("drift of the deleted file = %s", d)
		}
	}
	last := ss[0].Entries[len(ss[0].Entries)-1].Seq
	for _, r := range ss[0].RollbackEntries(tc, last) {
		if !r.OK {
			t.Errorf("rollback: %+v", r)
		}
	}
	if readText(t, file) != orig {
		t.Error("rollback did not bring the config back")
	}
	// A file somebody else wrote under our name is not read as ours.
	_ = os.WriteFile(file, []byte(`"x" { "uri" "http://example.com/" }`), 0o644)
	if s := status(); s.Installed || !strings.Contains(s.Reason, "install it again") {
		t.Errorf("foreign file: %+v", s)
	}
}

func TestDeleteHandlerAllowsOnlyOwnFiles(t *testing.T) {
	tc, _, _, gameCfg := fakeInstall(t)
	applyMode(tc)
	ss, err := tc.Session()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(gameCfg, "autoexec.cfg")
	_ = os.MkdirAll(gameCfg, 0o755)
	_ = os.WriteFile(p, []byte("a"), 0o644)
	if err := deleteFile(tc, ss, p); err == nil || !fileThere(p) {
		t.Errorf("autoexec.cfg must never be deleted: %v", err)
	}
}

func TestGSIMonitorAndDashboardShareThePort(t *testing.T) {
	tc, _, _, _ := fakeInstall(t)
	applyMode(tc)
	port := freePort(t)
	if err := runGSIInstall(tc.Ctx, []string{"--port", fmt.Sprint(port)}); err != nil {
		t.Fatal(err)
	}
	g, err := findGSI(tc.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	old := gsiPoll
	gsiPoll = 10 * time.Millisecond
	defer func() { gsiPoll = old }()

	var mu sync.Mutex
	snap := live.Snapshot{Notes: map[string]string{}}
	read := func(f func(live.Snapshot) bool) func() bool {
		return func() bool { mu.Lock(); defer mu.Unlock(); return f(snap) }
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		runGSISource(ctx, tc.Ctx, func(f func(*live.Snapshot)) { mu.Lock(); defer mu.Unlock(); f(&snap) })
	}()
	waitFor(t, "dashboard listens", func() bool { return gsiShared.listening(port) })
	waitFor(t, "waiting note", read(func(s live.Snapshot) bool { return strings.Contains(s.Notes[gsiNote], "waiting") }))

	// The monitor runs in the same window and gets the same data.
	tc.SetJSON(true)
	tc.Stdout.Reset()
	var states []GSIState
	tc.UI.Sink = func(e core.Event) {
		if e.Kind == "data" {
			mu.Lock()
			states = append(states, e.Data.(GSIState))
			mu.Unlock()
		}
	}
	mctx, stop := context.WithCancel(context.Background())
	mc := *tc.Ctx
	mc.Context = mctx
	done := make(chan error, 1)
	go func() { done <- runGSIMonitor(&mc, []string{"--raw"}) }()
	waitFor(t, "second subscriber", func() bool {
		gsiShared.mu.Lock()
		defer gsiShared.mu.Unlock()
		return gsiShared.open[port] != nil && len(gsiShared.open[port].subs) == 2
	})
	gsiPost(t, port, g.token, "de_mirage")
	gsiPost(t, port, g.token, "de_nuke")
	waitFor(t, "dashboard data", read(func(s live.Snapshot) bool {
		return s.Game.GSI && s.Game.Map == "de_nuke" && s.Game.Score == "CT 5 : 2 T" && s.Notes[gsiNote] == ""
	}))
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var res gsiMonitorResult
	if err := json.Unmarshal(tc.Stdout.Bytes(), &res); err != nil {
		t.Fatalf("the monitor must answer with one JSON document: %v\n%s", err, tc.Stdout.String())
	}
	if res.Snapshots != 2 || res.Last == nil || res.Last.Map != "de_nuke" || *res.Last.Health != 87 || len(res.Events) < 3 {
		t.Errorf("result = %+v", res)
	}
	if len(states) != 2 || states[0].Map != "de_mirage" || len(states[0].Events) == 0 {
		t.Errorf("live states = %+v", states)
	}
	if log := readText(t, res.Log); strings.Contains(log, g.token) || !strings.Contains(log, "de_mirage") {
		t.Error("the raw log must have the data and not the key")
	}
	// The dashboard still listens; it lets go of the port when it is hidden.
	if !gsiShared.listening(port) {
		t.Error("the monitor closed the port of the dashboard")
	}
	cancel()
	<-ended
	if gsiShared.listening(port) {
		t.Error("the port stays open")
	}
}

func TestGSISourceExplainsWhyThereIsNoData(t *testing.T) {
	tc, _, _, _ := fakeInstall(t)
	run := func() string {
		snap := live.Snapshot{Notes: map[string]string{}}
		ctx, cancel := context.WithCancel(context.Background())
		runGSISource(ctx, tc.Ctx, func(f func(*live.Snapshot)) { f(&snap); cancel() })
		return snap.Notes[gsiNote]
	}
	if n := run(); !strings.Contains(n, "not installed") {
		t.Errorf("note = %q", n)
	}
	applyMode(tc)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := runGSIInstall(tc.Ctx, []string{"--port", fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)}); err != nil {
		t.Fatal(err)
	}
	if n := run(); !strings.Contains(n, "only one can") {
		t.Errorf("note = %q", n)
	}
	if _, err := gsiShared.subscribe(ln.Addr().(*net.TCPAddr).Port, "x", nil); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("busy port: %v", err)
	}
}
