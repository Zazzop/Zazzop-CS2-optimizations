package netx

import "net/netip"

// Counters reads interface and UDP statistics through documented Win32 APIs.
type Counters interface {
	Interface(ifIndex uint32) (IfStat, error)
	// Hardware lists the real adapters that are up. Traffic of a VPN or a
	// virtual switch passes one of them, so their sum counts it once.
	Hardware() ([]IfStat, error)
	UDP() (UDPStat, error)
	Endpoints() ([]UDPEndpoint, error)
}

// IfStat is the live state of one interface (MIB_IF_ROW2).
type IfStat struct {
	IfIndex     uint32 `json:"ifIndex"`
	Name        string `json:"name,omitempty"` // alias, may be localized: label only
	Oper        int    `json:"operStatus"`     // 1 = up
	Media       int    `json:"mediaState"`     // 1 = connected
	MTU         int    `json:"mtu"`
	RxBps       uint64 `json:"rxBps"`
	TxBps       uint64 `json:"txBps"`
	InOctets    uint64 `json:"inBytes"`
	OutOctets   uint64 `json:"outBytes"`
	InUcast     uint64 `json:"inUnicast"`
	OutUcast    uint64 `json:"outUnicast"`
	InDiscards  uint64 `json:"inDiscards"`
	InErrors    uint64 `json:"inErrors"`
	OutDiscards uint64 `json:"outDiscards"`
	OutErrors   uint64 `json:"outErrors"`
}

// Up reports an interface that can pass packets.
func (s IfStat) Up() bool { return s.Oper == 1 }

// UDPStat holds the PC-wide IPv4 UDP counters. They are not per process.
type UDPStat struct {
	In       uint64 `json:"in"`
	Out      uint64 `json:"out"`
	NoPorts  uint64 `json:"noPorts"`  // arrived for a closed port
	InErrors uint64 `json:"inErrors"` // could not be delivered for another reason
}

// UDPEndpoint is a local UDP socket and the process that owns it.
type UDPEndpoint struct {
	Addr netip.Addr `json:"addr"`
	Port uint16     `json:"port"`
	PID  uint32     `json:"pid"`
}

// CounterDelta is the growth of the error counters over a short interval.
type CounterDelta struct {
	Seconds     float64 `json:"seconds"`
	InUcast     uint64  `json:"inUnicast"`
	InDiscards  uint64  `json:"inDiscards"`
	InErrors    uint64  `json:"inErrors"`
	OutDiscards uint64  `json:"outDiscards"`
	OutErrors   uint64  `json:"outErrors"`
	UDPInErrors uint64  `json:"udpInErrors"`
}

// Bad is the number of packets that went wrong.
func (d CounterDelta) Bad() uint64 {
	return d.InDiscards + d.InErrors + d.OutDiscards + d.OutErrors + d.UDPInErrors
}

// grown returns b-a, or 0 when the counter was reset (adapter restart).
func grown(a, b uint64) uint64 {
	if b < a {
		return 0
	}
	return b - a
}

// mbps converts a byte count over some seconds to Mbit/s.
func mbps(bytes uint64, seconds float64) float64 {
	if seconds <= 0 {
		return 0
	}
	return float64(bytes) * 8 / 1e6 / seconds
}

func counterDelta(a, b IfStat, ua, ub UDPStat, seconds float64) CounterDelta {
	return CounterDelta{Seconds: seconds, InUcast: grown(a.InUcast, b.InUcast),
		InDiscards: grown(a.InDiscards, b.InDiscards), InErrors: grown(a.InErrors, b.InErrors),
		OutDiscards: grown(a.OutDiscards, b.OutDiscards), OutErrors: grown(a.OutErrors, b.OutErrors),
		UDPInErrors: grown(ua.InErrors, ub.InErrors)}
}
