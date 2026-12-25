package relay

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

type chunks [][]byte

func (c *chunks) Write(p []byte) (int, error) {
	*c = append(*c, bytes.Clone(p))
	return len(p), nil
}

func record(host string) []byte {
	data := append([]byte{22, 3, 1, 0, 0, 1, 0, 0, 0}, host...)
	binary.BigEndian.PutUint16(data[3:], uint16(len(data)-5))
	return data
}

func TestFirstFlight(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		want int
	}{
		{"host", record("www.youtube.com"), 16},
		{"other", record("other"), 2},
		{"unknown", []byte("hello"), 5},
		{"large", []byte{22, 3, 1, 255, 255}, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader := bytes.NewReader(append(bytes.Clone(tc.data), 7))
			var out chunks
			split, err := firstFlight(&out, iotest.OneByteReader(reader), "www.youtube.com", 0)
			if err != nil || len(out) == 0 || len(out[0]) != tc.want || split != (len(out) == 2) ||
				!bytes.Equal(bytes.Join(out, nil), tc.data) || reader.Len() != 1 {
				t.Fatalf("chunks %v error %v", out, err)
			}
		})
	}
	if _, err := firstFlight(io.Discard, bytes.NewReader(record("test")[:6]), "test", 0); err == nil {
		t.Fatal("truncated record accepted")
	}
}

func TestRestrictions(t *testing.T) {
	for _, host := range []string{"www.youtube.com", "web.telegram.org", "instagram.com", "i.cdninstagram.com", "rr1.googlevideo.com"} {
		if !allowed(host) {
			t.Error(host)
		}
	}
	for _, host := range []string{"127.0.0.1", "badinstagram.com", "a..instagram.com", "instagram.com.local", "@.telegram.org", "x/y.telegram.org", "youtube.com."} {
		if allowed(host) {
			t.Error(host)
		}
	}
	for _, addr := range []string{"127.0.0.1:443", "10.0.0.2:443", "169.254.169.254:443", "[::1]:443", "[::ffff:192.168.1.1]:443", "100.64.1.2:443"} {
		if publicOnly(context.Background(), "tcp", addr, nil) == nil {
			t.Error(addr)
		}
	}
	if publicOnly(context.Background(), "tcp", "8.8.8.8:443", nil) != nil {
		t.Error("public address refused")
	}
	any := netip.MustParseAddrPort("0.0.0.0:0")
	if s, err := Start(any, any.Addr(), 0); err == nil {
		s.Close()
		t.Fatal("wildcard accepted")
	}
}

func local(t *testing.T, dest string, gap time.Duration) *Server {
	t.Helper()
	loop := netip.MustParseAddrPort("127.0.0.1:0")
	s, err := start(loop, loop.Addr(), gap, func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "www.youtube.com:443" {
			return nil, fmt.Errorf("unexpected destination")
		}
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, dest)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestTLSRoundTrip(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(w, r.Body)
	}))
	defer upstream.Close()
	for _, gap := range []time.Duration{0, time.Millisecond} {
		t.Run(gap.String(), func(t *testing.T) {
			s := local(t, upstream.Listener.Addr().String(), gap)
			proxy, _ := url.Parse("http://" + s.Address())
			tr := upstream.Client().Transport.(*http.Transport).Clone()
			tr.Proxy = http.ProxyURL(proxy)
			tr.TLSClientConfig.ServerName = "example.com" // httptest's local certificate
			defer tr.CloseIdleConnections()
			client := http.Client{Transport: tr, Timeout: 5 * time.Second}
			body := strings.Repeat("123abc", 64000)
			res, err := client.Post("https://www.youtube.com/test", "text/plain", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			got, err := io.ReadAll(res.Body)
			if err != nil || string(got) != body {
				t.Errorf("round trip failed %v", err)
			}
			if s.Connections.Load() != 1 || (s.Splits.Load() == 1) != (gap != 0) || s.Failures.Load() != 0 {
				t.Fatal("bad counters")
			}
		})
	}
}

func TestPipelinedConnect(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		conn, err := l.Accept()
		if err == nil {
			defer conn.Close()
			io.Copy(conn, conn)
		}
	}()
	s := local(t, l.Addr().String(), time.Millisecond)
	c, err := net.DialTimeout("tcp", s.Address(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	b := append(record("www.youtube.com"), []byte("next")...)
	_, err = c.Write(append([]byte("CONNECT www.youtube.com:443 HTTP/1.1\r\nHost: www.youtube.com:443\r\n\r\n"), b...))
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(c)
	status, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(status, "200") {
		t.Fatal(status, err)
	}
	reader.ReadString('\n')
	got := make([]byte, len(b))
	if _, err = io.ReadFull(reader, got); err != nil || !bytes.Equal(got, b) {
		t.Fatal(got, err)
	}
	s.Close()
	if _, err = reader.ReadByte(); err == nil {
		t.Fatal("tunnel still open")
	}
}

func TestAccess(t *testing.T) {
	s := local(t, "invalid", 0)
	for _, dst := range []string{"www.youtube.com:80", "evil.com:443", "localhost:443", "www.youtube.com:443"} {
		req := httptest.NewRequest("CONNECT", dst, nil)
		req.RemoteAddr = "127.0.0.1:8080"
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if dst == "www.youtube.com:443" {
			if w.Code != 502 || s.Failures.Load() != 1 {
				t.Error("failure not reported")
			}
		} else if w.Code != 403 {
			t.Error(dst)
		}
	}
	private := &Server{listener: s.listener, peer: netip.MustParseAddr("192.168.1.5")}
	for _, tc := range []struct {
		server *Server
		src    string
		code   int
	}{
		{s, "127.0.0.1:3000", 403}, {private, "192.168.1.6:3000", 403}, {private, "192.168.1.5:3000", 200},
	} {
		req := httptest.NewRequest("GET", "/volna.pac", nil)
		req.RemoteAddr = tc.src
		w := httptest.NewRecorder()
		tc.server.ServeHTTP(w, req)
		if w.Code != tc.code || (tc.code == 200 && !strings.Contains(w.Body.String(), "PROXY "+s.Address())) {
			t.Error(w.Code, w.Body.String())
		}
	}
}
