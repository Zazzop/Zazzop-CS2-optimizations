package netx

import (
	"encoding/binary"
	"testing"
)

func TestParseUDPTable(t *testing.T) {
	b := make([]byte, 4+2*12+3) // two complete rows, trailing garbage
	binary.LittleEndian.PutUint32(b, 3)
	copy(b[4:], []byte{192, 168, 1, 20, 0x69, 0x87, 0, 0, 0x39, 0x30, 0, 0}) // port 27015, pid 12345
	got := parseUDPTable(b, 12)
	if len(got) != 2 || got[0].Addr.String() != "192.168.1.20" || got[0].Port != 27015 || got[0].PID != 12345 {
		t.Errorf("v4: %+v", got)
	}
	b6 := make([]byte, 4+28)
	binary.LittleEndian.PutUint32(b6, 1)
	b6[4+15] = 1
	binary.BigEndian.PutUint16(b6[4+20:], 5353)
	binary.LittleEndian.PutUint32(b6[4+24:], 7)
	got = parseUDPTable(b6, 28)
	if len(got) != 1 || got[0].Addr.String() != "::1" || got[0].Port != 5353 || got[0].PID != 7 {
		t.Errorf("v6: %+v", got)
	}
	if parseUDPTable(nil, 12) != nil {
		t.Error("empty table")
	}
}

func TestCounterDeltaSurvivesReset(t *testing.T) {
	a := IfStat{InErrors: 10, InDiscards: 5, InUcast: 100}
	b := IfStat{InErrors: 12, InDiscards: 0, InUcast: 900} // discards reset by an adapter restart
	d := counterDelta(a, b, UDPStat{InErrors: 1}, UDPStat{InErrors: 4}, 2)
	if d.InErrors != 2 || d.InDiscards != 0 || d.UDPInErrors != 3 || d.Bad() != 5 || d.InUcast != 800 {
		t.Errorf("%+v", d)
	}
}
