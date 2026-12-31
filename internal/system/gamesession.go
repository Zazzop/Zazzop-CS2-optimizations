package system

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

const sessionUsage = "Closes programs you do not need while you play, starts CS2, and opens them again when you quit the game.\n" +
	"  cs2opt windows gamesession                                 what would be closed\n" +
	"  cs2opt windows gamesession --start                         ask, close, start CS2, wait, open again\n" +
	"  cs2opt windows gamesession --start --close \"Teams;Spotify\"  your own list instead of the built-in one\n" +
	"Run it in a normal window, not as administrator, and leave the window open. It frees memory, which helps when it is\n" +
	"short; with enough memory it gives no FPS. The game itself is only looked up by name, never opened."

// sessionApp is a program that is rarely needed during a match. Browsers and
// voice programs are left out on purpose.
type sessionApp struct {
	exe  string
	sync bool   // writes files of yours: asked to close, never forced
	args string // to open it again without its window
}

var sessionApps = []sessionApp{
	{exe: "OneDrive", sync: true, args: "/background"}, {exe: "Dropbox", sync: true}, {exe: "GoogleDriveFS", sync: true},
	{exe: "AdobeCollabSync", sync: true}, {exe: "Creative Cloud", sync: true},
	{exe: "ms-teams"}, {exe: "olk"}, {exe: "PhoneExperienceHost"}, {exe: "Widgets"}, {exe: "WidgetService"}, {exe: "Copilot"},
	{exe: "Spotify"}, {exe: "EpicGamesLauncher"}, {exe: "EADesktop"}, {exe: "upc"}, {exe: "Battle.net"},
}

// SessionApp is one program of `windows gamesession`.
type SessionApp struct {
	Name      string `json:"name"`
	Processes int    `json:"processes"`
	Memory    uint64 `json:"memoryBytes"`
	Status    string `json:"status"` // running, closed, still-running, reopened or not-reopened

	app  sessionApp
	path string
	pids []uint32
}

// GameSession is the result of `windows gamesession`.
type GameSession struct {
	Apps    []SessionApp `json:"apps"`
	Memory  uint64       `json:"memoryBytes"`
	Started bool         `json:"started"`
	Played  string       `json:"played,omitempty"`
}

func (r GameSession) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, a := range r.Apps {
		rows = append(rows, []string{a.Name, fmt.Sprint(a.Processes), fmt.Sprint(a.Memory), a.Status})
	}
	return []string{"name", "processes", "memoryBytes", "status"}, rows
}

// desktop is what a session does to other programs; replaced in tests.
type desktop interface {
	Close(pids []uint32) // asks the windows of these processes to close
	Kill(pid uint32, exe string) error
	Start(file, args string) error
}

var (
	desk       desktop = winDesktop{}
	sessionNap         = func(c *cli.Ctx, d time.Duration) error {
		select {
		case <-c.Done():
			return c.Err()
		case <-time.After(d):
			return nil
		}
	}
)

// sessionPick turns names into the list to close. The game needs some programs.
func sessionPick(names string) ([]sessionApp, error) {
	if names == "" {
		return sessionApps, nil
	}
	var out []sessionApp
	for _, n := range strings.Split(names, ";") {
		n = strings.TrimSpace(n)
		if strings.HasSuffix(strings.ToLower(n), ".exe") {
			n = n[:len(n)-4]
		}
		if n == "" {
			continue
		}
		low := strings.ToLower(n)
		if why := keepReason(n, "", ""); why != "" || strings.HasPrefix(low, "steam") || slices.Contains([]string{"cs2", "cs2opt", "explorer"}, low) {
			return nil, fmt.Errorf("%s stays open: Windows, CS2 or your hardware needs it", n)
		}
		a := sessionApp{exe: n}
		if i := slices.IndexFunc(sessionApps, func(x sessionApp) bool { return strings.EqualFold(x.exe, n) }); i >= 0 {
			a = sessionApps[i]
		}
		out = append(out, a)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: --close needs the name of a program", cli.ErrUsage)
	}
	return out, nil
}

// sessionRunning finds the listed programs among the processes. Programs of
// Windows and those that may not be opened (services) are left out.
func sessionRunning(list []sessionApp, ps []RawProc) []SessionApp {
	out := []SessionApp{}
	for _, a := range list {
		s := SessionApp{Name: a.exe, Status: "running", app: a}
		for _, p := range ps {
			if !p.Access || p.Path == "" || partOfWindows(p.Path) || !strings.EqualFold(p.Name, a.exe+".exe") {
				continue
			}
			s.Processes++
			s.Memory += p.PrivateWS
			s.path = p.Path
			s.pids = append(s.pids, p.PID)
		}
		if s.Processes > 0 {
			out = append(out, s)
		}
	}
	return out
}

func runGameSession(c *cli.Ctx, args []string) error {
	fs := c.Flags("windows gamesession", sessionUsage)
	start := fs.Bool("start", false, "close the programs and start CS2")
	names := fs.String("close", "", "programs to close instead of the built-in list, with a semicolon in between")
	noGame := fs.Bool("no-launch", false, "do not start CS2, wait until you start it yourself")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	list, err := sessionPick(*names)
	if err != nil {
		return err
	}
	ps, err := sampler.Snapshot()
	if err != nil {
		return err
	}
	r := GameSession{Apps: sessionRunning(list, ps)}
	for _, a := range r.Apps {
		r.Memory += a.Memory
	}
	show := func() {
		c.UI.Header("Programs to close while you play")
		if len(r.Apps) == 0 {
			c.UI.OK("none of the listed programs is running")
			return
		}
		var rows [][]string
		for _, a := range r.Apps {
			rows = append(rows, []string{a.Name, fmt.Sprint(a.Processes), fmt.Sprintf("%d MB", a.Memory>>20), a.Status})
		}
		c.UI.Table([]string{"PROGRAM", "PROCESSES", "RAM", "STATUS"}, rows)
	}
	if !*start {
		return c.Emit(r, func() {
			show()
			if len(r.Apps) > 0 {
				c.UI.Info("nothing was closed. Start the session with: cs2opt windows gamesession --start")
			}
		})
	}
	if c.Elevated {
		return errors.New("run this in a normal window: started as administrator, CS2 and your programs would get administrator rights too")
	}
	if !c.Opts.JSON {
		show()
	}
	if len(r.Apps) > 0 && !c.UI.Confirm("Save your work first. Close these programs? They open again when you quit CS2", c.Opts.Yes) {
		return cli.ErrCancelled
	}
	closeSession(c, r.Apps)
	// From here on the programs come back whatever happens: a failed start, Ctrl+C, the end of the game.
	played, playErr := playSession(c, *noGame)
	reopenSession(c, r.Apps)
	r.Started = played > 0
	if r.Started {
		r.Played = played.Round(time.Minute).String()
	}
	if playErr != nil {
		return playErr
	}
	return c.Emit(r, show)
}

func alive(pids []uint32, exe string) []uint32 {
	ps, err := processLister()
	if err != nil {
		return pids
	}
	var out []uint32
	for _, p := range ps {
		// Windows gives the number of a closed process to a new one.
		if slices.Contains(pids, p.PID) && strings.EqualFold(p.Name, exe+".exe") {
			out = append(out, p.PID)
		}
	}
	return out
}

func closeSession(c *cli.Ctx, apps []SessionApp) {
	for _, a := range apps {
		if strings.EqualFold(a.Name, "OneDrive") {
			_ = desk.Start(a.path, "/shutdown") // has no window; this lets it finish what it is writing
			continue
		}
		desk.Close(a.pids)
	}
	if len(apps) > 0 {
		_ = sessionNap(c, 4*time.Second)
	}
	for i := range apps {
		a := &apps[i]
		if !a.app.sync {
			for _, pid := range alive(a.pids, a.Name) {
				_ = desk.Kill(pid, a.Name)
			}
		}
	}
	if len(apps) > 0 {
		_ = sessionNap(c, time.Second)
	}
	for i := range apps {
		a := &apps[i]
		if a.Status = "closed"; len(alive(a.pids, a.Name)) > 0 {
			a.Status = "still-running"
			c.UI.Warn("%s is still running and is not forced to stop", a.Name)
		}
	}
}

func gameRuns() bool {
	ps, err := processLister()
	return err == nil && slices.ContainsFunc(ps, func(p proc) bool { return strings.EqualFold(p.Name, "cs2.exe") })
}

// playSession starts the game and waits until it is closed again.
func playSession(c *cli.Ctx, noGame bool) (time.Duration, error) {
	if !noGame && !gameRuns() {
		if err := desk.Start("steam://rungameid/730", ""); err != nil {
			return 0, fmt.Errorf("CS2 could not be started: %w", err)
		}
	}
	c.UI.Info("waiting for CS2. Leave this window open: your programs open again when you quit the game")
	for waited := time.Duration(0); !gameRuns(); waited += 5 * time.Second {
		if waited >= 10*time.Minute {
			return 0, errors.New("CS2 did not start within 10 minutes")
		}
		if err := sessionNap(c, 5*time.Second); err != nil {
			return 0, cli.ErrCancelled
		}
	}
	began := time.Now()
	for gameRuns() {
		if err := sessionNap(c, 10*time.Second); err != nil {
			return max(time.Since(began), 1), cli.ErrCancelled
		}
	}
	return max(time.Since(began), 1), nil
}

func reopenSession(c *cli.Ctx, apps []SessionApp) {
	for i := range apps {
		a := &apps[i]
		if a.Status != "closed" {
			continue
		}
		// Programs from the Microsoft Store cannot be started from their folder.
		if strings.Contains(strings.ToLower(a.path), `\windowsapps\`) {
			a.Status = "not-reopened"
			c.UI.Info("%s is a Store app: Windows brings it back, or open it from the Start menu", a.Name)
			continue
		}
		if err := desk.Start(a.path, a.app.args); err != nil {
			a.Status = "not-reopened"
			c.UI.Warn("%s could not be opened again: %v", filepath.Base(a.path), err)
			continue
		}
		a.Status = "reopened"
	}
}
