package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// testApp has one reading and one changing command. applied counts changes.
func testApp(applied *int) *cli.App {
	a := cli.NewApp()
	a.Add(&cli.Command{Path: "look", Summary: "reads", Run: func(c *cli.Ctx, args []string) error {
		fs := c.Flags("look", "")
		wait := fs.Bool("wait", false, "wait for cancel")
		if err := cli.Parse(fs, args, false); err != nil {
			return err
		}
		c.UI.Info("looking")
		if *wait {
			<-c.Done()
			return cli.ErrCancelled
		}
		return c.Emit(map[string]int{"n": 1}, nil)
	}}, &cli.Command{Path: "change", Summary: "changes", Mutates: true, Run: func(c *cli.Ctx, args []string) error {
		fs := c.Flags("change", "")
		_ = fs.Int("to", 0, "value")
		if err := cli.Parse(fs, args, false); err != nil {
			return err
		}
		if c.Opts.Apply {
			if !c.Elevated {
				return cli.ErrNeedAdmin
			}
			*applied++
		}
		return c.Emit(cli.Plan{Title: "change", Applied: c.Opts.Apply}, nil)
	}})
	a.Add(Commands(a)...)
	return a
}

func testServer(t *testing.T, applied *int) (*server, *httptest.Server, *http.Client) {
	t.Helper()
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	s := newServer(testApp(applied), tc.Ctx, "")
	ts := httptest.NewServer(s.handler())
	t.Cleanup(ts.Close)
	s.host = strings.TrimPrefix(ts.URL, "http://")
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return s, ts, cl
}

func call(t *testing.T, s *server, method, path, body string, edit func(*http.Request)) (int, string) {
	t.Helper()
	r := httptest.NewRequest(method, "http://"+s.host+path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: cookieName, Value: s.token})
	if method == http.MethodPost {
		r.Header.Set("X-CS2OPT", "1")
	}
	if edit != nil {
		edit(r)
	}
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func runJob(t *testing.T, s *server, body string) *Job {
	t.Helper()
	code, out := call(t, s, "POST", "/api/run", body, nil)
	if code != 202 {
		t.Fatalf("run %s: %d %s", body, code, out)
	}
	var j Job
	if err := json.Unmarshal([]byte(out), &j); err != nil {
		t.Fatal(err)
	}
	s.jobs.wg.Wait()
	return s.jobs.get(j.ID)
}

func TestOnlyOurOwnPageMayCall(t *testing.T) {
	n := 0
	s, _, _ := testServer(t, &n)
	for name, x := range map[string]struct {
		method string
		edit   func(*http.Request)
		want   int
	}{
		"ours":           {"POST", nil, 202},
		"no cookie":      {"POST", func(r *http.Request) { r.Header.Del("Cookie") }, 401},
		"wrong cookie":   {"POST", func(r *http.Request) { r.Header.Set("Cookie", cookieName+"=x") }, 401},
		"dns rebinding":  {"POST", func(r *http.Request) { r.Host = "evil.example:80" }, 403},
		"foreign origin": {"POST", func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }, 403},
		"null origin":    {"POST", func(r *http.Request) { r.Header.Set("Origin", "null") }, 403},
		"cross site":     {"POST", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403},
		"plain form":     {"POST", func(r *http.Request) { r.Header.Del("X-CS2OPT") }, 403},
	} {
		if code, out := call(t, s, x.method, "/api/run", `{"argv":["look"]}`, x.edit); code != x.want {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
	for _, p := range []string{"/", "/api/state", "/api/jobs", "/api/commands", "/api/events"} {
		if code, _ := call(t, s, "GET", p, "", func(r *http.Request) { r.Header.Del("Cookie") }); code != 401 {
			t.Errorf("%s without cookie: %d", p, code)
		}
	}
	s.jobs.wg.Wait()
}

func TestStartAddressWorksOnce(t *testing.T) {
	n := 0
	s, ts, cl := testServer(t, &n)
	get := func(tok string) *http.Response {
		res, err := cl.Get(ts.URL + "/start?t=" + tok)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res
	}
	if r := get("wrong"); r.StatusCode != 403 {
		t.Errorf("wrong token: %d", r.StatusCode)
	}
	r := get(s.start)
	if r.StatusCode != 303 || len(r.Cookies()) != 1 || !r.Cookies()[0].HttpOnly || r.Cookies()[0].SameSite != http.SameSiteStrictMode {
		t.Errorf("first use: %d %v", r.StatusCode, r.Cookies())
	}
	if r := get(s.start); r.StatusCode != 403 || len(r.Cookies()) != 0 {
		t.Errorf("second use: %d", r.StatusCode)
	}
}

func TestChangeNeedsAPreviewOfTheSameArguments(t *testing.T) {
	n := 0
	s, _, _ := testServer(t, &n)
	s.base.Elevated = true
	for _, body := range []string{`{"argv":["change"],"apply":true}`, `{"argv":["change"],"apply":true,"preview":"nope"}`} {
		if code, _ := call(t, s, "POST", "/api/run", body, nil); code != 409 {
			t.Errorf("%s: %d", body, code)
		}
	}
	p := runJob(t, s, `{"argv":["change","--to","1"]}`)
	if p.State != Done || n != 0 {
		t.Fatalf("preview: %+v, %d changes", p, n)
	}
	if code, _ := call(t, s, "POST", "/api/run", `{"argv":["change","--to","2"],"apply":true,"preview":"`+p.ID+`"}`, nil); code != 409 {
		t.Errorf("other arguments than previewed: %d", code)
	}
	if j := runJob(t, s, `{"argv":["change","--to","1"],"apply":true,"preview":"`+p.ID+`"}`); j.State != Done || n != 1 {
		t.Errorf("apply: %+v, %d changes", j, n)
	}
}

func TestRequestsCannotSetGlobalFlags(t *testing.T) {
	n := 0
	s, _, _ := testServer(t, &n)
	s.base.Elevated = true
	for _, argv := range []string{`["change","--apply"]`, `["change","--yes"]`, `["look","--out","x.json"]`, `["look","--"]`, `["elevated-run"]`, `["nothing"]`, `[]`} {
		if code, out := call(t, s, "POST", "/api/run", `{"argv":`+argv+`}`, nil); code != 400 {
			t.Errorf("%s: %d %s", argv, code, out)
		}
	}
	if code, _ := call(t, s, "POST", "/api/run", `{"argv":["look"],"apply":true}`, nil); code != 400 {
		t.Error("apply on a reading command must be refused")
	}
	if n != 0 {
		t.Errorf("%d changes", n)
	}
}

func TestCancel(t *testing.T) {
	n := 0
	s, _, _ := testServer(t, &n)
	_, out := call(t, s, "POST", "/api/run", `{"argv":["look","--wait"]}`, nil)
	var j Job
	_ = json.Unmarshal([]byte(out), &j)
	if !s.jobs.busy() {
		t.Error("not running")
	}
	// Without this the cancel often arrived before the command had begun: right
	// for the user, but then there is no log to check.
	for i := 0; i < 250 && len(s.jobs.get(j.ID).Log) == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	call(t, s, "POST", "/api/jobs/"+j.ID+"/cancel", "", nil)
	s.jobs.wg.Wait()
	if got := s.jobs.get(j.ID); got.State != Cancelled || len(got.Log) == 0 {
		t.Errorf("%+v", got)
	}
}

// While a new picture waits for its confirmation, "keep" must run at once:
// next to the change, and even when long measurements take every slot.
func TestKeepRunsDuringAChange(t *testing.T) {
	a := cli.NewApp()
	kept := make(chan struct{})
	a.Add(&cli.Command{Path: "display mode set", Mutates: true, Run: func(c *cli.Ctx, _ []string) error {
		if c.Opts.Apply {
			select {
			case <-kept:
			case <-time.After(10 * time.Second):
				return errors.New("not confirmed")
			}
		}
		return c.Emit(1, nil)
	}}, &cli.Command{Path: "display mode keep", Run: func(c *cli.Ctx, _ []string) error { close(kept); return nil }},
		&cli.Command{Path: "long", Run: func(c *cli.Ctx, _ []string) error { <-c.Done(); return cli.ErrCancelled }})
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	tc.Ctx.Elevated = true
	s := newServer(a, tc.Ctx, "127.0.0.1:1")
	p := runJob(t, s, `{"argv":["display","mode","set"]}`)
	start := func(body string) *Job {
		code, out := call(t, s, "POST", "/api/run", body, nil)
		var j Job
		if err := json.Unmarshal([]byte(out), &j); err != nil || code != 202 {
			t.Fatalf("%s: %d %s", body, code, out)
		}
		return &j
	}
	var long []*Job
	for range maxReads {
		long = append(long, start(`{"argv":["long"]}`))
	}
	for i := 0; i < 250 && len(s.jobs.reads) < maxReads; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	change := start(`{"argv":["display","mode","set"],"apply":true,"preview":"` + p.ID + `"}`)
	start(`{"argv":["display","mode","keep"]}`)
	for i := 0; i < 250 && s.jobs.get(change.ID).State == Running; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if j := s.jobs.get(change.ID); j.State != Done {
		t.Errorf("%+v", j)
	}
	for _, j := range long {
		s.jobs.stop(j.ID)
	}
	s.jobs.wg.Wait()
}

// The elevated side runs in this process instead of behind the UAC prompt;
// connection, token, events, result and cancel are the real ones.
func TestElevatedRoundTrip(t *testing.T) {
	n := 0
	s, _, _ := testServer(t, &n)
	old := startElevated
	defer func() { startElevated = old }()
	startElevated = func(args []string) (windows.Handle, error) {
		child := cli.NewTestCtx(t.TempDir(), "", false) // a process of its own, as in real life
		child.Elevated = true
		go s.app.Execute(child.Ctx, args)
		return 0, nil
	}
	p := runJob(t, s, `{"argv":["change","--to","1"]}`)
	j := runJob(t, s, `{"argv":["change","--to","1"],"apply":true,"preview":"`+p.ID+`"}`)
	if j.State != Done || !j.Elevated || n != 1 || !bytes.Contains(j.Result, []byte(`"applied":true`)) {
		t.Errorf("%+v %s, %d changes", j, j.Result, n)
	}
	if j := runJob(t, s, `{"argv":["look"],"admin":true}`); j.State != Done || !j.Elevated || len(j.Log) != 2 || j.Log[1].Text != "looking" {
		t.Errorf("%+v", j)
	}
	_, out := call(t, s, "POST", "/api/run", `{"argv":["look","--wait"],"admin":true}`, nil)
	var w Job
	_ = json.Unmarshal([]byte(out), &w)
	for i := 0; i < 100 && len(s.jobs.get(w.ID).Log) < 2; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	s.jobs.stop(w.ID)
	s.jobs.wg.Wait()
	if got := s.jobs.get(w.ID); got.State != Cancelled {
		t.Errorf("cancel: %+v", got)
	}
	startElevated = func([]string) (windows.Handle, error) { return 0, core.ErrDeclined }
	if j := runJob(t, s, `{"argv":["change","--to","1"],"apply":true,"preview":"`+p.ID+`"}`); j.State != Cancelled || n != 1 || !strings.Contains(j.Error, "declined") {
		t.Errorf("declined prompt: %+v", j)
	}
}

func TestElevatedRunRefusesOtherHosts(t *testing.T) {
	n := 0
	a := testApp(&n)
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	for _, addr := range []string{"192.0.2.1:80", "localhost:80", "[::1]:80", "x"} {
		if code := a.Execute(tc.Ctx, []string{"elevated-run", "--connect", addr, "--token", "x", "--", "look"}); code != cli.ExitUsage {
			t.Errorf("%s: %d", addr, code)
		}
	}
}

func TestFlagsOfACommand(t *testing.T) {
	n := 0
	s, _, _ := testServer(t, &n)
	code, out := call(t, s, "GET", "/api/commands?path=change", "", nil)
	var ci CommandInfo
	if err := json.Unmarshal([]byte(out), &ci); code != 200 || err != nil || len(ci.Flags) != 1 || ci.Flags[0].Name != "to" || !ci.Mutates {
		t.Errorf("%d %s", code, out)
	}
	if _, out := call(t, s, "GET", "/api/commands", "", nil); strings.Contains(out, "elevated-run") {
		t.Error("internal command is listed")
	}
}

func TestIdle(t *testing.T) {
	n := 0
	s, _, _ := testServer(t, &n)
	if s.idle(time.Minute) || !s.idle(-1) {
		t.Error("idle rule")
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := httptest.NewRequest("GET", "/api/events", nil).WithContext(ctx)
	done := make(chan struct{})
	go func() { s.events(httptest.NewRecorder(), r); close(done) }()
	for i := 0; i < 100 && !s.watched(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if s.idle(-1) {
		t.Error("idle with a window")
	}
	cancel()
	<-done
	if s.watched() || !s.idle(-1) {
		t.Error("window not removed")
	}
}
