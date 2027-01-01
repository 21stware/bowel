package procinfo

import (
	"encoding/binary"
	"net/netip"
	"testing"
)

func TestParseListenTable(t *testing.T) {
	b := make([]byte, 4+2*24+8) // the buffer is longer than its rows
	binary.LittleEndian.PutUint32(b, 2)
	for i, port := range []uint16{80, 8080} {
		r := b[4+i*24:]
		copy(r[4:], []byte{127, 0, 0, 1})
		binary.BigEndian.PutUint16(r[8:], port)
		binary.LittleEndian.PutUint32(r[20:], uint32(100+i))
	}
	got := parseListenTable(b, false, 8080)
	if len(got) != 1 || got[0] != (listener{netip.MustParseAddrPort("127.0.0.1:8080"), 101}) {
		t.Errorf("%v", got)
	}
	if got := parseListenTable(b[:10], false, 8080); got != nil {
		t.Errorf("cut short: %v", got)
	}
}
