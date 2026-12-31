// Package cs2 covers everything game-side: install detection, launch
// options, video settings, competitive profiles, autoexec and GSI. It only
// edits Valve's own config files, always with a byte-exact backup, and
// never touches the game binary, memory or network traffic.
package cs2

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/steam"
)

func init() {
	journal.AllowFile(steam.IsManagedFile)
}

// Commands returns the cs2 command group.
func Commands() []*cli.Command {
	cmds := []*cli.Command{
		{Path: "cs2 detect", Summary: "Find Steam, libraries, CS2 install, users and config files", Run: runDetect},
	}
	cmds = append(cmds, gsiCommands()...)
	cmds = append(cmds, launchCommands()...)
	cmds = append(cmds, videoCommands()...)
	cmds = append(cmds, resolutionCommands()...)
	cmds = append(cmds, performanceCommands()...)
	cmds = append(cmds, autoexecCommands()...)
	cmds = append(cmds, configLibraryCommands()...)
	cmds = append(cmds, proCommands()...)
	return cmds
}

// processLister is swapped in tests.
var processLister core.ProcessLister = core.ListProcesses

// detect returns a full install or a helpful error.
func detect(c *cli.Ctx) (*steam.Install, error) {
	in, err := steam.Detect(c.Reg, c.Cfg.SteamPath)
	switch {
	case errors.Is(err, steam.ErrSteamNotFound):
		return nil, fmt.Errorf("%w — install Steam, or set \"steamPath\" in %s", err, filepath.Join(c.Paths.Data, "config.json"))
	case err != nil:
		return in, err
	}
	return in, nil
}

// Running reports CS2 and Steam processes.
func Running() (cs2, steamRunning bool) {
	return len(core.FindProcess(processLister, "cs2.exe")) > 0, len(core.FindProcess(processLister, "steam.exe")) > 0
}

type detectResult struct {
	*steam.Install
	CS2Running   bool              `json:"cs2Running"`
	SteamRunning bool              `json:"steamRunning"`
	Session      *gameSession      `json:"session,omitempty"`
	Files        map[string]string `json:"files"`
	Error        string            `json:"error,omitempty"`
}

// gameSession is a running cs2.exe.
type gameSession struct {
	PID     uint32    `json:"pid"`
	Started time.Time `json:"started"`
	Exe     string    `json:"exe,omitempty"`
	Minutes int       `json:"minutes"`
}

func activeSession() *gameSession {
	ps := core.FindProcess(processLister, "cs2.exe")
	if len(ps) == 0 {
		return nil
	}
	s := &gameSession{PID: ps[0].PID}
	if exe, started, err := core.ProcessInfo(s.PID); err == nil {
		s.Exe, s.Started, s.Minutes = exe, started, int(time.Since(started).Minutes())
	}
	return s
}

func runDetect(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("cs2 detect", ""), args, false); err != nil {
		return err
	}
	in, err := detect(c)
	if in == nil {
		return err
	}
	res := detectResult{Install: in, Files: map[string]string{}}
	if err != nil {
		res.Error = err.Error()
	}
	res.CS2Running, res.SteamRunning = Running()
	res.Session = activeSession()
	if u, uerr := in.PrimaryUser(""); uerr == nil {
		for _, f := range []string{"cs2_video.txt", "cs2_user_convars_0_slot0.vcfg", "cs2_machine_convars.vcfg", "cs2_user_keys_0_slot0.vcfg"} {
			res.Files[f] = statFile(filepath.Join(u.CfgDir, f))
		}
		res.Files["localconfig.vdf"] = statFile(in.LocalConfigPath(u))
	}
	if in.GameCfgDir != "" {
		res.Files["autoexec.cfg"] = statFile(filepath.Join(in.GameCfgDir, "autoexec.cfg"))
		res.Files[gsiFileName] = statFile(filepath.Join(in.GameCfgDir, gsiFileName))
	}
	return c.Emit(res, func() {
		u := c.UI
		u.Header("CS2 installation")
		kv := [][2]string{
			{"Steam", in.SteamPath},
			{"Libraries", strings.Join(in.Libraries, ", ")},
			{"CS2 folder", orNA(in.CS2Dir)},
			{"cs2.exe", orNA(in.CS2Exe)},
			{"Build", orNA(in.BuildID)},
			{"CS2 running", yesNo(res.CS2Running)},
			{"Steam running", yesNo(res.SteamRunning)},
		}
		if s := res.Session; s != nil && !s.Started.IsZero() {
			kv = append(kv, [2]string{"Game session", fmt.Sprintf("PID %d, running for %d min (since %s)", s.PID, s.Minutes, s.Started.Format("15:04"))})
			if in.CS2Exe != "" && s.Exe != "" && !strings.EqualFold(filepath.Clean(s.Exe), filepath.Clean(in.CS2Exe)) {
				res.Error = "the running cs2.exe is a different installation: " + s.Exe
			}
		}
		u.KV(kv)
		if res.Error != "" {
			u.Warn("%s", res.Error)
		}
		u.Header("Steam users")
		var rows [][]string
		for _, s := range in.Users {
			rows = append(rows, []string{s.AccountID, s.Persona, yesNo(s.MostRecent), yesNo(s.CfgExists), s.CfgDir})
		}
		u.Table([]string{"ACCOUNT", "NAME", "RECENT", "CS2 CFG", "CFG DIR"}, rows)
		if len(res.Files) > 0 {
			u.Header("Config files")
			var fr [][]string
			for _, k := range sortedKeys(res.Files) {
				fr = append(fr, []string{k, res.Files[k]})
			}
			u.Table([]string{"FILE", "STATUS"}, fr)
		}
	})
}

func statFile(p string) string {
	st, err := os.Stat(p)
	if err != nil {
		return "missing"
	}
	return fmt.Sprintf("%d bytes, modified %s", st.Size(), st.ModTime().Format("2006-01-02 15:04"))
}

func orNA(s string) string {
	if s == "" {
		return "n/a"
	}
	return s
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func sortedKeys(m map[string]string) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	for i := 1; i < len(ks); i++ {
		for j := i; j > 0 && ks[j] < ks[j-1]; j-- {
			ks[j], ks[j-1] = ks[j-1], ks[j]
		}
	}
	return ks
}

// requireClosed refuses config writes while the game/Steam would overwrite them.
func requireClosed(c *cli.Ctx, needSteamClosed bool) error {
	cs2Run, steamRun := Running()
	if cs2Run {
		return errors.New("CS2 is running — close it first, otherwise it overwrites config files on exit")
	}
	if needSteamClosed && steamRun {
		return errors.New("Steam is running — exit Steam completely first (Steam rewrites localconfig.vdf on exit)")
	}
	return nil
}
