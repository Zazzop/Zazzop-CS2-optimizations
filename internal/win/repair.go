package win

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

const kindRepair = "repair"

// Turkish puts the sign first ("%20"), so both orders are accepted.
var percentRe = regexp.MustCompile(`%\s?(\d{1,3}(?:[.,]\d+)?)|(\d{1,3}(?:[.,]\d+)?)\s?%`)

// LastPercent returns the last progress percentage in DISM output. DISM
// redraws its bar with \r and localises the decimal separator ("20,0%").
func LastPercent(out string) (float64, bool) {
	ms := percentRe.FindAllStringSubmatch(out, -1)
	for i := len(ms) - 1; i >= 0; i-- {
		v, err := strconv.ParseFloat(strings.Replace(ms[i][1]+ms[i][2], ",", ".", 1), 64)
		if err == nil && v >= 0 && v <= 100 {
			return v, true
		}
	}
	return 0, false
}

// servicingCode explains a DISM/CBS result. Text output is localised, codes
// are not. Codes marked "community" have no Microsoft documentation page.
type servicingCode struct {
	Meaning string
	Next    []string
}

var (
	nextReboot = "restart Windows, then run the same command again"
	nextSource = "repair from install media of the SAME Windows build: dism /Online /Cleanup-Image /RestoreHealth /Source:WIM:X:\\sources\\install.wim:1 /LimitAccess"
	nextNet    = "check the internet connection, proxy and 'cs2opt windows update', then run the same command again"
	nextSFC    = "then run: cs2opt windows repair --sfc --apply"
)

// Sources: learn.microsoft.com common-windows-update-errors (CBS_E_*),
// repair-a-windows-image, and the Win32 system error codes.
var servicingCodes = map[uint32]servicingCode{
	0:          {"success", nil},
	3010:       {"success — reboot required", []string{"restart Windows to finish, " + nextSFC}},
	87:         {"invalid argument", []string{"this Windows build does not accept the option; update Windows"}},
	740:        {"elevation required", []string{"open the terminal with 'Run as administrator'"}},
	5:          {"access denied (5)", []string{"another servicing operation may hold the component store: " + nextReboot}},
	112:        {"not enough disk space", []string{"free space on the system drive: cs2opt windows cleanup"}},
	1726:       {"RPC call failed (1726): the servicing host went away", []string{nextReboot}},
	0x80070005: {"access denied (0x80070005)", []string{"search CBS.log for ', error' to see which object was refused"}},
	0x80070020: {"a file was in use (0x80070020)", []string{nextReboot, "security or backup software may be scanning the file"}},
	0x80070070: {"not enough disk space (0x80070070)", []string{"free space on the system drive: cs2opt windows cleanup"}},
	0x80070BC9: {"a pending restart blocks servicing (0x80070BC9)", []string{nextReboot}},
	0x80073701: {"component store corruption: assembly missing (0x80073701)", []string{"cs2opt windows repair --dism-restore --apply", nextSFC}},
	0x80073712: {"the component store is corrupt (0x80073712)", []string{"cs2opt windows repair --dism-restore --apply", nextSFC}},
	0x800F0806: {"pending servicing operation (0x800F0806, community-documented)", []string{nextReboot}},
	0x800F081F: {"source files not found (0x800F081F)", []string{nextSource, "or let Windows Update provide them: " + nextNet}},
	0x800F0821: {"servicing timed out or was aborted (0x800F0821)", []string{nextReboot}},
	0x800F082F: {"pending servicing operation (0x800F082F, community-documented)", []string{nextReboot}},
	0x800F0831: {"the component store is corrupt (0x800F0831)", []string{"cs2opt windows repair --dism-restore --apply", nextSFC}},
	0x800F0906: {"could not download source files (0x800F0906)", []string{nextNet, nextSource}},
	0x800F0907: {"source download blocked by policy (0x800F0907)", []string{nextSource}},
	0x800F0920: {"servicing stopped responding (0x800F0920)", []string{nextReboot}},
	0x800F0950: {"could not fetch source files, often a WSUS/policy setting (0x800F0950, community-documented)", []string{nextSource}},
	0x800F0954: {"could not fetch source files, often a WSUS/policy setting (0x800F0954, community-documented)", []string{nextSource}},
}

// DISMExit explains a DISM exit code.
func DISMExit(code int) string {
	if s, ok := servicingCodes[uint32(code)]; ok {
		return s.Meaning
	}
	return fmt.Sprintf("failed (exit code %d / 0x%08X)", code, uint32(code))
}

// DISMNext lists what to do after an exit code.
func DISMNext(code int) []string {
	if s, ok := servicingCodes[uint32(code)]; ok {
		return s.Next
	}
	return []string{"read the end of dism.log (path below) for the failing step", nextReboot}
}

// CBSSummary summarises the [SR] (SFC) lines of CBS.log.
type CBSSummary struct {
	Lines        int      `json:"srLines"`
	VerifyDone   bool     `json:"verifyComplete"`
	Repaired     int      `json:"repaired"`
	CannotRepair int      `json:"cannotRepair"`
	Samples      []string `json:"samples,omitempty"`
}

var cbsTime = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}),`)

// add counts one log line; it reports whether it was an [SR] line.
func (s *CBSSummary) add(line string, since time.Time) (time.Time, bool) {
	if !strings.Contains(line, "[SR]") {
		return time.Time{}, false
	}
	var at time.Time
	if m := cbsTime.FindStringSubmatch(line); m != nil {
		at, _ = time.ParseInLocation("2006-01-02 15:04:05", m[1], time.Local)
	}
	if !since.IsZero() && (at.IsZero() || at.Before(since)) {
		return at, false
	}
	s.Lines++
	sample := func() {
		if len(s.Samples) < 10 {
			s.Samples = append(s.Samples, strings.TrimSpace(line[strings.Index(line, "[SR]"):]))
		}
	}
	switch {
	case strings.Contains(line, "Cannot repair member file"):
		s.CannotRepair++
		sample()
	case strings.Contains(line, "Repairing corrupted file") || strings.Contains(line, "Repaired file"):
		s.Repaired++
		sample()
	case strings.Contains(line, "Verify complete"):
		s.VerifyDone = true
	}
	return at, true
}

// ParseCBS reads CBS.log text (English, not localised) and summarises SFC
// lines written at or after since (zero = all).
func ParseCBS(text string, since time.Time) CBSSummary {
	var s CBSSummary
	_ = readCBS(strings.NewReader(text), func(line string) { s.add(line, since) })
	return s
}

// readCBS streams a servicing log line by line: CbsPersist files reach
// hundreds of MB, so they are never loaded whole. Over-long lines are cut.
func readCBS(r io.Reader, line func(string)) error {
	br := bufio.NewReaderSize(r, 256*1024)
	for {
		b, prefix, err := br.ReadLine()
		if len(b) > 0 {
			line(string(b))
		}
		for prefix && err == nil {
			_, prefix, err = br.ReadLine()
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// cbsLogs lists the readable servicing logs, newest first. TrustedInstaller
// renames CBS.log to CbsPersist_<time>.log when it grows, possibly in the
// middle of an SFC run; older ones are compressed to .cab and not read.
func cbsLogs(dir string) []string {
	out := []string{filepath.Join(dir, "CBS.log")}
	old, _ := filepath.Glob(filepath.Join(dir, "CbsPersist_*.log"))
	sort.Sort(sort.Reverse(sort.StringSlice(old))) // the name is a UTC timestamp
	return append(out, old...)
}

// summariseCBS collects the [SR] lines written since a time across CBS.log
// and the log files rotated since then.
func summariseCBS(dir string, since time.Time) (CBSSummary, error) {
	var s CBSSummary
	read := false
	var firstErr error
	for _, p := range cbsLogs(dir) {
		fi, err := os.Stat(p)
		if err != nil || fi.ModTime().Before(since) {
			continue
		}
		f, err := os.Open(p)
		if err == nil {
			err = readCBS(f, func(l string) { s.add(l, since) })
			f.Close()
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		read = true
	}
	if !read && firstErr == nil {
		firstErr = os.ErrNotExist
	}
	if read {
		firstErr = nil
	}
	return s, firstErr
}

// RepairResult is the outcome of a repair step.
type RepairResult struct {
	Step     string      `json:"step"`
	Command  string      `json:"command"`
	Status   string      `json:"status"` // ok, reboot-required, failed, cancelled, unverified
	ExitCode int         `json:"exitCode"`
	Meaning  string      `json:"meaning"`
	Next     []string    `json:"next,omitempty"`
	Progress float64     `json:"lastProgress,omitempty"`
	CBS      *CBSSummary `json:"cbs,omitempty"`
	RunLog   string      `json:"runLog,omitempty"`
	Logs     []string    `json:"logs"`
	Duration string      `json:"duration"`
}

type repairHandler struct{}

func (repairHandler) Validate(e *journal.Entry) error {
	if !strings.HasPrefix(e.Target, "sfc ") && !strings.HasPrefix(e.Target, "dism ") {
		return errors.New("not a repair entry")
	}
	return nil
}

func (repairHandler) Revert(_ context.Context, _ journal.Env, e *journal.Entry) error {
	switch {
	case strings.Contains(e.Error, core.ErrNotFound.Error()):
		return nil // never started
	case e.State == journal.Pending || e.State == journal.Failed:
		return fmt.Errorf("%s did not finish; what it already repaired stays repaired and cannot be undone. Restart Windows, then check the state with: cs2opt windows repair --dism-check", e.Target)
	}
	return journal.CannotUndo("SFC/DISM repairs restore Microsoft's original system files and cannot be undone (use a restore point if needed)")
}

// repairStep describes one --flag of windows repair.
type repairStep struct {
	longStep
	Mutates bool
	// Stopped explains the state after Ctrl+C.
	Stopped string
	Next    []string
}

var dismImage = []string{"/Online", "/Cleanup-Image"}

func dismStep(opt string) longStep {
	return longStep{Name: "dism " + opt, Exe: "dism.exe", Args: append(append([]string{}, dismImage...), opt)}
}

const stoppedReadOnly = "stopped; the check only reads, nothing was changed"

var repairSteps = map[string]repairStep{
	"sfc": {longStep: longStep{Name: "sfc /scannow", Exe: "sfc.exe", Args: []string{"/scannow"}}, Mutates: true,
		Stopped: "stopped before the scan finished. Files already repaired stay repaired, the rest was not checked",
		Next:    []string{"run the scan again and let it finish: cs2opt windows repair --sfc --apply"}},
	"sfc-verify": {longStep: longStep{Name: "sfc /verifyonly", Exe: "sfc.exe", Args: []string{"/verifyonly"}}, Stopped: stoppedReadOnly},
	"dism-check": {longStep: dismStep("/CheckHealth"), Stopped: stoppedReadOnly},
	"dism-scan":  {longStep: dismStep("/ScanHealth"), Stopped: stoppedReadOnly},
	"dism-restore": {longStep: dismStep("/RestoreHealth"), Mutates: true,
		Stopped: "stopped before the repair finished. cs2opt ended dism.exe; the Windows servicing service may still be finishing a step in the background (not verifiable from here). The store can still contain damaged components",
		Next:    []string{"wait a few minutes or restart Windows", "cs2opt windows repair --dism-check", "cs2opt windows repair --dism-restore --apply"}},
}

func windowsDir() string {
	if d := os.Getenv("SystemRoot"); d != "" {
		return d
	}
	return `C:\Windows`
}

// servicingLogDir is swapped in tests.
var servicingLogDir = func() string { return filepath.Join(windowsDir(), `Logs\CBS`) }

// execRepair runs one step and interprets the outcome.
func execRepair(c *cli.Ctx, st repairStep) (RepairResult, error) {
	res := RepairResult{Step: st.Name, Command: st.Exe + " " + strings.Join(st.Args, " "),
		Logs: []string{filepath.Join(servicingLogDir(), "CBS.log"), filepath.Join(windowsDir(), `Logs\DISM\dism.log`)}}
	start := time.Now()
	r, err := runLong(c, st.longStep)
	res.Duration, res.ExitCode, res.RunLog = r.Elapsed.Round(time.Second).String(), r.ExitCode, r.LogFile
	if r.Percent {
		res.Progress = r.Progress
	}
	if err != nil {
		return res, err
	}
	if r.Cancelled {
		res.Status, res.Meaning, res.Next = "cancelled", st.Stopped, st.Next
		return res, nil
	}
	if st.Exe == "dism.exe" {
		res.Meaning, res.Next = DISMExit(r.ExitCode), DISMNext(r.ExitCode)
		switch r.ExitCode {
		case 0:
			res.Status = "ok"
		case 3010:
			res.Status = "reboot-required"
		default:
			res.Status = "failed"
		}
		if r.ExitCode == 0 && st.Name == "dism /RestoreHealth" {
			res.Next = []string{nextSFC}
		}
		return res, nil
	}
	judgeSFC(c, &res, start)
	return res, nil
}

// judgeSFC takes the verdict from the [SR] lines in CBS.log: sfc exit codes
// are undocumented and its text is localised.
func judgeSFC(c *cli.Ctx, res *RepairResult, start time.Time) {
	s, err := summariseCBS(servicingLogDir(), start.Truncate(time.Second))
	if err != nil {
		res.Status, res.Meaning = "unverified", "sfc ended, but CBS.log could not be read for the verdict ("+err.Error()+")"
		return
	}
	res.CBS = &s
	switch {
	case s.CannotRepair > 0:
		res.Status = "failed"
		res.Meaning = fmt.Sprintf("corruption found that SFC could NOT repair (%d log entries)", s.CannotRepair)
		res.Next = []string{"cs2opt windows repair --dism-restore --apply", "restart Windows", nextSFC}
	case s.Repaired > 0:
		res.Status = "reboot-required"
		res.Meaning = fmt.Sprintf("SFC repaired files (%d log entries)", s.Repaired)
		res.Next = []string{"restart Windows"}
	case s.VerifyDone && res.ExitCode == 0:
		res.Status, res.Meaning = "ok", "no integrity violations recorded"
	default:
		res.Status = "failed"
		res.Meaning = fmt.Sprintf("SFC did not complete a scan (exit code %d, no completed verification in CBS.log)", res.ExitCode)
		res.Next = []string{"SFC refuses to run while a servicing restart is pending or the TrustedInstaller service cannot start", nextReboot}
		if p := PendingReboot(c.Reg); len(p) > 0 {
			res.Next = append(res.Next, "restart indicators found now: "+strings.Join(p, "; "))
		}
	}
}

func runRepair(c *cli.Ctx, args []string) error {
	fs := c.Flags("windows repair", "Runs Microsoft's integrity tools. Read-only checks: --sfc-verify, --dism-check, --dism-scan. Repairs (preview unless --apply): --sfc, --dism-restore.\n"+
		"Recommended order: --dism-check, --dism-restore (if corruption), then --sfc.\n"+
		"Progress and elapsed time are shown live, the output is kept in the cs2opt logs folder. Ctrl+C stops any step; cs2opt then says what state Windows is in and what to run next.")
	flags := map[string]*bool{
		"sfc":          fs.Bool("sfc", false, "sfc /scannow (repairs)"),
		"sfc-verify":   fs.Bool("sfc-verify", false, "sfc /verifyonly (read-only)"),
		"dism-check":   fs.Bool("dism-check", false, "DISM /CheckHealth (seconds, read-only)"),
		"dism-scan":    fs.Bool("dism-scan", false, "DISM /ScanHealth (minutes, read-only)"),
		"dism-restore": fs.Bool("dism-restore", false, "DISM /RestoreHealth (repairs; uses Windows Update)"),
	}
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	var st repairStep
	n := 0
	for name, on := range flags {
		if *on {
			n++
			st = repairSteps[name]
		}
	}
	if n != 1 {
		return fmt.Errorf("%w: choose exactly one of --sfc, --sfc-verify, --dism-check, --dism-scan, --dism-restore", cli.ErrUsage)
	}
	if !st.Mutates {
		if err := c.RequireAdmin(st.Name + " needs administrator rights"); err != nil {
			return err
		}
		res, err := execRepair(c, st)
		if err != nil {
			return err
		}
		return finishRepair(c, res, false)
	}
	plan := cli.Plan{Title: "System file repair", Changes: []cli.Change{{Target: st.Name, From: "-", To: "run", Note: "replaces corrupted system files with Microsoft originals"}},
		Warning: "Not reversible by rollback (it restores Microsoft's own files). Close games first; a reboot may be required."}
	if p := PendingReboot(c.Reg); len(p) > 0 {
		plan.Warning += "\nA restart is already pending (" + strings.Join(p, "; ") + "): restart first, servicing commands usually refuse to run before it."
	}
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	var res RepairResult
	err = ss.Do(c, kindRepair, st.Name, map[string]string{"step": st.Name}, map[string]string{"step": st.Name}, func() error {
		var e error
		if res, e = execRepair(c, st); e != nil {
			return e
		}
		if res.Status == "failed" || res.Status == "cancelled" {
			return errors.New(res.Meaning)
		}
		return nil
	})
	if res.Status == "" {
		return err // never started
	}
	return finishRepair(c, res, true)
}

// finishRepair prints the result and maps it to the exit code.
func finishRepair(c *cli.Ctx, res RepairResult, changed bool) error {
	if err := emitRepair(c, res); err != nil {
		return err
	}
	switch res.Status {
	case "failed":
		return fmt.Errorf("%s: %s", res.Step, res.Meaning)
	case "cancelled":
		if !changed {
			return cli.ErrCancelled
		}
		return fmt.Errorf("%s: %s", res.Step, res.Meaning)
	}
	return nil
}

func emitRepair(c *cli.Ctx, res RepairResult) error {
	return c.Emit(res, func() {
		c.UI.Header(res.Step)
		kv := [][2]string{{"Command", res.Command}, {"Status", res.Status}, {"Exit code", fmt.Sprintf("%d (0x%08X)", res.ExitCode, uint32(res.ExitCode))},
			{"Result", res.Meaning}, {"Elapsed", res.Duration}}
		if res.Progress > 0 {
			kv = append(kv, [2]string{"Last progress", fmt.Sprintf("%.1f%%", res.Progress)})
		}
		if res.CBS != nil {
			kv = append(kv, [2]string{"CBS [SR] lines", fmt.Sprintf("%d (repaired %d, cannot repair %d)", res.CBS.Lines, res.CBS.Repaired, res.CBS.CannotRepair)})
		}
		if res.RunLog != "" {
			kv = append(kv, [2]string{"Run log", res.RunLog})
		}
		kv = append(kv, [2]string{"Windows logs", strings.Join(res.Logs, "  ")})
		c.UI.KV(kv)
		if res.CBS != nil {
			for _, s := range res.CBS.Samples {
				c.UI.Println("  " + s)
			}
		}
		for i, n := range res.Next {
			c.UI.Info("next %d: %s", i+1, n)
		}
	})
}
