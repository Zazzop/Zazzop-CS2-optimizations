package netx

import (
	"encoding/binary"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

func conn(pid uint32, remote string, port uint16) TCPConn {
	return TCPConn{State: tcpEstablished, PID: pid, Local: netip.MustParseAddrPort("192.168.1.5:50000"),
		Remote: netip.AddrPortFrom(netip.MustParseAddr(remote), port)}
}

// usageRun measures 5 s with a line that moves mbit per second.
func usageRun(t *testing.T, elevated bool, mbit float64, tcp *fakeTCP) UsageResult {
	t.Helper()
	clk := newClock()
	start := clk.now()
	withSys(t, func(e *sysEnv) {
		clk.install(e)
		e.TCP = tcp
		e.Counters = fakeCounters{eps: []UDPEndpoint{{Addr: netip.MustParseAddr("0.0.0.0"), Port: 5000, PID: 40}},
			ifn: func(uint32) (IfStat, error) {
				b := uint64(clk.now().Sub(start).Seconds() * mbit * 1e6 / 8)
				return IfStat{Oper: 1, InOctets: 1000 + b, OutOctets: 1000}, nil
			}}
		e.Procs = func() ([]core.Proc, error) {
			return []core.Proc{{PID: 10, Name: "steam.exe"}, {PID: 20, Name: "svchost.exe"}, {PID: 30, Name: "svchost.exe"}, {PID: 40, Name: "chrome.exe"}, {PID: 41, Name: "chrome.exe"}}, nil
		}
	})
	tc := testCtx(t, false)
	tc.Elevated = elevated
	tc.SetJSON(true)
	live := 0
	tc.UI.Sink = func(e core.Event) {
		if _, ok := e.Data.(LiveUsage); ok {
			live++
		}
	}
	if err := runUsage(tc.Ctx, nil); err != nil {
		t.Fatal(err)
	}
	if live != 5 {
		t.Errorf("%d live events", live)
	}
	var r UsageResult
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func usageConns() *fakeTCP {
	return &fakeTCP{
		conns: []TCPConn{conn(10, "203.0.113.1", 443), conn(20, "203.0.113.2", 443), conn(30, "203.0.113.3", 80), conn(40, "203.0.113.4", 443), conn(41, "203.0.113.4", 444),
			{State: tcpEstablished, PID: 40, Local: netip.MustParseAddrPort("127.0.0.1:9"), Remote: netip.MustParseAddrPort("127.0.0.1:8")},
			{State: 2, PID: 40}},
		services: map[uint32][]string{20: {"Dnscache"}, 30: {"DoSvc"}},
	}
}

func TestUsageAsAdministrator(t *testing.T) {
	tcp := usageConns()
	tcp.perRead = map[uint32]uint64{30: 2_500_000} // 20 Mbit/s for Delivery Optimization
	r := usageRun(t, true, 25, tcp)
	if !r.PerProcess || !r.Busy || len(r.Heavy) != 1 || !strings.Contains(r.Heavy[0].What, "Delivery Optimization") || !near(*r.Heavy[0].RxMbps, 20) {
		t.Fatalf("%+v", r)
	}
	if r.UnattributedRx == nil || !near(*r.UnattributedRx, 5) {
		t.Errorf("unattributed %v", r.UnattributedRx)
	}
	top := r.Processes[0]
	if top.Services[0] != "DoSvc" || top.Transferring == nil || !*top.Transferring {
		t.Errorf("%+v", top)
	}
	for _, p := range r.Processes {
		switch p.Name {
		case "steam.exe":
			if p.Transferring == nil || *p.Transferring {
				t.Error("an idle Steam must not be blamed")
			}
		case "chrome.exe":
			if p.Connections != 2 || p.Remotes != 1 || p.UDPSockets != 1 || len(p.PIDs) != 2 || p.Transferring != nil {
				t.Errorf("a browser may use QUIC, which is not measured: %+v", p)
			}
		}
	}
	if tcp.counting != 5 {
		t.Errorf("counters switched on for %d connections, want the 5 remote ones", tcp.counting)
	}
}

func TestUsageWithoutAdministrator(t *testing.T) {
	r := usageRun(t, false, 25, usageConns())
	if r.PerProcess || len(r.Heavy) != 0 || len(r.Possible) != 2 || !strings.Contains(r.Summary, "not measured") || !strings.Contains(r.Measured, "administrator") {
		t.Errorf("%+v", r)
	}
	for _, p := range r.Processes {
		if p.RxMbps != nil || p.Transferring != nil {
			t.Errorf("not measured, but reported: %+v", p)
		}
	}
	// A quiet line proves that nobody transfers, whoever has connections open.
	r = usageRun(t, false, 0.05, usageConns())
	if r.Busy || len(r.Possible) != 0 || !strings.Contains(r.Summary, "nothing loads") || *r.Processes[0].Transferring {
		t.Errorf("%+v", r)
	}
}

func TestUsageCountersRefused(t *testing.T) {
	tcp := usageConns()
	tcp.denied = true
	if r := usageRun(t, true, 25, tcp); r.PerProcess || r.Processes[0].RxMbps != nil {
		t.Errorf("%+v", r)
	}
}

func TestTCPTableRows(t *testing.T) {
	le := binary.LittleEndian
	b := make([]byte, 4+tcpRowSize4)
	le.PutUint32(b, 1)
	r := b[4:]
	le.PutUint32(r, tcpEstablished)
	copy(r[4:], []byte{192, 168, 1, 5})
	binary.BigEndian.PutUint16(r[8:], 50000)
	copy(r[12:], []byte{203, 0, 113, 9})
	binary.BigEndian.PutUint16(r[16:], 443)
	le.PutUint32(r[20:], 77)
	got := parseTCPTable(b, tcpRowSize4)
	if len(got) != 1 || got[0].PID != 77 || got[0].Local.String() != "192.168.1.5:50000" || got[0].Remote.String() != "203.0.113.9:443" || !got[0].remote() {
		t.Fatalf("%+v", got)
	}
	// The row given to the statistics functions repeats the first 20 bytes.
	for i, v := range tcpRow(got[0]) {
		if v != le.Uint32(r[i*4:]) {
			t.Errorf("field %d: %x", i, v)
		}
	}

	b = make([]byte, 4+tcpRowSize6)
	le.PutUint32(b, 1)
	r = b[4:]
	la, ra := netip.MustParseAddr("fe80::1").As16(), netip.MustParseAddr("2001:db8::2").As16()
	copy(r, la[:])
	le.PutUint32(r[16:], 12)
	binary.BigEndian.PutUint16(r[20:], 50001)
	copy(r[24:], ra[:])
	binary.BigEndian.PutUint16(r[44:], 443)
	le.PutUint32(r[48:], tcpEstablished)
	le.PutUint32(r[52:], 78)
	got = parseTCPTable(b, tcpRowSize6)
	if len(got) != 1 || got[0].PID != 78 || got[0].Remote.String() != "[2001:db8::2]:443" || got[0].scopes[0] != 12 {
		t.Fatalf("%+v", got)
	}
	row := tcpRow(got[0])
	if len(row) != 13 || row[0] != tcpEstablished || row[5] != 12 || row[6] != le.Uint32(r[20:]) || row[12] != le.Uint32(r[44:]) {
		t.Errorf("%x", row)
	}
	if len(parseTCPTable(b[:20], tcpRowSize6)) != 0 {
		t.Error("a cut table must not be read past its end")
	}
}
