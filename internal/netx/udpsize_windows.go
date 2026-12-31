package netx

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// paddedQuery is buildQuery filled up to size bytes with the EDNS padding
// option (RFC 7830), which resolvers ignore.
func paddedQuery(id uint16, name string, size int) ([]byte, error) {
	b, err := buildQuery(id, name)
	if err != nil {
		return nil, err
	}
	const optHeader = 11 + 4 // empty name, type, class, ttl, length; option code, length
	pad := size - len(b) - optHeader
	if pad < 0 || size > 1472 {
		return nil, fmt.Errorf("a DNS query cannot have %d bytes", size)
	}
	be := binary.BigEndian
	be.PutUint16(b[10:], 1)                     // ARCOUNT
	b = append(b, 0, 0, 41, 1232>>8, 1232&0xFF) // OPT, largest reply 1232 bytes
	b = append(b, 0, 0, 0, 0)
	b = be.AppendUint16(b, uint16(pad+4))
	b = be.AppendUint16(b, 12) // padding
	b = be.AppendUint16(b, uint16(pad))
	return append(b, make([]byte, pad)...), nil
}

const ipDontFragment = 14 // IP_DONTFRAGMENT (ws2ipdef.h)

// udpFits sends one DNS query that makes a UDP packet of the given size,
// headers included, which routers may not split. An answer proves that packets
// of this size get out. No answer proves nothing.
func udpFits(ctx context.Context, server netip.Addr, bytes int) error {
	var idb [2]byte
	_, _ = rand.Read(idb[:])
	id := binary.BigEndian.Uint16(idb[:])
	q, err := paddedQuery(id, verifyName, bytes-ipICMPHeader) // a UDP header has 8 bytes as well
	if err != nil {
		return err
	}
	const timeout = 700 * time.Millisecond
	d := net.Dialer{Timeout: timeout, Control: func(_, _ string, rc syscall.RawConn) error {
		var serr error
		err := rc.Control(func(fd uintptr) {
			serr = windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, ipDontFragment, 1)
		})
		if err != nil {
			return err
		}
		return serr
	}}
	conn, err := d.DialContext(ctx, "udp4", netip.AddrPortFrom(server, 53).String())
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write(q); err != nil {
		return err
	}
	buf := make([]byte, 1500)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return err
		}
		if _, err := parseReply(buf[:n], id); err == nil {
			return nil // even an error code is an answer to the whole packet
		}
	}
}
