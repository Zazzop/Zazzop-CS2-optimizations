package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/bench"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/gpu"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/steam"
)

// Diagnosis is one line of `doctor`.
type Diagnosis struct {
	Check  string `json:"check"`
	Status string `json:"status"` // ok | note | warn | fail
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

// DoctorReport is the result of `doctor`.
type DoctorReport struct {
	Build  core.Build  `json:"build"`
	Checks []Diagnosis `json:"checks"`
	Failed int         `json:"failed"`
}

func (r DoctorReport) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, d := range r.Checks {
		rows = append(rows, []string{d.Check, d.Status, d.Detail, d.Fix})
	}
	return []string{"check", "status", "detail", "fix"}, rows
}

const (
	stOK   = "ok"
	stNote = "note" // a limitation, nothing is wrong
	stWarn = "warn"
	stFail = "fail"
)

func runDoctor(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("doctor", "Checks cs2opt itself: folders, configuration, history, backups and helper tools.\nRead-only. For the state of Windows and the hardware use 'cs2opt health'."), args, false); err != nil {
		return err
	}
	r := diagnose(c)
	if err := c.Emit(r, func() {
		c.UI.Header("cs2opt doctor — " + r.Build.Version + " (" + r.Build.ShortCommit() + ")")
		for _, d := range r.Checks {
			s := fmt.Sprintf("%-4s", d.Status)
			switch d.Status {
			case stOK:
				s = c.UI.Green(s)
			case stWarn:
				s = c.UI.Yellow(s)
			case stFail:
				s = c.UI.Red(s)
			}
			c.UI.Printf("  %s  %-21s %s\n", s, d.Check, d.Detail)
			if d.Fix != "" {
				c.UI.Printf("  %-27s %s\n", "", c.UI.Dim("→ "+d.Fix))
			}
		}
	}); err != nil {
		return err
	}
	if r.Failed > 0 {
		return fmt.Errorf("%d check(s) failed", r.Failed)
	}
	return nil
}

func diagnose(c *cli.Ctx) DoctorReport {
	r := DoctorReport{Build: core.BuildInfo()}
	add := func(check, status, detail, fix string) {
		if status == stFail {
			r.Failed++
		}
		r.Checks = append(r.Checks, Diagnosis{check, status, detail, fix})
	}

	v := windows.RtlGetVersion()
	os_ := fmt.Sprintf("Windows %d.%d build %d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
	if v.BuildNumber >= 19044 {
		add("operating system", stOK, os_, "")
	} else {
		add("operating system", stWarn, os_+": older than Windows 10 21H2, not supported", "")
	}
	if c.Elevated {
		add("administrator rights", stOK, "elevated: changes can be applied", "")
	} else {
		add("administrator rights", stNote, "normal user: enough to analyse", "to apply changes in a terminal, open it with 'Run as administrator'. The app window asks Windows by itself")
	}

	if err := probeWrite(c.Paths.Data); err != nil {
		add("data folder", stFail, err.Error(), "check the permissions of "+c.Paths.Data)
	} else {
		add("data folder", stOK, c.Paths.Data, "")
	}
	add(checkConfig(c))
	add(checkHistory(c))
	add(checkJournal(c))
	add(checkPowerShell(c))

	exe, src, err := bench.Locate(c)
	switch {
	case errors.Is(err, bench.ErrNoPresentMon):
		add("PresentMon", stNote, "not installed: benchmarks are unavailable", "cs2opt tools fetch presentmon")
	case err != nil:
		add("PresentMon", stWarn, err.Error(), "correct \"presentMonPath\" in config.json")
	default:
		add("PresentMon", stOK, exe+" ("+src+")", "")
	}
	if a := checkOrphanCapture(c); a != nil {
		r.Checks = append(r.Checks, *a)
	}
	if _, err := gpu.NewSMI(c); err != nil {
		add("nvidia-smi", stNote, err.Error(), "")
	} else {
		add("nvidia-smi", stOK, "available", "")
	}
	in, err := steam.Detect(c.Reg, c.Cfg.SteamPath)
	switch {
	case in == nil:
		add("Steam", stNote, "not found: CS2 settings cannot be analysed", "set \"steamPath\" in config.json if Steam is installed")
	case err != nil:
		add("CS2", stNote, err.Error(), "")
	default:
		add("CS2", stOK, in.CS2Dir+" (build "+orText(in.BuildID, "unknown")+")", "")
	}
	return r
}

// probeWrite proves that files can be created, flushed and removed.
func probeWrite(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".doctor-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, werr := f.Write([]byte("x"))
	return errors.Join(werr, f.Sync(), f.Close())
}

func checkConfig(c *cli.Ctx) (string, string, string, string) {
	const name = "config.json"
	p := filepath.Join(c.Paths.Data, name)
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return name, stOK, "not created yet: defaults are used", ""
	}
	if err != nil {
		return name, stFail, err.Error(), ""
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	var cfg core.Config
	if err := dec.Decode(&cfg); err != nil {
		return name, stWarn, "ignored or partly ignored: " + err.Error(), "correct " + p + " or delete it to get the defaults back"
	}
	return name, stOK, p, ""
}

func checkHistory(c *cli.Ctx) (string, string, string, string) {
	const name = "history"
	st, err := c.History()
	if err != nil {
		return name, stFail, err.Error(), ""
	}
	ks, probs, err := st.Status()
	if err != nil {
		return name, stFail, err.Error(), ""
	}
	n := 0
	for _, k := range ks {
		n += k.Records
	}
	if len(probs) > 0 {
		return name, stWarn, fmt.Sprintf("%d intact record(s), %d damaged line(s)", n, len(probs)), "cs2opt data repair --apply"
	}
	return name, stOK, fmt.Sprintf("schema %d, %d record(s)", st.Meta.Schema, n), ""
}

func checkJournal(c *cli.Ctx) (string, string, string, string) {
	const name = "rollback backups"
	r, err := verifyJournal(c)
	switch {
	case errors.Is(err, journal.ErrNotReadable):
		return name, stNote, "readable by administrators only", "run 'cs2opt rollback verify' in an elevated terminal"
	case err != nil:
		return name, stFail, err.Error(), ""
	case r.Failed > 0 || len(r.Damaged) > 0:
		return name, stFail, fmt.Sprintf("%d entr(ies) and %d session(s) damaged", r.Failed, len(r.Damaged)), "cs2opt rollback verify"
	}
	return name, stOK, fmt.Sprintf("%d session(s), %d change(s) can be undone", r.Sessions, r.Checked), ""
}

func checkPowerShell(c *cli.Ctx) (string, string, string, string) {
	const name = "Windows PowerShell"
	ctx, cancel := context.WithTimeout(c, 20*time.Second)
	defer cancel()
	start := time.Now()
	out, err := core.PowerShell(ctx, c.Run, "'cs2opt-'+(6*7)")
	if err != nil {
		return name, stFail, err.Error(), "cs2opt needs powershell.exe 5.1; check execution policies and security software"
	}
	if strings.TrimSpace(string(out)) != "cs2opt-42" {
		return name, stFail, fmt.Sprintf("unexpected output %.60q", out), "a profile script or security product alters PowerShell output"
	}
	return name, stOK, fmt.Sprintf("works (%d ms)", time.Since(start).Milliseconds()), ""
}

// checkOrphanCapture finds a manual benchmark whose recorder is gone.
func checkOrphanCapture(c *cli.Ctx) *Diagnosis {
	b, err := os.ReadFile(filepath.Join(c.Paths.Data, "benchmarks", "active.json"))
	if err != nil {
		return nil
	}
	var a bench.ActiveSession
	if json.Unmarshal(b, &a) != nil {
		return &Diagnosis{"manual benchmark", stWarn, "active.json is damaged", "cs2opt benchmark stop"}
	}
	for _, p := range core.FindProcess(nil, filepath.Base(a.Exe)) {
		if int(p.PID) == a.PID {
			return &Diagnosis{"manual benchmark", stNote, "recording since " + a.Started.Format("15:04:05"), "cs2opt benchmark stop"}
		}
	}
	return &Diagnosis{"manual benchmark", stWarn, "marked as recording, but PresentMon is no longer running", "cs2opt benchmark stop (analyses what was written)"}
}
