// Package webui is the app window: a local web server that only this PC can
// reach, and a browser window without address bar that shows it.
//
// The server has no features of its own. Every button runs a cs2opt command,
// the same one that the command line offers, and shows its JSON result. A
// change is accepted only after a preview with the same arguments.
package webui

import (
	"bufio"
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/live"
)

//go:embed static
var staticFiles embed.FS

const cookieName = "cs2opt_session"

func noInput() *bufio.Reader { return bufio.NewReader(strings.NewReader("")) }

type server struct {
	app   *cli.App
	base  *cli.Ctx
	jobs  *jobs
	host  string // 127.0.0.1:port
	start string // single-use token in the first address
	token string // session cookie

	mu      sync.Mutex
	used    bool
	clients map[chan sse]stream
	seen    time.Time // last time a window was connected
	lastPic []byte    // newest live snapshot
}

// stream says which events a connection wants. The window closes its live
// connection while it is hidden, so nothing is sampled during a match, and
// keeps the job connection, so the server knows that the window still exists.
type stream struct{ jobs, live bool }

type sse struct {
	name string
	data []byte
}

func newServer(app *cli.App, base *cli.Ctx, host string) *server {
	s := &server{app: app, base: base, host: host, start: newID() + newID(), token: newID() + newID() + newID(),
		clients: map[chan sse]stream{}, seen: time.Now()}
	s.jobs = newJobs(app, base, func(u JobUpdate) { s.send("job", u) })
	return s
}

func (s *server) url() string { return "http://" + s.host + "/start?t=" + s.start }

// send queues an event for every connected window. A window that does not
// read fast enough loses live samples, never job updates: it is disconnected
// and reads the current state again when it reconnects.
func (s *server) send(name string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == "live" {
		s.lastPic = b
	}
	for ch, want := range s.clients {
		if (name == "live" && !want.live) || (name != "live" && !want.jobs) {
			continue
		}
		select {
		case ch <- sse{name, b}:
		default:
			if name != "live" {
				delete(s.clients, ch)
				close(ch)
			}
		}
	}
}

func (s *server) handler() http.Handler {
	sub, _ := fs.Sub(staticFiles, "static")
	files := typed(http.FileServerFS(sub))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /start", s.begin)
	mux.Handle("GET /", s.auth(files))
	mux.Handle("GET /api/state", s.auth(http.HandlerFunc(s.state)))
	mux.Handle("GET /api/commands", s.auth(http.HandlerFunc(s.commands)))
	mux.Handle("GET /api/events", s.auth(http.HandlerFunc(s.events)))
	mux.Handle("GET /api/jobs", s.auth(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { reply(w, 200, s.jobs.all()) })))
	mux.Handle("GET /api/jobs/{id}", s.auth(http.HandlerFunc(s.job)))
	mux.Handle("POST /api/jobs/{id}/cancel", s.auth(http.HandlerFunc(s.cancel)))
	mux.Handle("POST /api/run", s.auth(http.HandlerFunc(s.run)))
	mux.Handle("POST /api/prefs", s.auth(http.HandlerFunc(s.setPrefs)))
	mux.Handle("POST /api/open", s.auth(http.HandlerFunc(s.open)))
	return s.guard(mux)
}

// guard rejects every request that does not come from our own page. Another
// web page can make the browser send requests to 127.0.0.1; it cannot forge
// these headers. The Host check stops DNS rebinding.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; manifest-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		if r.Host != s.host {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+s.host {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			http.Error(w, "wrong site", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("X-CS2OPT") != "1" {
			http.Error(w, "missing header", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// begin exchanges the single-use token of the first address for a cookie.
// The address is visible to other programs of this user, the cookie is not.
func (s *server) begin(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	ok := !s.used && subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(s.start)) == 1
	s.used = s.used || ok
	s.mu.Unlock()
	if !ok {
		http.Error(w, "This address works only once. Start cs2opt again.", http.StatusForbidden)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.token)) != 1 {
			http.Error(w, "not signed in: start cs2opt again", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func replyError(w http.ResponseWriter, code int, err error) {
	reply(w, code, map[string]string{"error": err.Error()})
}

func (s *server) state(w http.ResponseWriter, _ *http.Request) {
	reply(w, 200, map[string]any{"build": core.BuildInfo(), "elevated": s.base.Elevated, "foreignUser": s.base.ForeignUserSID != "",
		"dataDir": s.base.Paths.Data, "stateDir": s.base.Paths.State, "exportDir": s.exportDir(), "prefs": s.readPrefs()})
}

// CommandInfo describes one command for the window.
type CommandInfo struct {
	Path    string     `json:"path"`
	Group   string     `json:"group"`
	Summary string     `json:"summary"`
	Usage   string     `json:"usage,omitempty"`
	Mutates bool       `json:"mutates"`
	NoAdmin bool       `json:"noAdmin,omitempty"` // changes only cs2opt's own data
	AliasOf string     `json:"aliasOf,omitempty"`
	Flags   []FlagInfo `json:"flags,omitempty"`
}

// FlagInfo describes one flag of a command.
type FlagInfo struct {
	Name    string `json:"name"`
	Usage   string `json:"usage"`
	Default string `json:"default,omitempty"`
	Bool    bool   `json:"bool,omitempty"`
}

func (s *server) commands(w http.ResponseWriter, r *http.Request) {
	out := []CommandInfo{}
	for _, c := range s.app.Commands() {
		if c.Hidden {
			continue
		}
		ci := CommandInfo{Path: c.Path, Group: strings.Fields(c.Path)[0], Summary: c.Summary, Usage: c.Usage,
			Mutates: c.Mutates || ownData[c.Path], NoAdmin: ownData[c.Path], AliasOf: c.AliasOf}
		if r.URL.Query().Get("path") == c.Path {
			ci.Flags = s.flags(r.Context(), c)
			reply(w, 200, ci)
			return
		}
		out = append(out, ci)
	}
	if r.URL.Query().Has("path") {
		replyError(w, 404, errors.New("unknown command"))
		return
	}
	reply(w, 200, out)
}

// flags asks a command for its --help: it registers its flags, sees the
// request for help and returns before it does anything.
func (s *server) flags(ctx context.Context, cmd *cli.Command) []FlagInfo {
	var out []FlagInfo
	ui := &core.UI{Out: discard{}, Err: discard{}, In: noInput(), NoColor: true}
	c := s.base.Fork(ctx, ui, cli.Options{}, nil)
	c.OnFlags = func(fs *flag.FlagSet) {
		fs.VisitAll(func(f *flag.Flag) {
			b, _ := f.Value.(interface{ IsBoolFlag() bool })
			out = append(out, FlagInfo{Name: f.Name, Usage: f.Usage, Default: f.DefValue, Bool: b != nil && b.IsBoolFlag()})
		})
	}
	_ = cmd.Run(c, []string{"--help"})
	return out
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

func (s *server) run(w http.ResponseWriter, r *http.Request) {
	var req request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		replyError(w, 400, err)
		return
	}
	j, err := s.jobs.start(req)
	switch {
	case errors.Is(err, errBusy) || errors.Is(err, errNoPlan) || errors.Is(err, errNoAsk):
		replyError(w, 409, err)
	case err != nil:
		replyError(w, 400, err)
	default:
		reply(w, 202, j)
	}
}

func (s *server) job(w http.ResponseWriter, r *http.Request) {
	if j := s.jobs.get(r.PathValue("id")); j != nil {
		reply(w, 200, j)
		return
	}
	replyError(w, 404, errors.New("unknown job"))
}

func (s *server) cancel(w http.ResponseWriter, r *http.Request) {
	reply(w, 200, map[string]bool{"cancelling": s.jobs.stop(r.PathValue("id"))})
}

// events streams job updates and live samples; ?stream=jobs or ?stream=live
// asks for only one of them.
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		replyError(w, 500, errors.New("streaming not supported"))
		return
	}
	want := stream{jobs: true, live: true}
	switch r.URL.Query().Get("stream") {
	case "jobs":
		want.live = false
	case "live":
		want.jobs = false
	}
	ch := make(chan sse, 256)
	s.mu.Lock()
	s.clients[ch] = want
	last := s.lastPic
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.clients, ch)
		s.seen = time.Now()
		s.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, "retry: 1000\n\n")
	if last != nil && want.live {
		fmt.Fprintf(w, "event: live\ndata: %s\n\n", last)
	}
	fl.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case e, ok := <-ch:
			if !ok {
				return
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.name, e.data); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

// watched reports whether a visible window shows live values.
func (s *server) watched() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, want := range s.clients {
		if want.live {
			return true
		}
	}
	return false
}

// idle reports whether no window has been connected for d and nothing runs.
func (s *server) idle(d time.Duration) bool {
	s.mu.Lock()
	quiet := len(s.clients) == 0 && time.Since(s.seen) > d
	s.mu.Unlock()
	return quiet && !s.jobs.busy()
}

// Commands returns the window command and its elevated helper.
func Commands(app *cli.App) []*cli.Command {
	return []*cli.Command{
		{Path: "ui", Summary: "Open the app window (dashboard, optimisation, benchmark, recovery)",
			Usage: "Starts a server on 127.0.0.1 that only this PC can reach and opens a window. It ends when the window is closed.",
			Run:   func(c *cli.Ctx, args []string) error { return runUI(c, app, args) }},
		elevatedCommand(app),
	}
}

func runUI(c *cli.Ctx, app *cli.App, args []string) error {
	fs := c.Flags("ui", "")
	port := fs.Int("port", 0, "port on 127.0.0.1 (0 = a free one)")
	noOpen := fs.Bool("no-open", false, "print the address instead of opening a window; keep running until Ctrl+C")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(c.Context)
	defer stop()
	base := c.Fork(ctx, c.UI, cli.Options{}, nil)
	s := newServer(app, base, l.Addr().String())
	srv := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	go live.Run(ctx, base.Fork(ctx, &core.UI{Out: discard{}, Err: discard{}, In: noInput(), NoColor: true, Quiet: true}, cli.Options{}, nil),
		time.Second, s.watched, func(sn live.Snapshot) { s.send("live", sn) })

	if *noOpen {
		c.UI.Info("open once: %s", s.url())
	} else if err := openWindow(c, s.url()); err != nil {
		l.Close()
		return fmt.Errorf("cannot open a browser window: %w (try: cs2opt ui --no-open)", err)
	}
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
			case <-t.C:
				// A page reload reconnects within a second; a first start can take a while.
				if *noOpen || !s.idle(s.grace()) {
					continue
				}
			}
			stop()
			s.jobs.wg.Wait()
			sh, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = srv.Shutdown(sh)
			return
		}
	}()
	if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// grace is how long the server waits for a window.
func (s *server) grace() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.used {
		return 2 * time.Minute
	}
	return 6 * time.Second
}
