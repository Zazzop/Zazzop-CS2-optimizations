package netx

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procGetExtendedTCPTable = iphlpapi.NewProc("GetExtendedTcpTable")
	procSetEStats4          = iphlpapi.NewProc("SetPerTcpConnectionEStats")
	procGetEStats4          = iphlpapi.NewProc("GetPerTcpConnectionEStats")
	procSetEStats6          = iphlpapi.NewProc("SetPerTcp6ConnectionEStats")
	procGetEStats6          = iphlpapi.NewProc("GetPerTcp6ConnectionEStats")
)

// winTCP implements TCPTable.
type winTCP struct{}

const (
	tcpTableOwnerPIDAll = 5 // TCP_TABLE_OWNER_PID_ALL
	tcpRowSize4         = 24
	tcpRowSize6         = 56
)

// Connections lists the TCP connections of the PC with their owner.
// https://learn.microsoft.com/en-us/windows/win32/api/iphlpapi/nf-iphlpapi-getextendedtcptable
func (winTCP) Connections() ([]TCPConn, error) {
	if err := procGetExtendedTCPTable.Find(); err != nil {
		return nil, err
	}
	var out []TCPConn
	for _, fam := range []struct {
		af   uintptr
		size int
	}{{windows.AF_INET, tcpRowSize4}, {windows.AF_INET6, tcpRowSize6}} {
		b, err := tcpTable(fam.af)
		if err != nil {
			return nil, err
		}
		out = append(out, parseTCPTable(b, fam.size)...)
	}
	return out, nil
}

func tcpTable(af uintptr) ([]byte, error) {
	size := uint32(32 << 10)
	for range 8 {
		b := make([]byte, size)
		r, _, _ := procGetExtendedTCPTable.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), 0, af, tcpTableOwnerPIDAll, 0)
		switch windows.Errno(r) {
		case 0:
			return b, nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			size += 8 << 10 // connections may appear between the two calls
		default:
			return nil, fmt.Errorf("GetExtendedTcpTable: %w", windows.Errno(r))
		}
	}
	return nil, errors.New("GetExtendedTcpTable: the table keeps growing")
}

// parseTCPTable decodes MIB_TCPTABLE_OWNER_PID (state, local address and
// port, remote address and port, pid) or MIB_TCP6TABLE_OWNER_PID (local
// address, scope, port, remote address, scope, port, state, pid). Ports are in
// network byte order in the low 16 bits.
func parseTCPTable(b []byte, rowSize int) []TCPConn {
	if len(b) < 4 {
		return nil
	}
	u32, port := binary.LittleEndian.Uint32, binary.BigEndian.Uint16
	var out []TCPConn
	for i := range int(u32(b)) {
		off := 4 + i*rowSize
		if off+rowSize > len(b) {
			break
		}
		r := b[off : off+rowSize]
		var c TCPConn
		if rowSize == tcpRowSize4 {
			c = TCPConn{State: u32(r), PID: u32(r[20:]),
				Local:  netip.AddrPortFrom(netip.AddrFrom4([4]byte(r[4:8])), port(r[8:])),
				Remote: netip.AddrPortFrom(netip.AddrFrom4([4]byte(r[12:16])), port(r[16:]))}
		} else {
			c = TCPConn{State: u32(r[48:]), PID: u32(r[52:]),
				Local:  netip.AddrPortFrom(netip.AddrFrom16([16]byte(r[:16])), port(r[20:])),
				Remote: netip.AddrPortFrom(netip.AddrFrom16([16]byte(r[24:40])), port(r[44:])),
				scopes: [2]uint32{u32(r[16:]), u32(r[40:])}}
		}
		out = append(out, c)
	}
	return out
}

// tcpRow builds the MIB_TCPROW (20 bytes) or MIB_TCP6ROW (52 bytes) that names
// a connection for the statistics functions. A uint32 slice keeps it aligned.
func tcpRow(c TCPConn) []uint32 {
	le := binary.LittleEndian
	netPort := func(p uint16) uint32 { return uint32(p>>8 | p<<8) }
	if c.Local.Addr().Is4() {
		l, r := c.Local.Addr().As4(), c.Remote.Addr().As4()
		return []uint32{c.State, le.Uint32(l[:]), netPort(c.Local.Port()), le.Uint32(r[:]), netPort(c.Remote.Port())}
	}
	row := make([]uint32, 0, 13)
	addr := func(a netip.Addr) {
		b := a.As16()
		for i := 0; i < 16; i += 4 {
			row = append(row, le.Uint32(b[i:]))
		}
	}
	row = append(row, c.State)
	addr(c.Local.Addr())
	row = append(row, c.scopes[0], netPort(c.Local.Port()))
	addr(c.Remote.Addr())
	return append(row, c.scopes[1], netPort(c.Remote.Port()))
}

const estatsData = 1 // TcpConnectionEstatsData

// CountBytes switches on the byte counters of one connection. Windows allows
// this only for administrators. They end with the connection, and Microsoft
// advises against switching them off again: another program may use them.
// https://learn.microsoft.com/en-us/windows/win32/api/iphlpapi/nf-iphlpapi-setpertcpconnectionestats
func (winTCP) CountBytes(c TCPConn) error {
	p := procSetEStats6
	if c.Local.Addr().Is4() {
		p = procSetEStats4
	}
	if err := p.Find(); err != nil {
		return err
	}
	row, enable := tcpRow(c), byte(1) // TCP_ESTATS_DATA_RW_v0: one BOOLEAN
	r, _, _ := p.Call(uintptr(unsafe.Pointer(&row[0])), estatsData, uintptr(unsafe.Pointer(&enable)), 0, 1, 0)
	if r != 0 {
		return windows.Errno(r)
	}
	return nil
}

// tcpDataROD is TCP_ESTATS_DATA_ROD_v0.
type tcpDataROD struct {
	DataBytesOut, DataSegsOut, DataBytesIn, DataSegsIn, SegsOut, SegsIn uint64
	SoftErrors, SoftErrorReason, SndUna, SndNxt, SndMax                 uint32
	_                                                                   uint32
	ThruBytesAcked                                                      uint64
	RcvNxt                                                              uint32
	_                                                                   uint32
	ThruBytesReceived                                                   uint64
}

// Bytes reads the counters started by CountBytes.
func (winTCP) Bytes(c TCPConn) (in, out uint64, err error) {
	p := procGetEStats6
	if c.Local.Addr().Is4() {
		p = procGetEStats4
	}
	if err := p.Find(); err != nil {
		return 0, 0, err
	}
	row := tcpRow(c)
	var on byte
	var d tcpDataROD
	r, _, _ := p.Call(uintptr(unsafe.Pointer(&row[0])), estatsData, uintptr(unsafe.Pointer(&on)), 0, 1, 0, 0, 0,
		uintptr(unsafe.Pointer(&d)), 0, unsafe.Sizeof(d))
	if r != 0 {
		return 0, 0, windows.Errno(r)
	}
	if on == 0 {
		return 0, 0, errors.New("byte counters are off for this connection")
	}
	return d.DataBytesIn, d.DataBytesOut, nil
}

// Services maps process ids to the names of the running services they host.
func (winTCP) Services() (map[uint32][]string, error) {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return nil, fmt.Errorf("OpenSCManager: %w", err)
	}
	defer windows.CloseServiceHandle(h)
	// 256 KB is the largest buffer the function takes; running services fit
	// many times. uint64, because the entries start with pointers.
	b := make([]uint64, 32<<10)
	var need, n uint32
	err = windows.EnumServicesStatusEx(h, windows.SC_ENUM_PROCESS_INFO, windows.SERVICE_WIN32, windows.SERVICE_ACTIVE,
		(*byte)(unsafe.Pointer(&b[0])), uint32(len(b)*8), &need, &n, nil, nil)
	if err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
		return nil, fmt.Errorf("EnumServicesStatusEx: %w", err)
	}
	out := map[uint32][]string{}
	for _, s := range unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&b[0])), n) {
		pid := s.ServiceStatusProcess.ProcessId
		out[pid] = append(out[pid], windows.UTF16PtrToString(s.ServiceName))
	}
	return out, nil
}
