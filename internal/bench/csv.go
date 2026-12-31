package bench

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// Column candidates per logical field. PresentMon 2.6.1 names depend on the
// mode (verified in CsvOutput.cpp): default -> MsBetweenPresents/MsGPUBusy,
// --v2_metrics -> FrameTime/GPUBusy, --v1_metrics -> msBetweenPresents/msGPUActive.
var columns = map[string][]string{
	"app":     {"Application"},
	"swap":    {"SwapChainAddress"},
	"ft":      {"MsBetweenPresents", "msBetweenPresents", "FrameTime", "MsBetweenAppStart"},
	"cpu":     {"MsCPUBusy", "CPUBusy"},
	"cpuwait": {"MsCPUWait", "CPUWait"},
	"gpu":     {"MsGPUBusy", "GPUBusy", "msGPUActive"},
	"display": {"MsBetweenDisplayChange", "msBetweenDisplayChange", "DisplayedTime"},
	"input":   {"MsAllInputToPhotonLatency", "AllInputToPhotonLatency"},
	"click":   {"MsClickToPhotonLatency", "ClickToPhotonLatency"},
	"mode":    {"PresentMode"},
	"type":    {"FrameType"},
	"dropped": {"Dropped"},
	"shown":   {"MsUntilDisplayed", "msUntilDisplayed", "DisplayedTime"},
}

// realFrameTypes are the FrameType values of frames the game made itself.
// Everything else comes from frame generation and is no rendered frame.
var realFrameTypes = map[string]bool{"": true, "Application": true, "NotSet": true, "Unspecified": true, "Repeated": true, "Unknown": true, "NA": true}

// Capture is a parsed PresentMon CSV.
type Capture struct {
	Application string            `json:"application"`
	SwapChain   string            `json:"swapChain"`
	Columns     map[string]string `json:"columns"` // logical -> header used
	Frames      []Frame           `json:"-"`
	OtherApps   []string          `json:"otherApps,omitempty"`
	Encoding    string            `json:"encoding"`
	// Dropped counts frames that never reached the screen; nil = the file does
	// not say. They stay in the statistics: the game did render them.
	Dropped *int `json:"dropped"`
	// Generated counts frames made by frame generation. They are left out.
	Generated int `json:"generated,omitempty"`
}

// DecodeCSVBytes strips a UTF-8 BOM or converts UTF-16LE (BOM FF FE).
func DecodeCSVBytes(b []byte) ([]byte, string) {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return b[3:], "utf-8-bom"
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return core.DecodeConsole(b), "utf-16le"
	}
	return b, "utf-8"
}

// frameHeader describes a frame file: where its rows start and which column
// holds what.
type frameHeader struct {
	col     map[string]int    // logical name -> column
	names   map[string]string // logical name -> header used
	width   int
	sep     rune
	process string // from a CapFrameX "//ProcessName=" line
	sumWait bool   // no frame time column: CPU busy + CPU wait is the frame time
	rows    []byte
}

// findHeader looks for the line with the column names. CapFrameX writes
// "//Name=Value" lines above it, and a spreadsheet may have changed the
// separator.
func findHeader(data []byte) (*frameHeader, error) {
	h := &frameHeader{}
	rest := data
	for range 100 {
		line, after, more := bytes.Cut(rest, []byte("\n"))
		text := strings.TrimRight(string(line), "\r")
		if v, ok := strings.CutPrefix(text, "//"); ok {
			if name, val, ok := strings.Cut(v, "="); ok && strings.TrimSpace(name) == "ProcessName" {
				h.process = strings.TrimSpace(val)
			}
		} else if h.read(text) {
			h.rows = after
			return h, nil
		}
		if !more {
			break
		}
		rest = after
	}
	return nil, errors.New("not a frame file of PresentMon or CapFrameX: no MsBetweenPresents / FrameTime / msBetweenPresents column")
}

// read takes line as the header when it names a frame time column.
func (h *frameHeader) read(line string) bool {
	for _, sep := range []rune{',', ';', '\t'} {
		names := strings.Split(line, string(sep))
		if len(names) < 2 {
			continue
		}
		idx := map[string]int{}
		for i, n := range names {
			idx[strings.Trim(n, " \"")] = i
		}
		h.col, h.names, h.width, h.sep = map[string]int{}, map[string]string{}, len(names), sep
		for logical, cands := range columns {
			for _, n := range cands {
				if i, ok := idx[n]; ok {
					h.col[logical], h.names[logical] = i, n
					break
				}
			}
		}
		if _, ok := h.col["ft"]; ok {
			return true
		}
		_, busy := h.col["cpu"]
		_, wait := h.col["cpuwait"]
		if busy && wait {
			h.sumWait, h.names["ft"] = true, h.names["cpu"]+" + "+h.names["cpuwait"]
			return true
		}
	}
	return false
}

func (h *frameHeader) has(logical string) bool { _, ok := h.col[logical]; return ok }

func (h *frameHeader) field(rec []string, logical string) string {
	if i, ok := h.col[logical]; ok && i < len(rec) {
		return strings.TrimSpace(rec[i])
	}
	return ""
}

func (h *frameHeader) num(rec []string, logical string) float64 {
	v := h.field(rec, logical)
	if h.sep != ',' {
		// A spreadsheet that saved the file may also have written decimal commas.
		v = strings.Replace(v, ",", ".", 1)
	}
	return parseNum(v)
}

func (h *frameHeader) frameTime(rec []string) float64 {
	if h.sumWait {
		return h.num(rec, "cpu") + h.num(rec, "cpuwait")
	}
	return h.num(rec, "ft")
}

// dropped reports a frame that never reached the screen, and whether the file says so at all.
func (h *frameHeader) dropped(rec []string) (yes, known bool) {
	if h.has("dropped") {
		v := h.field(rec, "dropped")
		return v == "1" || strings.EqualFold(v, "true"), true
	}
	if h.has("shown") {
		return !(h.num(rec, "shown") > 0), true // NA
	}
	return false, false
}

// ParseCSV parses a frame file of PresentMon or CapFrameX. If process is
// non-empty only that Application is used; otherwise the application with the
// most frames. Within the application the swap chain with the most frames is
// used: an overlay in the game has one of its own.
func ParseCSV(r io.Reader, process string) (*Capture, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	data, enc := DecodeCSVBytes(raw)
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("PresentMon CSV has no header: the file is empty")
	}
	h, err := findHeader(data)
	if err != nil {
		return nil, err
	}
	h.process = exeName(h.process)
	if process != "" && !h.has("app") && h.process != "" && !strings.EqualFold(process, h.process) {
		return nil, fmt.Errorf("the file is a capture of %s, not of %s", h.process, process)
	}
	capture := &Capture{Columns: h.names, Encoding: enc}
	cr := csv.NewReader(bytes.NewReader(h.rows))
	cr.Comma, cr.FieldsPerRecord, cr.LazyQuotes = h.sep, -1, true
	type key struct{ app, swap string }
	type group struct {
		frames             []Frame
		dropped, generated int
	}
	groups := map[key]*group{}
	appCount := map[string]int{}
	droppedKnown := false
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rec) < h.width {
			continue // a damaged row, or the cut-off last line of a stopped capture
		}
		app := h.field(rec, "app")
		if !h.has("app") {
			app = h.process
		}
		k := key{app, h.field(rec, "swap")}
		g := groups[k]
		if g == nil {
			g = &group{}
			groups[k] = g
		}
		if !realFrameTypes[h.field(rec, "type")] {
			g.generated++
			continue
		}
		ft := h.frameTime(rec)
		if math.IsNaN(ft) || ft <= 0 {
			continue
		}
		lost, known := h.dropped(rec)
		droppedKnown = known
		if lost {
			g.dropped++
		}
		g.frames = append(g.frames, Frame{FrameTimeMs: ft, CPUBusyMs: h.num(rec, "cpu"), GPUBusyMs: h.num(rec, "gpu"),
			DisplayMs: h.num(rec, "display"), ClickToPhoton: h.num(rec, "click"), InputMs: h.num(rec, "input"), PresentMode: h.field(rec, "mode")})
		appCount[app]++
	}
	if len(appCount) == 0 {
		return nil, errors.New("PresentMon CSV contains no frames")
	}
	bestApp, found := "", false
	if process != "" && (h.has("app") || h.process != "") {
		for a := range appCount {
			if strings.EqualFold(a, process) {
				bestApp, found = a, true
			}
		}
		if !found {
			return nil, fmt.Errorf("no frames for %s in the capture (apps seen: %s)", process, strings.Join(keys(appCount), ", "))
		}
	} else {
		for a, n := range appCount {
			if !found || n > appCount[bestApp] || (n == appCount[bestApp] && a < bestApp) {
				bestApp, found = a, true
			}
		}
	}
	var best key
	var g *group
	for k, x := range groups {
		if k.app == bestApp && (g == nil || len(x.frames) > len(g.frames) || (len(x.frames) == len(g.frames) && k.swap < best.swap)) {
			best, g = k, x
		}
	}
	capture.Application, capture.SwapChain, capture.Frames, capture.Generated = best.app, best.swap, g.frames, g.generated
	if droppedKnown {
		capture.Dropped = &g.dropped
	}
	for a := range appCount {
		if a != bestApp {
			capture.OtherApps = append(capture.OtherApps, a)
		}
	}
	return capture, nil
}

// writeFrames stores frames in PresentMon's default column names, so that a
// session imported from another format reads like every other one.
func writeFrames(w io.Writer, process string, frames []Frame) error {
	cw := csv.NewWriter(w)
	f := func(v float64) string {
		if math.IsNaN(v) {
			return "NA"
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	if err := cw.Write([]string{"Application", "PresentMode", "MsBetweenPresents", "MsBetweenDisplayChange", "MsCPUBusy", "MsGPUBusy", "MsAllInputToPhotonLatency", "MsClickToPhotonLatency"}); err != nil {
		return err
	}
	for _, x := range frames {
		if err := cw.Write([]string{process, x.PresentMode, f(x.FrameTimeMs), f(x.DisplayMs), f(x.CPUBusyMs), f(x.GPUBusyMs), f(x.InputMs), f(x.ClickToPhoton)}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// exeName completes a process name: CapFrameX may leave the extension out.
func exeName(s string) string {
	if s != "" && !strings.Contains(s, ".") {
		return s + ".exe"
	}
	return s
}

func keys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func parseNum(s string) float64 {
	if s == "" || strings.EqualFold(s, "NA") {
		return math.NaN()
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return f
}

func strconvF(f float64, prec int) string { return strconv.FormatFloat(f, 'f', prec, 64) }
