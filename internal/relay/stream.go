package relay

import (
	"bytes"
	"encoding/binary"
	"io"
	"time"
)

// Forward the first TLS record intact, changing only the timing of TCP writes.
// TCP is a stream. The network can still combine the two writes into one segment.
func firstFlight(dst io.Writer, src io.Reader, host string, gap time.Duration) (bool, error) {
	var header [5]byte
	if _, err := io.ReadFull(src, header[:]); err != nil {
		return false, err
	}
	n := int(binary.BigEndian.Uint16(header[3:]))
	if header[0] != 22 || header[1] != 3 || n < 4 || n > 16384 {
		_, err := dst.Write(header[:])
		return false, err
	}
	data := make([]byte, n+len(header))
	copy(data, header[:])
	if _, err := io.ReadFull(src, data[5:]); err != nil {
		return false, err
	}
	if data[5] != 1 {
		_, err := dst.Write(data)
		return false, err
	}
	cut := 2
	if offset := bytes.Index(data[9:], []byte(host)); offset >= 0 {
		cut = 9 + offset + len(host)/2
	}
	if _, err := dst.Write(data[:cut]); err != nil {
		return false, err
	}
	time.Sleep(gap)
	_, err := dst.Write(data[cut:])
	return err == nil, err
}
