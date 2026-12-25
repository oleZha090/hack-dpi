package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"syscall"
)

var domains = []string{
	"telegram.org", "telegram-cdn.org", "t.me", "telegra.ph", "telegram.me", "telesco.pe",
	"youtube.com", "youtube-nocookie.com", "youtu.be", "ytimg.com", "googlevideo.com",
	"ggpht.com", "googleusercontent.com", "gstatic.com", "googleapis.com", "google.com",
	"instagram.com", "cdninstagram.com", "fbcdn.net", "facebook.com", "fbsbx.com",
}

func allowed(host string) bool {
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	for _, domain := range domains {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

// Dialer calls ControlContext with the actual numeric destination after DNS.
func publicOnly(_ context.Context, _, address string, _ syscall.RawConn) error {
	dst, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := dst.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
		return fmt.Errorf("local destination denied")
	}
	return nil
}

func pac(endpoint string) string {
	names, _ := json.Marshal(domains)
	return fmt.Sprintf(`function FindProxyForURL(url, host) {
  if (!/^https:|^wss:/i.test(url)) return "DIRECT";
  host = host.toLowerCase();
  var names = %s;
  for (var i = 0; i < names.length; i++) {
    if (host === names[i] || dnsDomainIs(host, "." + names[i])) return "PROXY %s";
  }
  return "DIRECT";
}
`, names, endpoint)
}
