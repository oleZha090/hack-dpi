//go:build ios && cgo

package main

import "C"
import (
	"local/volna/internal/relay"
	"net/netip"
	"sync"
	"time"
)

var mu sync.Mutex
var current *relay.Server

//export VolnaStart
func VolnaStart(delay C.int) C.int {
	mu.Lock()
	defer mu.Unlock()
	addr := netip.MustParseAddrPort("127.0.0.1:0")
	next, err := relay.Start(addr, addr.Addr(), time.Duration(delay)*time.Millisecond)
	if err != nil {
		return 0
	}
	if current != nil {
		current.Close()
	}
	current = next
	return C.int(current.Port())
}

//export VolnaStats
func VolnaStats(connected, split, failed *C.longlong) {
	mu.Lock()
	defer mu.Unlock()
	if current != nil {
		*connected = C.longlong(current.Connections.Load())
		*split = C.longlong(current.Splits.Load())
		*failed = C.longlong(current.Failures.Load())
	}
}

//export VolnaStop
func VolnaStop() {
	mu.Lock()
	defer mu.Unlock()
	if current != nil {
		current.Close()
		current = nil
	}
}

func main() {}
