package system

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

// English counter paths (they work in every Windows language).
const (
	ctrStandbyNormal  = `\Memory\Standby Cache Normal Priority Bytes`
	ctrStandbyReserve = `\Memory\Standby Cache Reserve Bytes`
	ctrStandbyCore    = `\Memory\Standby Cache Core Bytes`
	ctrModified       = `\Memory\Modified Page List Bytes`
	ctrFree           = `\Memory\Free & Zero Page List Bytes`
	ctrCommitted      = `\Memory\Committed Bytes`
	ctrCommitLimit    = `\Memory\Commit Limit`
	ctrPagesInput     = `\Memory\Pages Input/sec`
	ctrPageFile       = `\Paging File(_Total)\% Usage`
	// The process that holds compressed memory. Opening it needs
	// administrator rights, its counter does not.
	ctrCompressed = `\Process(Memory Compression)\Working Set`
)

const memoryKey = `SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management`

// MemoryReport is the result of `windows memory`. Sizes are in bytes.
type MemoryReport struct {
	RAM struct {
		Total     uint64 `json:"totalBytes"`
		Used      uint64 `json:"usedBytes"`
		Available uint64 `json:"availableBytes"`
		// Standby is a part of Available: file data that is still in RAM and
		// is given up at once when a program needs the space.
		Standby  uint64 `json:"standbyBytes"`
		Modified uint64 `json:"modifiedBytes"`
		Free     uint64 `json:"freeBytes"`
	} `json:"ram"`
	Commit struct {
		Used    uint64  `json:"usedBytes"`
		Limit   uint64  `json:"limitBytes"`
		Percent float64 `json:"percent"`
	} `json:"commit"`
	PageFile    PageFile `json:"pageFile"`
	Compression struct {
		Active bool   `json:"active"`
		Bytes  uint64 `json:"bytes"`
	} `json:"compression"`
	// HardFaults: pages read from disk per second. One sample, not a mean.
	HardFaults float64          `json:"hardFaultsPerSec"`
	Top        []MemConsumer    `json:"top"`
	Hidden     int              `json:"hiddenProcesses"` // not readable without administrator rights
	Modules    *MemoryModules   `json:"modules,omitempty"`
	Findings   []advice.Finding `json:"findings"`
}

// PageFile is how the page file is set up.
type PageFile struct {
	Mode    string   `json:"mode"` // automatic, system, custom or none
	Files   []string `json:"files"`
	Percent float64  `json:"usagePercent"`
}

// MemConsumer adds up all processes with one name.
type MemConsumer struct {
	Name       string `json:"name"`
	Count      int    `json:"count"`
	WorkingSet uint64 `json:"workingSetBytes"`
	Private    uint64 `json:"privateBytes"`
}

// MemoryModules is what the firmware tells about the RAM.
type MemoryModules struct {
	Summary  string `json:"summary"`
	Channels int    `json:"channels"` // 0: unknown
	XMP      string `json:"xmp"`
	XMPNote  string `json:"xmpNote"`
}

func (r MemoryReport) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, t := range r.Top {
		rows = append(rows, []string{t.Name, strconv.Itoa(t.Count), strconv.FormatUint(t.WorkingSet, 10), strconv.FormatUint(t.Private, 10)})
	}
	return []string{"name", "count", "workingSetBytes", "privateBytes"}, rows
}

// readRAM is replaced in tests.
var readRAM = ReadRAM

// parsePageFile reads the value PagingFiles: "?:\pagefile.sys" (Windows
// decides), "C:\pagefile.sys 0 0" (Windows sets the size), "C:\pagefile.sys
// 4096 8192" (fixed), or nothing.
func parsePageFile(v core.RegValue) PageFile {
	p := PageFile{Mode: "none", Files: []string{}}
	for _, line := range v.Strs {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		p.Files = append(p.Files, line)
		f := strings.Fields(line)
		sizes := f[max(0, len(f)-2):]
		mode := "custom"
		switch {
		case strings.HasPrefix(line, "?:"):
			mode = "automatic"
		case len(f) < 3 || sizes[0] == "0" && sizes[1] == "0":
			mode = "system"
		}
		if p.Mode == "none" || mode == "custom" {
			p.Mode = mode
		}
	}
	return p
}

// topConsumers groups processes by name: a browser is one program, not forty.
func topConsumers(ps []RawProc, n int) (top []MemConsumer, hidden int) {
	by := map[string]*MemConsumer{}
	for _, p := range ps {
		if !p.Access && (p.WorkingSet == 0 || !strings.HasSuffix(strings.ToLower(p.Name), ".exe")) { // System, Registry, Memory Compression
			if p.PID != 0 {
				hidden++
			}
			continue
		}
		k := strings.ToLower(p.Name)
		if by[k] == nil {
			by[k] = &MemConsumer{Name: p.Name}
		}
		by[k].Count++
		by[k].WorkingSet += p.WorkingSet
		by[k].Private += p.Private
	}
	top = []MemConsumer{}
	for _, m := range by {
		top = append(top, *m)
	}
	slices.SortFunc(top, func(a, b MemConsumer) int {
		return cmp.Or(cmp.Compare(b.Private, a.Private), strings.Compare(a.Name, b.Name))
	})
	return top[:min(n, len(top))], hidden
}

func gib(b uint64) string { return fmt.Sprintf("%.1f GB", float64(b)/(1<<30)) }

func memoryFindings(r *MemoryReport, m *hw.MemInfo) []advice.Finding {
	out := []advice.Finding{}
	add := func(f advice.Finding) { f.Module = "windows"; out = append(out, f) }
	total, avail := r.RAM.Total, r.RAM.Available
	const g = 1 << 30
	switch {
	case total == 0:
	case avail < 2*g || avail*10 < total:
		var names []string
		for _, t := range r.Top {
			if len(names) < 4 && !strings.EqualFold(t.Name, "cs2.exe") {
				names = append(names, fmt.Sprintf("%s (%s)", t.Name, gib(t.Private)))
			}
		}
		add(advice.Finding{ID: "windows.memory.available", Title: "Little RAM is available", Severity: advice.Warning, Class: advice.ClassHardware,
			Current: gib(avail) + " of " + gib(total), Expected: "about 4 GB free before CS2 starts",
			Detail: "When RAM runs out, Windows writes programs to the disk and the game stutters. Largest programs now: " + strings.Join(names, ", ") + ".",
			Effect: "Fewer stutters, if closing programs brings it back up. More free RAM than CS2 needs does nothing."})
	default:
		add(advice.Finding{ID: "windows.memory.available", Title: "Enough RAM is available", Severity: advice.OK, Class: advice.ClassHardware, Current: gib(avail) + " of " + gib(total)})
	}
	if total > 0 && (total+g/2)/g < 16 {
		add(advice.Finding{ID: "windows.memory.size", Title: "Less than 16 GB RAM", Severity: advice.Suggest, Class: advice.ClassHardware,
			Current: gib(total), Expected: "16 GB, as two modules", Detail: "CS2 with a browser and a voice program can need more than 8 GB. This is a hardware change."})
	}
	switch {
	case r.PageFile.Mode == "none":
		add(advice.Finding{ID: "windows.memory.pagefile", Title: "The page file is off", Severity: advice.Warning, Class: advice.ClassRegression,
			Current: "none", Expected: "managed by Windows",
			Detail: "Without a page file, programs and games can crash with \"out of memory\" while RAM is still free, because Windows cannot promise more memory than there is RAM. Turning it off gains no FPS. " +
				"Settings > System > About > Advanced system settings > Performance > Advanced > Virtual memory: Automatically manage."})
	case r.Commit.Percent >= 90:
		add(advice.Finding{ID: "windows.memory.commit", Title: "Promised memory is close to the limit", Severity: advice.Warning, Class: advice.ClassHardware,
			Current: fmt.Sprintf("%.0f%% of %s", r.Commit.Percent, gib(r.Commit.Limit)), Expected: "below 90%",
			Detail: "At 100% programs crash. Close programs, or let Windows manage the page file."})
	case r.PageFile.Mode == "custom":
		add(advice.Finding{ID: "windows.memory.pagefile", Title: "The page file has a fixed size", Severity: advice.Info, Class: advice.ClassNeutral,
			Current: strings.Join(r.PageFile.Files, ", "), Expected: "managed by Windows", Detail: "A fixed size gives no FPS. It only matters when it is too small."})
	default:
		add(advice.Finding{ID: "windows.memory.pagefile", Title: "The page file is managed by Windows", Severity: advice.OK, Class: advice.ClassNeutral, Current: r.PageFile.Mode})
	}
	if r.RAM.Standby > 0 {
		add(advice.Finding{ID: "windows.memory.standby", Title: "Standby memory needs no cleaning", Severity: advice.Info, Class: advice.ClassRegression, Current: gib(r.RAM.Standby),
			Detail: "It holds file data and counts as available: Windows gives it to a program at once. \"RAM cleaners\" empty it, and the game then reads its files from the disk again. cs2opt has no such function on purpose."})
	}
	if m != nil {
		switch m.XMP {
		case "likely-off", "possibly-off":
			add(advice.Finding{ID: "windows.memory.xmp", Title: "The RAM probably runs below its rated speed", Severity: advice.Suggest, Class: advice.ClassHardware,
				Current: fmt.Sprintf("%d MT/s", m.ConfigMTs), Expected: "XMP or EXPO on, in the firmware setup", Detail: m.XMPNote})
		}
		if m.Channels == 1 {
			add(advice.Finding{ID: "windows.memory.channels", Title: "The RAM runs in single channel", Severity: advice.Warning, Class: advice.ClassProven,
				Current: hw.MemorySummary(*m), Expected: "two matched modules", Detail: m.ChannelNote})
		}
	}
	advice.Rank(out)
	return out
}

func readMemory(c *cli.Ctx) (*MemoryReport, error) {
	ram, err := readRAM()
	if err != nil {
		return nil, fmt.Errorf("memory state: %w", err)
	}
	r := &MemoryReport{}
	r.RAM.Total, r.RAM.Available, r.RAM.Used = ram.Total, ram.Available, ram.Total-min(ram.Total, ram.Available)
	r.Commit.Limit, r.Commit.Used = ram.CommitLimit, ram.CommitLimit-min(ram.CommitLimit, ram.CommitFree)

	v, err := c.Reg.Get("HKLM", memoryKey, "PagingFiles")
	if err != nil {
		return nil, fmt.Errorf("page file settings: %w", err)
	}
	r.PageFile = parsePageFile(v)

	q, err := hw.OpenCounters([]string{ctrStandbyNormal, ctrStandbyReserve, ctrStandbyCore, ctrModified, ctrFree, ctrCommitted, ctrCommitLimit, ctrPagesInput, ctrPageFile, ctrCompressed})
	if err != nil {
		c.UI.Warn("Windows gives no performance counters, so standby, compression and page file use are missing: %v", err)
	} else {
		defer q.Close()
		s, err := q.Sample()
		if err != nil {
			c.UI.Warn("performance counters: %v", err)
		}
		u := func(k string) uint64 { return uint64(max(0, s[k])) }
		r.RAM.Standby = u(ctrStandbyNormal) + u(ctrStandbyReserve) + u(ctrStandbyCore)
		r.RAM.Modified, r.RAM.Free = u(ctrModified), u(ctrFree)
		if u(ctrCommitLimit) > 0 {
			r.Commit.Used, r.Commit.Limit = u(ctrCommitted), u(ctrCommitLimit)
		}
		r.PageFile.Percent, r.HardFaults = s[ctrPageFile], s[ctrPagesInput]
		r.Compression.Bytes = u(ctrCompressed)
		r.Compression.Active = r.Compression.Bytes > 0
	}
	if r.Commit.Limit > 0 {
		r.Commit.Percent = float64(r.Commit.Used) / float64(r.Commit.Limit) * 100
	}
	ps, err := sampler.Snapshot()
	if err != nil {
		return nil, fmt.Errorf("processes: %w", err)
	}
	r.Top, r.Hidden = topConsumers(ps, 15)
	return r, nil
}

func runMemory(c *cli.Ctx, args []string) error {
	fs := c.Flags("windows memory", "Read-only. There is no \"RAM cleaner\" here: emptying the standby list makes the game read from the disk again.")
	quick := fs.Bool("quick", false, "skip the RAM modules (their speed and channels take a few seconds)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	r, err := readMemory(c)
	if err != nil {
		return err
	}
	var mem *hw.MemInfo
	if !*quick {
		sp := c.UI.Spin("Reading the RAM modules")
		in, err := hw.Detect(c)
		sp.Stop()
		if err != nil {
			c.UI.Warn("the RAM modules could not be read: %v", err)
		} else {
			mem = &in.Memory
			r.Modules = &MemoryModules{Summary: hw.MemorySummary(*mem), Channels: mem.Channels, XMP: mem.XMP, XMPNote: mem.XMPNote}
		}
	}
	r.Findings = memoryFindings(r, mem)
	return c.Emit(r, func() {
		c.UI.Header("Memory")
		kv := [][2]string{
			{"RAM in use", fmt.Sprintf("%s of %s, %s available", gib(r.RAM.Used), gib(r.RAM.Total), gib(r.RAM.Available))},
			{"Standby", gib(r.RAM.Standby) + " (counts as available)"},
			{"Promised", fmt.Sprintf("%s of %s (%.0f%%)", gib(r.Commit.Used), gib(r.Commit.Limit), r.Commit.Percent)},
			{"Page file", fmt.Sprintf("%s, %.0f%% in use", r.PageFile.Mode, r.PageFile.Percent)},
			{"Compressed", gib(r.Compression.Bytes)},
		}
		if r.Modules != nil {
			kv = append(kv, [2]string{"Modules", r.Modules.Summary})
		}
		c.UI.KV(kv)
		c.UI.Header("Largest programs")
		var rows [][]string
		for _, t := range r.Top {
			rows = append(rows, []string{t.Name, strconv.Itoa(t.Count), gib(t.Private), gib(t.WorkingSet)})
		}
		c.UI.Table([]string{"PROGRAM", "PROCESSES", "PRIVATE", "IN RAM"}, rows)
		if r.Hidden > 0 {
			c.UI.Info("%d processes of the Windows kernel are not counted", r.Hidden)
		}
		c.UI.Header("Findings")
		advice.Render(c, r.Findings, true)
	})
}
