package system

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

const oneGB = 1 << 30

type fixedSampler []RawProc

func (f fixedSampler) Snapshot() ([]RawProc, error) { return f, nil }

func TestParsePageFile(t *testing.T) {
	for name, x := range map[string]struct {
		lines []string
		want  string
	}{
		"automatic":       {[]string{`?:\pagefile.sys`}, "automatic"},
		"system":          {[]string{`C:\pagefile.sys 0 0`}, "system"},
		"system, no size": {[]string{`C:\pagefile.sys`}, "system"},
		"custom":          {[]string{`C:\pagefile.sys 4096 8192`}, "custom"},
		"mixed":           {[]string{`C:\pagefile.sys 0 0`, `D:\pagefile.sys 1024 1024`}, "custom"},
		"none":            {nil, "none"},
		"empty line":      {[]string{""}, "none"},
	} {
		if got := parsePageFile(core.RegValue{Exists: true, Type: "MULTI_SZ", Strs: x.lines}); got.Mode != x.want || got.Files == nil {
			t.Errorf("%s: got %+v, want %s", name, got, x.want)
		}
	}
}

func TestTopConsumersGroupsByProgram(t *testing.T) {
	top, hidden := topConsumers([]RawProc{{PID: 0, Name: "Idle"}, {PID: 4, Name: "System"}, {PID: 10, Name: "chrome.exe", Private: 5, WorkingSet: 7, Access: true},
		{PID: 11, Name: "Chrome.exe", Private: 6, WorkingSet: 1, Access: true}, {PID: 12, Name: "a.exe", Private: 9, Access: true}, {PID: 13, Name: "b.exe", Private: 1, Access: true}}, 2)
	want := []MemConsumer{{"chrome.exe", 2, 8, 11}, {"a.exe", 1, 0, 9}}
	if !reflect.DeepEqual(top, want) || hidden != 1 {
		t.Errorf("got %+v and %d hidden", top, hidden)
	}
}

func severities(fs []advice.Finding) map[string]advice.Severity {
	m := map[string]advice.Severity{}
	for _, f := range fs {
		m[strings.TrimPrefix(f.ID, "windows.memory.")] = f.Severity
	}
	return m
}

func TestMemoryFindings(t *testing.T) {
	r := &MemoryReport{Top: []MemConsumer{{"cs2.exe", 1, 0, 9 * oneGB}, {"chrome.exe", 40, 0, 4 * oneGB}}}
	r.RAM.Total, r.RAM.Available, r.RAM.Standby = 8*oneGB-oneGB/8, oneGB, oneGB
	r.PageFile.Mode = "none"
	fs := memoryFindings(r, &hw.MemInfo{Channels: 1, XMP: "likely-off", ConfigMTs: 2133})
	want := map[string]advice.Severity{"available": advice.Warning, "size": advice.Suggest, "pagefile": advice.Warning, "standby": advice.Info, "xmp": advice.Suggest, "channels": advice.Warning}
	if got := severities(fs); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	for _, f := range fs {
		if f.ID == "windows.memory.available" && (strings.Contains(f.Detail, "cs2.exe") || !strings.Contains(f.Detail, "chrome.exe")) {
			t.Errorf("the game itself is not a program to close: %s", f.Detail)
		}
	}
	r = &MemoryReport{}
	r.RAM.Total, r.RAM.Available = 32*oneGB-oneGB/4, 20*oneGB
	r.PageFile.Mode, r.Commit.Percent = "automatic", 40
	if got, want := severities(memoryFindings(r, nil)), map[string]advice.Severity{"available": advice.OK, "pagefile": advice.OK}; !reflect.DeepEqual(got, want) {
		t.Errorf("a healthy PC: got %v", got)
	}
	r.Commit.Percent, r.PageFile.Mode = 95, "custom"
	if got := severities(memoryFindings(r, nil)); got["commit"] != advice.Warning {
		t.Errorf("a full commit limit must be reported: %v", got)
	}
}

func TestMemoryCommand(t *testing.T) {
	oldRAM, oldS, oldC := readRAM, sampler, hw.OpenCounters
	defer func() { readRAM, sampler, hw.OpenCounters = oldRAM, oldS, oldC }()
	readRAM = func() (RAM, error) {
		return RAM{Total: 16 * oneGB, Available: 8 * oneGB, CommitLimit: 20 * oneGB, CommitFree: 10 * oneGB}, nil
	}
	sampler = fixedSampler{{PID: 9, Name: "chrome.exe", Private: oneGB, Access: true}}
	hw.OpenCounters = func([]string) (hw.Counters, error) {
		return &hw.FakeCounters{Samples: []map[string]float64{{ctrStandbyNormal: 2 * oneGB, ctrStandbyReserve: oneGB, ctrCompressed: oneGB, ctrPageFile: 12}}}, nil
	}
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	tc.SetJSON(true)
	_ = tc.FReg.Set("HKLM", memoryKey, "PagingFiles", core.RegValue{Exists: true, Type: "MULTI_SZ", Strs: []string{`?:\pagefile.sys`}})
	a := cli.NewApp()
	a.Add(Commands()...)
	if code := a.Execute(tc.Ctx, []string{"windows", "memory", "--quick"}); code != 0 {
		t.Fatal(tc.Stderr.String())
	}
	var r MemoryReport
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if r.RAM.Used != 8*oneGB || r.RAM.Standby != 3*oneGB || !r.Compression.Active || r.Commit.Percent != 50 || r.PageFile.Mode != "automatic" || r.PageFile.Percent != 12 || len(r.Top) != 1 || len(r.Findings) == 0 {
		t.Errorf("unexpected report: %s", tc.Stdout)
	}
	if len(tc.Runner.Calls) != 0 {
		t.Errorf("programs were started: %v", tc.Runner.Calls)
	}
}
