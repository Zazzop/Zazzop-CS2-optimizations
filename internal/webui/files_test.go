package webui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// A command that changes no setting may still ask first (a download, a test
// that uses data). The window shows the question and answers it.
func TestQuestionOfAReadingCommand(t *testing.T) {
	n, runs := 0, 0
	s, _, _ := testServer(t, &n)
	s.app.Add(&cli.Command{Path: "fetch", Summary: "asks", Run: func(c *cli.Ctx, args []string) error {
		if !c.UI.Confirm("Download 5 MB?", c.Opts.Yes) {
			return cli.ErrCancelled
		}
		runs++
		return c.Emit(1, nil)
	}})
	q := runJob(t, s, `{"argv":["fetch"]}`)
	if q.State != Cancelled || q.Question != "Download 5 MB?" || runs != 0 {
		t.Fatalf("question: %+v, %d runs", q, runs)
	}
	for _, body := range []string{`{"argv":["fetch"],"confirm":"nope"}`, `{"argv":["look"],"confirm":"` + q.ID + `"}`} {
		if code, _ := call(t, s, "POST", "/api/run", body, nil); code != 409 {
			t.Errorf("%s: %d", body, code)
		}
	}
	if j := runJob(t, s, `{"argv":["fetch"],"confirm":"`+q.ID+`"}`); j.State != Done || runs != 1 {
		t.Errorf("answered: %+v, %d runs", j, runs)
	}
}

// cs2opt's own data is changed without administrator rights, but not without
// a preview.
func TestOwnDataNeedsNoAdministrator(t *testing.T) {
	n, applied := 0, 0
	s, _, _ := testServer(t, &n)
	s.app.Add(&cli.Command{Path: "data repair", Summary: "own data", Run: func(c *cli.Ctx, args []string) error {
		if c.Opts.Apply && c.Opts.Yes {
			applied++
		}
		return c.Emit(map[string]bool{"repaired": c.Opts.Apply}, nil)
	}})
	if code, _ := call(t, s, "POST", "/api/run", `{"argv":["data","repair"],"apply":true}`, nil); code != 409 {
		t.Errorf("without preview: %d", code)
	}
	p := runJob(t, s, `{"argv":["data","repair"]}`)
	if j := runJob(t, s, `{"argv":["data","repair"],"apply":true,"preview":"`+p.ID+`"}`); j.State != Done || j.Elevated || applied != 1 {
		t.Errorf("%+v, %d applied", j, applied)
	}
	_, out := call(t, s, "GET", "/api/commands?path=data+repair", "", nil)
	var ci CommandInfo
	if json.Unmarshal([]byte(out), &ci) != nil || !ci.Mutates || !ci.NoAdmin {
		t.Errorf("%s", out)
	}
}

func TestPrefs(t *testing.T) {
	n := 0
	s, _, _ := testServer(t, &n)
	if err := os.MkdirAll(s.base.Paths.Data, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, out := call(t, s, "POST", "/api/prefs", `{"language":"tr"}`, nil); code != 200 {
		t.Fatalf("%d %s", code, out)
	}
	if code, _ := call(t, s, "POST", "/api/prefs", `{"language":"xx"}`, nil); code != 400 {
		t.Errorf("unknown language: %d", code)
	}
	if _, out := call(t, s, "GET", "/api/state", "", nil); !strings.Contains(out, `"language":"tr"`) || !strings.Contains(out, "exports") {
		t.Errorf("state: %s", out)
	}
}

func TestOpenStaysInTheDataFolder(t *testing.T) {
	n := 0
	s, _, _ := testServer(t, &n)
	old := show
	defer func() { show = old }()
	var shown string
	show = func(p string, dir bool) error { shown = p; return nil }
	dir := filepath.Join(s.base.Paths.Data, "reports")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	post := func(path string) int {
		b, _ := json.Marshal(map[string]string{"path": path})
		code, _ := call(t, s, "POST", "/api/open", string(b), nil)
		return code
	}
	if code := post("reports"); code != 200 || shown != dir {
		t.Errorf("reports: %d %q", code, shown)
	}
	shown = ""
	for path, want := range map[string]int{`..`: 403, `reports\..\..`: 403, os.Getenv("SystemRoot"): 403, `\\host\share`: 403, "missing": 404} {
		if code := post(path); code != want || shown != "" {
			t.Errorf("%s: %d %q", path, code, shown)
		}
	}
}

// A hidden window keeps only its job connection: nothing is sampled then.
func TestHiddenWindowStopsSampling(t *testing.T) {
	n := 0
	s, _, _ := testServer(t, &n)
	open := func(kind string) (*httptest.ResponseRecorder, func()) {
		ctx, cancel := context.WithCancel(context.Background())
		w, done := httptest.NewRecorder(), make(chan struct{})
		go func() {
			s.events(w, httptest.NewRequest("GET", "/api/events?stream="+kind, nil).WithContext(ctx))
			close(done)
		}()
		time.Sleep(50 * time.Millisecond)
		return w, func() { cancel(); <-done }
	}
	jw, closeJobs := open("jobs")
	if s.watched() || s.idle(-1) {
		t.Error("a job connection must keep the server alive without sampling")
	}
	lw, closeLive := open("live")
	if !s.watched() {
		t.Error("live connection not counted")
	}
	s.send("live", 1)
	s.send("job", 2)
	time.Sleep(50 * time.Millisecond)
	closeLive()
	closeJobs()
	if j, l := jw.Body.String(), lw.Body.String(); strings.Contains(j, "event: live") || !strings.Contains(j, "event: job") ||
		strings.Contains(l, "event: job") || !strings.Contains(l, "event: live") {
		t.Errorf("jobs %q, live %q", j, l)
	}
}

func TestContentTypes(t *testing.T) {
	h := typed(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) }))
	for path, want := range map[string]string{"/js/app.js": "text/javascript", "/a.css": "text/css", "/i.svg": "image/svg+xml", "/s/en.json": "application/json"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, want) {
			t.Errorf("%s: %s", path, got)
		}
	}
}
