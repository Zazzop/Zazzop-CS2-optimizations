package netx

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Native, read-only counters. They cost microseconds, so the monitor can
// read them every interval; PowerShell would take seconds.

var (
	procGetUdpStatisticsEx2 = iphlpapi.NewProc("GetUdpStatisticsEx2")
	procGetExtendedUdpTable = iphlpapi.NewProc("GetExtendedUdpTable")
)

// winCounters implements Counters.
type winCounters struct{}

// Interface reads MIB_IF_ROW2.
// https://learn.microsoft.com/en-us/windows/win32/api/netioapi/ns-netioapi-mib_if_row2
func (winCounters) Interface(ifIndex uint32) (IfStat, error) {
	row := windows.MibIfRow2{InterfaceIndex: ifIndex}
	if err := windows.GetIfEntry2Ex(windows.MibIfTableNormal, &row); err != nil {
		return IfStat{}, fmt.Errorf("GetIfEntry2Ex(%d): %w", ifIndex, err)
	}
	return ifStat(&row), nil
}

func ifStat(row *windows.MibIfRow2) IfStat {
	return IfStat{
		IfIndex: row.InterfaceIndex, Name: windows.UTF16ToString(row.Alias[:]), Oper: int(row.OperStatus), Media: int(row.MediaConnectState), MTU: int(row.Mtu),
		RxBps: linkSpeed(row.ReceiveLinkSpeed), TxBps: linkSpeed(row.TransmitLinkSpeed),
		InOctets: row.InOctets, OutOctets: row.OutOctets, InUcast: row.InUcastPkts, OutUcast: row.OutUcastPkts,
		InDiscards: row.InDiscards, InErrors: row.InErrors, OutDiscards: row.OutDiscards, OutErrors: row.OutErrors,
	}
}

// Bits of InterfaceAndOperStatusFlags in MIB_IF_ROW2.
const (
	ifHardware = 1 << 0
	ifFilter   = 1 << 1 // a filter driver on top of an adapter repeats its counters
)

// Hardware implements Counters.
func (winCounters) Hardware() ([]IfStat, error) {
	var table *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableNormal, &table); err != nil {
		return nil, fmt.Errorf("GetIfTable2Ex: %w", err)
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	var out []IfStat
	rows := unsafe.Slice(&table.Table[0], table.NumEntries)
	for i := range rows {
		f := rows[i].InterfaceAndOperStatusFlags
		if f&ifHardware == 0 || f&ifFilter != 0 || rows[i].OperStatus != 1 {
			continue
		}
		out = append(out, ifStat(&rows[i]))
	}
	return out, nil
}

// linkSpeed maps the "unknown" marker (all bits set) to 0.
func linkSpeed(v uint64) uint64 {
	if v == ^uint64(0) {
		return 0
	}
	return v
}

// mibUDPStats2 mirrors MIB_UDPSTATS2.
// https://learn.microsoft.com/en-us/windows/win32/api/udpmib/ns-udpmib-mib_udpstats2
type mibUDPStats2 struct {
	InDatagrams  uint64
	NoPorts      uint32
	InErrors     uint32
	OutDatagrams uint64
	NumAddrs     uint32
	_            uint32
}

// UDP reads the IPv4 UDP statistics of the whole PC.
func (winCounters) UDP() (UDPStat, error) {
	if err := procGetUdpStatisticsEx2.Find(); err != nil {
		return UDPStat{}, err
	}
	var s mibUDPStats2
	if r, _, _ := procGetUdpStatisticsEx2.Call(uintptr(unsafe.Pointer(&s)), windows.AF_INET); r != 0 {
		return UDPStat{}, fmt.Errorf("GetUdpStatisticsEx2: %w", windows.Errno(r))
	}
	return UDPStat{In: s.InDatagrams, Out: s.OutDatagrams, NoPorts: uint64(s.NoPorts), InErrors: uint64(s.InErrors)}, nil
}

const udpTableOwnerPID = 1 // UDP_TABLE_OWNER_PID

// Endpoints lists the local UDP endpoints of the PC with their owner.
// Windows keeps no remote address for UDP sockets in this table.
// https://learn.microsoft.com/en-us/windows/win32/api/iphlpapi/nf-iphlpapi-getextendedudptable
func (winCounters) Endpoints() ([]UDPEndpoint, error) {
	if err := procGetExtendedUdpTable.Find(); err != nil {
		return nil, err
	}
	var out []UDPEndpoint
	for _, fam := range []struct {
		af   uintptr
		size int // sizeof(MIB_UDPROW_OWNER_PID) / sizeof(MIB_UDP6ROW_OWNER_PID)
	}{{windows.AF_INET, 12}, {windows.AF_INET6, 28}} {
		b, err := udpTable(fam.af)
		if err != nil {
			return nil, err
		}
		out = append(out, parseUDPTable(b, fam.size)...)
	}
	return out, nil
}

func udpTable(af uintptr) ([]byte, error) {
	size := uint32(16 << 10)
	for range 8 {
		b := make([]byte, size)
		r, _, _ := procGetExtendedUdpTable.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), 1, af, udpTableOwnerPID, 0)
		switch windows.Errno(r) {
		case 0:
			return b, nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			size += 4 << 10 // sockets may appear between the two calls
		default:
			return nil, fmt.Errorf("GetExtendedUdpTable: %w", windows.Errno(r))
		}
	}
	return nil, fmt.Errorf("GetExtendedUdpTable: the table keeps growing")
}

// parseUDPTable decodes MIB_UDPTABLE_OWNER_PID (12-byte rows: address, port,
// pid) or MIB_UDP6TABLE_OWNER_PID (28-byte rows: address, scope, port, pid).
// The port is in network byte order in the low 16 bits.
func parseUDPTable(b []byte, rowSize int) []UDPEndpoint {
	if len(b) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(b))
	var out []UDPEndpoint
	for i := 0; i < n; i++ {
		off := 4 + i*rowSize
		if off+rowSize > len(b) {
			break
		}
		r := b[off : off+rowSize]
		e := UDPEndpoint{PID: binary.LittleEndian.Uint32(r[rowSize-4:]), Port: binary.BigEndian.Uint16(r[rowSize-8:])}
		if rowSize == 12 {
			e.Addr = netip.AddrFrom4([4]byte(r[:4]))
		} else {
			e.Addr = netip.AddrFrom16([16]byte(r[:16]))
		}
		out = append(out, e)
	}
	return out
}
