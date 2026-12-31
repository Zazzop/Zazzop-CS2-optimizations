package cs2

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/live"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/vdf"
)

const (
	gsiDefaultPort = 3000
	// CS2 repeats the state every 10 seconds (heartbeat in GSIConfig). After
	// three missed ones the data on the dashboard is old.
	gsiStale     = 35 * time.Second
	maxGSIEvents = 500 // kept for the final result; the log file has all
)

func gsiCommands() []*cli.Command {
	return []*cli.Command{
		{Path: "cs2 gsi install", Summary: "Write the official Game State Integration config (read-only telemetry)", Mutates: true, Run: runGSIInstall},
		{Path: "cs2 gsi status", Summary: "Is Game State Integration installed, and does anything listen to it", Run: runGSIStatus},
		{Path: "cs2 gsi remove", Summary: "Remove the Game State Integration config of cs2opt", Mutates: true, Run: runGSIRemove},
		{Path: "cs2 gsi monitor", Summary: "Listen for GSI snapshots and log match/round/bomb/player events", Run: runGSIMonitor},
	}
}

func runGSIInstall(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 gsi install", "Creates game\\csgo\\cfg\\"+gsiFileName+". CS2 must be restarted to pick it up.")
	port := fs.Int("port", gsiDefaultPort, "local port CS2 will POST to")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *port < 1024 || *port > 65535 {
		return fmt.Errorf("%w: port must be 1024-65535", cli.ErrUsage)
	}
	in, err := detect(c)
	if err != nil {
		return err
	}
	tok, err := gsiToken(c)
	if err != nil {
		return err
	}
	path := filepath.Join(in.GameCfgDir, gsiFileName)
	data := GSIConfig(*port, tok)
	from := "(absent)"
	if b, err := os.ReadFile(path); err == nil {
		if string(b) == data {
			from = "identical"
		} else {
			from = "different"
		}
	}
	plan := cli.Plan{Title: "Game State Integration"}
	if from != "identical" {
		plan.Changes = []cli.Change{{Target: path, From: from, To: fmt.Sprintf("GSI → 127.0.0.1:%d", *port), Note: "read-only, VAC-safe official API"}}
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	if err := journal.WriteFile(c, ss, path, []byte(data)); err != nil {
		return err
	}
	c.UI.OK("GSI config written. Restart CS2, then run: cs2opt cs2 gsi monitor --port %d", *port)
	return nil
}

// gsiInstalled is what the config in the game folder says.
type gsiInstalled struct {
	path  string
	port  int
	token string
}

// readGSIConfig reads the installed config. The token is taken from there, not
// from Data: it is what CS2 will send.
func readGSIConfig(gameCfgDir string) (gsiInstalled, error) {
	g := gsiInstalled{path: filepath.Join(gameCfgDir, gsiFileName)}
	b, err := os.ReadFile(g.path)
	if err != nil {
		return g, err
	}
	root, err := vdf.ParseString(string(b))
	if err != nil {
		return g, fmt.Errorf("%s: %w", gsiFileName, err)
	}
	for _, n := range root.Children {
		if u, err := url.Parse(n.String("uri")); err == nil && u.Hostname() == "127.0.0.1" {
			g.port, _ = strconv.Atoi(u.Port())
			g.token = n.String("auth", "token")
		}
	}
	if g.port == 0 || len(g.token) < 16 {
		return g, fmt.Errorf("%s is not a config of cs2opt any more: install it again", gsiFileName)
	}
	return g, nil
}

func findGSI(c *cli.Ctx) (gsiInstalled, error) {
	in, err := detect(c)
	if err != nil {
		return gsiInstalled{}, err
	}
	return readGSIConfig(in.GameCfgDir)
}

// ---------------------------------------------------------------- one listener for all

// gsiHub shares one listener per port inside this process: the dashboard and
// a running monitor both want the data, and only one can open the port.
type gsiHub struct {
	mu   sync.Mutex
	open map[int]*gsiListener
}

type gsiListener struct {
	srv   *http.Server
	token string
	next  int
	subs  map[int]func(raw []byte, p GSIPayload)
}

var gsiShared = gsiHub{open: map[int]*gsiListener{}}

// subscribe starts the listener when it is the first one. The returned
// function ends the subscription and closes the port with the last one.
func (h *gsiHub) subscribe(port int, token string, f func(raw []byte, p GSIPayload)) (cancel func(), err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	l := h.open[port]
	if l != nil && l.token != token {
		return nil, fmt.Errorf("port %d is in use with another key: install Game State Integration again", port)
	}
	if l == nil {
		ln, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
		if err != nil {
			return nil, fmt.Errorf("cannot listen on 127.0.0.1:%d: %w (another program or another cs2opt uses it; only one can)", port, err)
		}
		l = &gsiListener{token: token, subs: map[int]func([]byte, GSIPayload){}}
		l.srv = &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: GSIHandler(token, &GSITracker{}, func(raw []byte, p GSIPayload, _ []GSIEvent) {
			h.mu.Lock()
			var fs []func([]byte, GSIPayload)
			for _, f := range l.subs {
				fs = append(fs, f)
			}
			h.mu.Unlock()
			for _, f := range fs {
				f(raw, p)
			}
		})}
		h.open[port] = l
		go func() { _ = l.srv.Serve(ln) }()
	}
	l.next++
	id := l.next
	l.subs[id] = f
	return sync.OnceFunc(func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(l.subs, id)
		if len(l.subs) == 0 {
			_ = l.srv.Close()
			delete(h.open, port)
		}
	}), nil
}

func (h *gsiHub) listening(port int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.open[port] != nil
}

// ---------------------------------------------------------------- state

// GSIState is one snapshot in the form the window shows.
type GSIState struct {
	Time     time.Time  `json:"time"`
	Map      string     `json:"map,omitempty"`
	Mode     string     `json:"mode,omitempty"`
	Phase    string     `json:"phase,omitempty"` // of the match: warmup, live, intermission, gameover
	Round    int        `json:"round"`
	RoundNow string     `json:"roundPhase,omitempty"` // freezetime, live, over
	Bomb     string     `json:"bomb,omitempty"`
	Score    string     `json:"score,omitempty"`
	Activity string     `json:"activity,omitempty"` // menu, playing, textinput
	Health   *int       `json:"health,omitempty"`
	Kills    *int       `json:"kills,omitempty"`
	Assists  *int       `json:"assists,omitempty"`
	Deaths   *int       `json:"deaths,omitempty"`
	Events   []GSIEvent `json:"events,omitempty"`
}

func gsiState(p GSIPayload, ev []GSIEvent, now time.Time) GSIState {
	s := GSIState{Time: now, Events: ev}
	if m := p.Map; m != nil {
		s.Map, s.Mode, s.Phase, s.Round = m.Name, m.Mode, m.Phase, m.Round
		s.Score = fmt.Sprintf("CT %d : %d T", m.TeamCT.Score, m.TeamT.Score)
	}
	if p.Round != nil {
		s.RoundNow, s.Bomb = p.Round.Phase, p.Round.Bomb
	}
	if pl := p.Player; pl != nil {
		s.Activity = pl.Activity
		if pl.State != nil {
			s.Health = &pl.State.Health
		}
		if m := pl.MatchStats; m != nil {
			s.Kills, s.Assists, s.Deaths = &m.Kills, &m.Assists, &m.Deaths
		}
	}
	return s
}

// ---------------------------------------------------------------- status and remove

type gsiStatus struct {
	Installed  bool       `json:"installed"`
	File       string     `json:"file,omitempty"`
	Port       int        `json:"port,omitempty"`
	Listener   string     `json:"listener"` // "this window", "another program" or "none"
	LastEvent  *time.Time `json:"lastEvent,omitempty"`
	CS2Running bool       `json:"cs2Running"`
	Reason     string     `json:"reason,omitempty"`
}

func runGSIStatus(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("cs2 gsi status", ""), args, false); err != nil {
		return err
	}
	st := gsiStatus{Listener: "none"}
	st.CS2Running, _ = Running()
	g, err := findGSI(c)
	st.File, st.Port = g.path, g.port
	switch {
	case errors.Is(err, os.ErrNotExist):
		st.Reason = "not installed. Preview it with: cs2opt cs2 gsi install"
	case err != nil:
		st.Reason = err.Error()
	default:
		st.Installed = true
		st.Listener = portListener(g.port)
	}
	if logs, _ := filepath.Glob(filepath.Join(c.Paths.Data, "gsi", "events-*.jsonl")); len(logs) > 0 {
		for _, l := range logs {
			if fi, err := os.Stat(l); err == nil && fi.Size() > 0 && (st.LastEvent == nil || fi.ModTime().After(*st.LastEvent)) {
				t := fi.ModTime()
				st.LastEvent = &t
			}
		}
	}
	return c.Emit(st, func() {
		u := c.UI
		u.Header("Game State Integration")
		kv := [][2]string{{"Installed", yesNo(st.Installed)}, {"File", orNA(st.File)}, {"Listener", st.Listener}, {"CS2 running", yesNo(st.CS2Running)}}
		if st.LastEvent != nil {
			kv = append(kv, [2]string{"Last logged event", st.LastEvent.Format("2006-01-02 15:04")})
		}
		u.KV(kv)
		if st.Reason != "" {
			u.Info("%s", st.Reason)
		}
	})
}

// portListener tells who has the port, by opening it for a moment.
func portListener(port int) string {
	if gsiShared.listening(port) {
		return "this window"
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return "another program"
	}
	_ = ln.Close()
	return "none"
}

func runGSIRemove(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("cs2 gsi remove", "Deletes game\\csgo\\cfg\\"+gsiFileName+". CS2 stops sending data after a restart."), args, false); err != nil {
		return err
	}
	in, err := detect(c)
	if err != nil {
		return err
	}
	path := filepath.Join(in.GameCfgDir, gsiFileName)
	plan := cli.Plan{Title: "Remove Game State Integration"}
	if _, err := os.Stat(path); err == nil {
		plan.Changes = []cli.Change{{Target: path, From: "installed", To: "(deleted)", Note: "a copy stays in the rollback journal; restart CS2 afterwards"}}
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	if err := deleteFile(c, ss, path); err != nil {
		return err
	}
	c.UI.OK("removed. CS2 stops sending data after a restart")
	return nil
}

// ---------------------------------------------------------------- monitor

type gsiMonitorResult struct {
	Port      int        `json:"port"`
	Snapshots int        `json:"snapshots"`
	Seconds   int        `json:"seconds"`
	Last      *GSIState  `json:"last,omitempty"`
	Events    []GSIEvent `json:"events"` // the newest ones
	Log       string     `json:"log"`
	Reason    string     `json:"reason,omitempty"`
}

func runGSIMonitor(c *cli.Ctx, args []string) error {
	fs := c.Flags("cs2 gsi monitor", "Listens on 127.0.0.1 only. Ctrl+C to stop. Events are logged to Data\\gsi\\events-DATE.jsonl.")
	port := fs.Int("port", 0, "port configured with 'cs2 gsi install' (default: the installed one)")
	dur := fs.Duration("duration", 0, "stop after this long (0 = until Ctrl+C)")
	raw := fs.Bool("raw", false, "also store every raw JSON snapshot")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *port != 0 && (*port < 1024 || *port > 65535) {
		return fmt.Errorf("%w: port must be 1024-65535", cli.ErrUsage)
	}
	g, gerr := findGSI(c)
	if gerr != nil {
		tok, err := gsiToken(c)
		if err != nil {
			return err
		}
		g.port, g.token = gsiDefaultPort, tok
		c.UI.Warn("Game State Integration is not installed, so CS2 sends nothing yet: cs2opt cs2 gsi install --apply")
	}
	if *port != 0 {
		g.port = *port
	}
	dir, err := c.Paths.Sub("gsi")
	if err != nil {
		return err
	}
	res := gsiMonitorResult{Port: g.port, Events: []GSIEvent{}, Log: filepath.Join(dir, "events-"+time.Now().Format("2006-01-02")+".jsonl")}
	lf, err := os.OpenFile(res.Log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer lf.Close()
	bw := bufio.NewWriter(lf)
	var mu sync.Mutex
	tr := &GSITracker{}
	stop, err := gsiShared.subscribe(g.port, g.token, func(rawb []byte, p GSIPayload) {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now()
		ev := tr.Update(p, now)
		st := gsiState(p, ev, now)
		res.Snapshots++
		res.Last = &st
		res.Events = append(res.Events, ev...)
		if n := len(res.Events) - maxGSIEvents; n > 0 {
			res.Events = res.Events[n:]
		}
		for _, e := range ev {
			b, _ := json.Marshal(e)
			bw.Write(append(b, '\n'))
			if !c.Opts.JSON {
				c.UI.Printf("%s  %-7s %s\n", c.UI.Dim(e.Time.Format("15:04:05")), c.UI.Cyan(e.Type), e.Detail)
			}
		}
		if *raw {
			// The key belongs to CS2 and cs2opt, not into a log people share.
			line := strings.ReplaceAll(strings.ReplaceAll(string(rawb), g.token, "(key removed)"), "\n", "")
			bw.WriteString(line + "\n")
		}
		bw.Flush()
		c.UI.Live(st)
	})
	if err != nil {
		return err
	}
	defer stop()
	ctx := c.Context
	if *dur > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *dur)
		defer cancel()
	}
	start := time.Now()
	c.UI.Info("listening on 127.0.0.1:%d — start CS2 (with the GSI config installed). Log: %s", g.port, res.Log)
	<-ctx.Done()
	stop()
	mu.Lock()
	defer mu.Unlock()
	res.Seconds = int(time.Since(start).Seconds())
	if res.Snapshots == 0 {
		res.Reason = "no snapshots received. Check that CS2 was restarted after 'cs2 gsi install' and the port matches."
	}
	return c.Emit(res, func() {
		if res.Snapshots == 0 {
			c.UI.Warn("%s", res.Reason)
			return
		}
		c.UI.OK("received %d snapshot(s)", res.Snapshots)
	})
}

// ---------------------------------------------------------------- dashboard

const gsiNote = "game.gsi"

var gsiPoll = 5 * time.Second // shorter in tests

func init() { live.Register(live.Source{Name: "gsi", Run: runGSISource}) }

// runGSISource fills the match part of the dashboard while the config is
// installed. It never installs anything.
func runGSISource(ctx context.Context, c *cli.Ctx, update func(func(*live.Snapshot))) {
	clear := func(reason string) {
		update(func(s *live.Snapshot) {
			s.Game.GSI, s.Game.Map, s.Game.Phase, s.Game.Score = false, "", "", ""
			s.Notes[gsiNote] = reason
		})
	}
	wait := func() bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(gsiPoll):
			return true
		}
	}
	for ctx.Err() == nil {
		g, err := findGSI(c)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				err = errors.New("Game State Integration is not installed")
			}
			clear(err.Error())
			if !wait() {
				return
			}
			continue
		}
		var mu sync.Mutex
		last := time.Time{}
		stop, err := gsiShared.subscribe(g.port, g.token, func(_ []byte, p GSIPayload) {
			now := time.Now()
			mu.Lock()
			last = now
			mu.Unlock()
			st := gsiState(p, nil, now)
			update(func(s *live.Snapshot) {
				s.Game.GSI, s.Game.Map, s.Game.Phase, s.Game.Score = true, st.Map, st.Phase, st.Score
				delete(s.Notes, gsiNote)
			})
		})
		if err != nil {
			clear(err.Error())
			if !wait() {
				return
			}
			continue
		}
		clear("waiting for CS2: it sends data after a restart with the config installed")
		for wait() {
			if now, err := findGSI(c); err != nil || now.port != g.port || now.token != g.token {
				break // removed or changed: start over
			}
			mu.Lock()
			old := !last.IsZero() && time.Since(last) > gsiStale
			mu.Unlock()
			if old {
				clear("CS2 stopped sending data (closed?)")
			}
		}
		stop()
	}
}
