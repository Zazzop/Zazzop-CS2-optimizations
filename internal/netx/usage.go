package netx

import (
	"fmt"
	"net/netip"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// TCPTable reads TCP connections and their byte counters.
type TCPTable interface {
	Connections() ([]TCPConn, error)
	// CountBytes needs administrator rights.
	CountBytes(TCPConn) error
	Bytes(TCPConn) (in, out uint64, err error)
	Services() (map[uint32][]string, error)
}

// TCPConn is one TCP connection and the process that owns it.
type TCPConn struct {
	Local, Remote netip.AddrPort
	State         uint32
	PID           uint32
	scopes        [2]uint32 // IPv6 scope ids, needed to name the connection again
}

const tcpEstablished = 5 // MIB_TCP_STATE_ESTAB

// heavyProgram is a program known to load a line in the background.
type heavyProgram struct {
	what   string
	advice string
}

// heavyPrograms by executable name, heavyServices by service name. They are
// only named when they transfer data now, never because they are installed.
var (
	heavyPrograms = map[string]heavyProgram{
		"steam.exe":             {"Steam downloads or updates", "pause the download, or in Steam settings > Downloads limit the bandwidth and forbid downloads during gameplay"},
		"onedrive.exe":          {"OneDrive sync", "pause syncing from its tray icon while you play"},
		"dropbox.exe":           {"Dropbox sync", "pause syncing from its tray icon while you play"},
		"googledrivefs.exe":     {"Google Drive sync", "pause syncing from its tray icon while you play"},
		"epicgameslauncher.exe": {"Epic Games downloads", "pause the download in the launcher"},
		"battle.net.exe":        {"Battle.net downloads", "pause the download in the launcher"},
		"eadesktop.exe":         {"EA app downloads", "pause the download in the app"},
		"upc.exe":               {"Ubisoft Connect downloads", "pause the download in the app"},
		"obs64.exe":             {"OBS streaming", "a stream needs steady upload: choose a bitrate well below the upload speed of the line"},
	}
	heavyServices = map[string]heavyProgram{
		"dosvc":    {"Windows Update or Store downloads (Delivery Optimization)", "let it finish, or limit it in Windows settings > Windows Update > Advanced options > Delivery Optimization"},
		"bits":     {"background downloads (BITS: Windows Update and other programs)", "let it finish before you play"},
		"wuauserv": {"Windows Update", "let it finish, or pause updates for a week in Windows settings"},
	}
)

const (
	// Below this nobody loads the line: chat, sync checks and ads stay under it.
	busyMbps = 0.5
	// A process counts as transferring from here on.
	movingMbps = 0.1
)

// ProcUsage is one program with network connections.
type ProcUsage struct {
	Name     string   `json:"name"`
	PIDs     []uint32 `json:"pids"`
	Services []string `json:"services,omitempty"` // for svchost.exe
	// Connections counts established TCP connections to other machines.
	Connections int `json:"connections"`
	Remotes     int `json:"remoteAddresses"`
	UDPSockets  int `json:"udpSockets"`
	// TCP payload per second; null = not measured (needs administrator rights).
	RxMbps *float64 `json:"rxMbps"`
	TxMbps *float64 `json:"txMbps"`
	// Transferring is null when it cannot be known.
	Transferring *bool `json:"transferring"`

	rx, tx uint64
}

// HeavyUse is a known background program that transfers data now.
type HeavyUse struct {
	Name   string   `json:"name"`
	What   string   `json:"what"`
	RxMbps *float64 `json:"rxMbps"`
	TxMbps *float64 `json:"txMbps"`
	Advice string   `json:"advice"`
}

// UsageResult is the result of `network usage`.
type UsageResult struct {
	Seconds float64 `json:"seconds"`
	// RxMbps and TxMbps are the traffic of all real network adapters.
	RxMbps float64 `json:"rxMbps"`
	TxMbps float64 `json:"txMbps"`
	Busy   bool    `json:"busy"` // more than 0.5 Mbit/s in one direction
	// PerProcess says whether the numbers of single programs were measured.
	PerProcess bool   `json:"perProcess"`
	Measured   string `json:"measured"`
	// Unattributed is traffic no program could be named for.
	UnattributedRx *float64    `json:"unattributedRxMbps,omitempty"`
	UnattributedTx *float64    `json:"unattributedTxMbps,omitempty"`
	Processes      []ProcUsage `json:"processes"`
	Heavy          []HeavyUse  `json:"heavy"`
	// Possible lists known programs that have open connections while the line
	// is busy, when it cannot be measured which one it is.
	Possible []HeavyUse `json:"possible,omitempty"`
	Stopped  bool       `json:"stoppedByUser,omitempty"`
	Summary  string     `json:"summary"`
}

func (r UsageResult) CSV() ([]string, [][]string) {
	h := []string{"process", "pids", "services", "connections", "remote_addresses", "udp_sockets", "rx_mbps", "tx_mbps"}
	opt := func(v *float64) string {
		if v == nil {
			return ""
		}
		return f2(*v)
	}
	var rows [][]string
	for _, p := range r.Processes {
		rows = append(rows, []string{p.Name, joinPIDs(p.PIDs), strings.Join(p.Services, " "), strconv.Itoa(p.Connections), strconv.Itoa(p.Remotes), strconv.Itoa(p.UDPSockets), opt(p.RxMbps), opt(p.TxMbps)})
	}
	return h, rows
}

func joinPIDs(p []uint32) string {
	s := make([]string, len(p))
	for i, v := range p {
		s[i] = strconv.FormatUint(uint64(v), 10)
	}
	return strings.Join(s, " ")
}

const (
	measuredPerProcess = "TCP payload per program from the connection statistics of Windows (ESTATS). " +
		"UDP and QUIC (browsers, Discord voice, games), packet headers and connections shorter than a second are not counted per program: they show up as unattributed"
	measuredTotals = "connections per program and the total traffic of the network adapters. " +
		"Windows shows the traffic of single programs only to administrators: start cs2opt as administrator to see who it is"
)

// LiveUsage is one second of `network usage`.
type LiveUsage struct {
	Type    string    `json:"type"` // "usage"
	Second  int       `json:"second"`
	Total   int       `json:"total"`
	RxMbps  float64   `json:"rxMbps"`
	TxMbps  float64   `json:"txMbps"`
	Busiest []ProcNow `json:"busiest,omitempty"` // administrators only
}

// ProcNow is one program in a LiveUsage.
type ProcNow struct {
	Name   string  `json:"name"`
	RxMbps float64 `json:"rxMbps"`
	TxMbps float64 `json:"txMbps"`
}

func runUsage(c *cli.Ctx, args []string) error {
	fs := c.Flags("network usage", "Shows which programs use the network now.\n"+
		"Without administrator rights: open connections per program and the total traffic of the adapters.\n"+
		"As administrator: also the TCP traffic of every program. For that Windows counts the bytes of the open\n"+
		"connections; the counters end with each connection. Nothing else is changed.")
	duration := fs.Duration("duration", 5*time.Second, "how long to measure (2s to 10m)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *duration < 2*time.Second || *duration > 10*time.Minute {
		return fmt.Errorf("%w: need 2s <= --duration <= 10m", cli.ErrUsage)
	}
	res, err := measureUsage(c, int(*duration/time.Second))
	if err != nil {
		return err
	}
	return c.Emit(res, func() { renderUsage(c, res) })
}

// usageMeter follows the byte counters of all connections.
type usageMeter struct {
	perProcess bool
	conns      map[TCPConn]*connBytes
}

type connBytes struct{ in, out, lastIn, lastOut uint64 }

// key names a connection without its state, which changes when it closes.
func (t TCPConn) key() TCPConn { t.State = 0; return t }

// remote reports a connection to another machine.
func (t TCPConn) remote() bool {
	a := t.Remote.Addr().Unmap()
	return t.State == tcpEstablished && a.IsValid() && !a.IsLoopback() && !a.IsUnspecified() && t.Remote.Addr() != t.Local.Addr()
}

// read adds what every connection moved since the last call, per process.
func (m *usageMeter) read(conns []TCPConn) map[uint32][2]uint64 {
	moved := map[uint32][2]uint64{}
	if !m.perProcess {
		return moved
	}
	tried, worked := 0, 0
	for _, t := range conns {
		if !t.remote() {
			continue
		}
		b := m.conns[t.key()]
		if b == nil {
			tried++
			if sys.TCP.CountBytes(t) != nil {
				continue // closed since the list was read
			}
			b = &connBytes{}
			if in, out, err := sys.TCP.Bytes(t); err == nil {
				b.lastIn, b.lastOut = in, out // counted before this run
			}
			m.conns[t.key()] = b
			worked++
			continue
		}
		in, out, err := sys.TCP.Bytes(t)
		if err != nil {
			continue
		}
		dIn, dOut := grown(b.lastIn, in), grown(b.lastOut, out)
		b.lastIn, b.lastOut = in, out
		b.in, b.out = b.in+dIn, b.out+dOut
		v := moved[t.PID]
		moved[t.PID] = [2]uint64{v[0] + dIn, v[1] + dOut}
	}
	// Refused for every connection: the counters are not available here.
	if len(m.conns) == 0 && tried > 0 && worked == 0 {
		m.perProcess = false
	}
	return moved
}

// hardwareBytes sums the counters of all real adapters.
func hardwareBytes() (in, out uint64, err error) {
	ifs, err := sys.Counters.Hardware()
	for _, s := range ifs {
		in, out = in+s.InOctets, out+s.OutOctets
	}
	return in, out, err
}

func measureUsage(c *cli.Ctx, seconds int) (UsageResult, error) {
	names, err := processNames()
	if err != nil {
		return UsageResult{}, err
	}
	in0, out0, err := hardwareBytes()
	if err != nil {
		return UsageResult{}, fmt.Errorf("adapter counters: %w", err)
	}
	m := &usageMeter{perProcess: c.Elevated, conns: map[TCPConn]*connBytes{}}
	start := sys.Now()
	conns, err := sys.TCP.Connections()
	if err != nil {
		return UsageResult{}, err
	}
	m.read(conns)
	all := map[TCPConn]bool{}
	note := func() {
		for _, t := range conns {
			if t.remote() {
				all[t.key()] = true
			}
		}
	}
	note()
	at, inP, outP := start, in0, out0
	for s := 1; s <= seconds; s++ {
		if sys.Sleep(c, start.Add(time.Duration(s)*time.Second).Sub(sys.Now())) != nil {
			break
		}
		if next, err := sys.TCP.Connections(); err == nil {
			conns = next
			note()
		}
		moved := m.read(conns)
		in, out, err := hardwareBytes()
		if err != nil {
			return UsageResult{}, fmt.Errorf("adapter counters: %w", err)
		}
		now := sys.Now()
		gap := now.Sub(at).Seconds()
		e := LiveUsage{Type: "usage", Second: s, Total: seconds, RxMbps: round1(mbps(grown(inP, in), gap)), TxMbps: round1(mbps(grown(outP, out), gap)),
			Busiest: busiest(moved, names, gap)}
		at, inP, outP = now, in, out
		progress(c, "measuring", s, seconds)
		c.UI.Live(e)
	}
	took := at.Sub(start).Seconds()
	res := UsageResult{Seconds: round1(took), PerProcess: m.perProcess, Measured: measuredTotals, Stopped: c.Err() != nil, Heavy: []HeavyUse{}}
	if took <= 0 {
		return res, cli.ErrCancelled // no full second was measured
	}
	res.RxMbps, res.TxMbps = mbps(grown(in0, inP), took), mbps(grown(out0, outP), took)
	res.Busy = max(res.RxMbps, res.TxMbps) >= busyMbps
	if m.perProcess {
		res.Measured = measuredPerProcess
	}
	if now, err := processNames(); err == nil { // programs that started meanwhile
		for pid, n := range now {
			names[pid] = n
		}
	}
	services, _ := sys.TCP.Services()
	udp, _ := sys.Counters.Endpoints()
	res.Processes = groupUsage(all, m, udp, names, services, took)
	res.finish()
	return res, nil
}

func processNames() (map[uint32]string, error) {
	ps, err := sys.Procs()
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	out := make(map[uint32]string, len(ps))
	for _, p := range ps {
		out[p.PID] = p.Name
	}
	return out, nil
}

func busiest(moved map[uint32][2]uint64, names map[uint32]string, seconds float64) []ProcNow {
	sum := map[string][2]uint64{}
	for pid, v := range moved {
		s := sum[names[pid]]
		sum[names[pid]] = [2]uint64{s[0] + v[0], s[1] + v[1]}
	}
	var out []ProcNow
	for n, v := range sum {
		p := ProcNow{Name: n, RxMbps: round1(mbps(v[0], seconds)), TxMbps: round1(mbps(v[1], seconds))}
		if p.RxMbps+p.TxMbps > 0 {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].RxMbps+out[i].TxMbps, out[j].RxMbps+out[j].TxMbps
		if a != b {
			return a > b
		}
		return out[i].Name < out[j].Name
	})
	return out[:min(5, len(out))]
}

// groupUsage makes one row per program. Service hosts stay apart, because
// "svchost.exe" alone says nothing.
func groupUsage(conns map[TCPConn]bool, m *usageMeter, udp []UDPEndpoint, names map[uint32]string, services map[uint32][]string, seconds float64) []ProcUsage {
	rows := map[string]*ProcUsage{}
	remotes := map[string]map[netip.Addr]bool{}
	row := func(pid uint32) (*ProcUsage, string) {
		name := names[pid]
		if name == "" {
			name = "(ended process)"
		}
		key := strings.ToLower(name)
		if key == "svchost.exe" {
			key += strconv.FormatUint(uint64(pid), 10)
		}
		r := rows[key]
		if r == nil {
			r = &ProcUsage{Name: name}
			rows[key], remotes[key] = r, map[netip.Addr]bool{}
			if strings.EqualFold(name, "svchost.exe") {
				r.Services = services[pid]
			}
		}
		known := false
		for _, p := range r.PIDs {
			known = known || p == pid
		}
		if !known {
			r.PIDs = append(r.PIDs, pid)
		}
		return r, key
	}
	self := uint32(os.Getpid())
	for t := range conns {
		if t.PID == self {
			continue
		}
		r, key := row(t.PID)
		r.Connections++
		remotes[key][t.Remote.Addr().Unmap()] = true
		if b := m.conns[t.key()]; b != nil {
			r.rx, r.tx = r.rx+b.in, r.tx+b.out
		}
	}
	for _, e := range udp {
		if e.PID != self && e.PID != 0 && !e.Addr.IsLoopback() {
			r, _ := row(e.PID)
			r.UDPSockets++
		}
	}
	out := make([]ProcUsage, 0, len(rows))
	for key, r := range rows {
		r.Remotes = len(remotes[key])
		if m.perProcess {
			rx, tx := mbps(r.rx, seconds), mbps(r.tx, seconds)
			r.RxMbps, r.TxMbps = optional(rx), optional(tx)
			if moving := max(rx, tx) >= movingMbps; moving || r.UDPSockets == 0 {
				r.Transferring = &moving
			}
		}
		sort.Slice(r.PIDs, func(i, j int) bool { return r.PIDs[i] < r.PIDs[j] })
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if x, y := a.rx+a.tx, b.rx+b.tx; x != y {
			return x > y
		}
		if a.Connections != b.Connections {
			return a.Connections > b.Connections
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.PIDs[0] < b.PIDs[0]
	})
	return out
}

// known returns the heavy program behind a row, if it is one.
func (p ProcUsage) known() (heavyProgram, bool) {
	if h, ok := heavyPrograms[strings.ToLower(p.Name)]; ok {
		return h, true
	}
	for _, s := range p.Services {
		if h, ok := heavyServices[strings.ToLower(s)]; ok {
			return h, true
		}
	}
	return heavyProgram{}, false
}

// finish names the heavy programs and writes the summary.
func (r *UsageResult) finish() {
	no := false
	var rx, tx uint64
	for i := range r.Processes {
		p := &r.Processes[i]
		rx, tx = rx+p.rx, tx+p.tx
		if !r.Busy && p.Transferring == nil {
			p.Transferring = &no // the whole PC is quiet, so this program is too
		}
		h, ok := p.known()
		if !ok {
			continue
		}
		use := HeavyUse{Name: p.Name, What: h.what, RxMbps: p.RxMbps, TxMbps: p.TxMbps, Advice: h.advice}
		switch {
		case p.peak() >= busyMbps:
			r.Heavy = append(r.Heavy, use)
		case !r.PerProcess && r.Busy && p.Connections > 0:
			r.Possible = append(r.Possible, use)
		}
	}
	r.RxMbps, r.TxMbps = *optional(r.RxMbps), *optional(r.TxMbps)
	if r.PerProcess {
		r.UnattributedRx = optional(max(0, r.RxMbps-mbps(rx, r.Seconds)))
		r.UnattributedTx = optional(max(0, r.TxMbps-mbps(tx, r.Seconds)))
	}
	line := fmt.Sprintf("%.1f Mbit/s down, %.1f Mbit/s up", r.RxMbps, r.TxMbps)
	switch {
	case !r.Busy:
		r.Summary = line + ": nothing loads the connection now"
	case len(r.Heavy) > 0:
		h := r.Heavy[0]
		r.Summary = fmt.Sprintf("%s: %s (%s) uses %.1f down, %.1f up. To free the line: %s", line, h.What, h.Name, deref(h.RxMbps), deref(h.TxMbps), h.Advice)
	case len(r.Processes) > 0 && r.Processes[0].peak() >= busyMbps:
		p := r.Processes[0]
		r.Summary = fmt.Sprintf("%s: most of it is %s (%.1f down, %.1f up)", line, p.Name, deref(p.RxMbps), deref(p.TxMbps))
	case r.PerProcess:
		r.Summary = line + ": no single TCP program explains it, it is probably UDP or QUIC traffic (browser, voice, video, game)"
	case len(r.Possible) > 0:
		n := make([]string, len(r.Possible))
		for i, h := range r.Possible {
			n[i] = h.Name
		}
		r.Summary = line + ": which program it is was not measured. Known candidates with open connections: " + strings.Join(n, ", ") + ". Start cs2opt as administrator to see it"
	default:
		r.Summary = line + ": which program it is was not measured. Start cs2opt as administrator to see it"
	}
}

// peak is the larger direction of a program, 0 when not measured.
func (p ProcUsage) peak() float64 { return max(deref(p.RxMbps), deref(p.TxMbps)) }

func renderUsage(c *cli.Ctx, r UsageResult) {
	c.UI.Header(fmt.Sprintf("Network usage (%.0f s)", r.Seconds))
	const show = 15
	var rows [][]string
	for _, p := range r.Processes[:min(show, len(r.Processes))] {
		name := p.Name
		if len(p.Services) > 0 {
			name += " " + c.UI.Dim("("+strings.Join(p.Services[:min(3, len(p.Services))], ", ")+")")
		}
		row := []string{name, strconv.Itoa(p.Connections), strconv.Itoa(p.Remotes), strconv.Itoa(p.UDPSockets)}
		if r.PerProcess {
			row = append(row, f2(deref(p.RxMbps)), f2(deref(p.TxMbps)))
		}
		rows = append(rows, row)
	}
	hdr := []string{"PROGRAM", "TCP CONNECTIONS", "ADDRESSES", "UDP SOCKETS"}
	if r.PerProcess {
		hdr = append(hdr, "DOWN MBIT/S", "UP MBIT/S")
	}
	c.UI.Table(hdr, rows)
	if n := len(r.Processes); n > show {
		c.UI.Info("%d more programs in --json", n-show)
	}
	if r.Busy {
		c.UI.Warn("%s", r.Summary)
	} else {
		c.UI.OK("%s", r.Summary)
	}
	c.UI.Info("measured: %s", r.Measured)
}
