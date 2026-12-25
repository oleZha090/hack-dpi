package relay

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type dialFunc func(context.Context, string, string) (net.Conn, error)

type Server struct {
	listener    net.Listener
	httpServer  *http.Server
	peer        netip.Addr
	gap         time.Duration
	dial        dialFunc
	slots       chan struct{}
	mu          sync.Mutex
	closed      bool
	tunnels     map[net.Conn]net.Conn
	Splits      atomic.Uint64
	Connections atomic.Uint64
	Failures    atomic.Uint64
}

func Start(bind netip.AddrPort, peer netip.Addr, gap time.Duration) (*Server, error) {
	dialer := &net.Dialer{Timeout: 12 * time.Second, ControlContext: publicOnly}
	return start(bind, peer, gap, dialer.DialContext)
}

func start(bind netip.AddrPort, peer netip.Addr, gap time.Duration, dial dialFunc) (*Server, error) {
	ip := bind.Addr()
	if !ip.Is4() || !peer.Is4() || !(ip.IsLoopback() && peer.IsLoopback() || ip.IsPrivate() && peer.IsPrivate()) {
		return nil, fmt.Errorf("expected matching loopback or private IPv4 addresses")
	}
	if gap < 0 || gap > 100*time.Millisecond {
		return nil, fmt.Errorf("invalid delay")
	}
	l, err := net.Listen("tcp4", bind.String())
	if err != nil {
		return nil, err
	}
	s := &Server{listener: l, peer: peer, gap: gap, dial: dial,
		slots: make(chan struct{}, 128), tunnels: make(map[net.Conn]net.Conn)}
	s.httpServer = &http.Server{Handler: s, ReadHeaderTimeout: 8 * time.Second,
		IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16 << 10}
	go s.httpServer.Serve(l)
	return s, nil
}

func (s *Server) Address() string { return s.listener.Addr().String() }
func (s *Server) Port() int       { return s.listener.Addr().(*net.TCPAddr).Port }

func (s *Server) Close() {
	s.httpServer.Close()
	// Close also covers hijacked sockets, which net/http no longer owns.
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	for client, remote := range s.tunnels {
		client.Close()
		remote.Close()
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	src, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || src.Addr().Unmap() != s.peer {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if r.Method == "GET" && r.RequestURI == "/volna.pac" && s.peer.IsPrivate() {
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, pac(s.Address()))
		return
	}
	host, port, err := net.SplitHostPort(r.RequestURI)
	host = strings.ToLower(host)
	if r.Method != "CONNECT" || err != nil || port != "443" || !allowed(host) || r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		http.Error(w, "Busy", http.StatusServiceUnavailable)
		return
	}
	remote, err := s.dial(r.Context(), "tcp", net.JoinHostPort(host, port))
	if err != nil {
		s.Failures.Add(1)
		http.Error(w, "Unavailable", http.StatusBadGateway)
		return
	}
	defer remote.Close()
	client, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer client.Close()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.tunnels[client] = remote
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.tunnels, client); s.mu.Unlock() }()

	deadline := time.Now().Add(15 * time.Second)
	client.SetDeadline(deadline)
	remote.SetDeadline(deadline)
	if _, err = io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	s.Connections.Add(1)
	if s.gap > 0 {
		split, err := firstFlight(remote, rw.Reader, host, s.gap)
		if err != nil {
			return
		}
		if split {
			s.Splits.Add(1)
		}
	}
	client.SetDeadline(time.Time{})
	remote.SetDeadline(time.Time{})
	// Keep using the buffered reader in case CONNECT and data arrived together.
	go func() {
		_, err := io.Copy(remote, rw.Reader)
		if tcp, ok := remote.(*net.TCPConn); ok && err == nil {
			tcp.CloseWrite()
			tcp.SetReadDeadline(time.Now().Add(30 * time.Second))
		} else {
			remote.Close()
		}
	}()
	io.Copy(client, remote)
}
