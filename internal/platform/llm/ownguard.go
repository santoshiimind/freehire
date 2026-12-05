package llm

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrNonPublicAddress is what a call to an account's own endpoint answers when the address it
// resolved to is not on the public internet. The endpoint is typed by a person, so without
// this the server could be pointed at its own database, the cloud metadata service or a
// neighbouring container.
var ErrNonPublicAddress = errors.New("llm: endpoint resolves to a non-public address")

// IsPublicIP reports whether ip is an address a user-supplied endpoint may reach.
func IsPublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsValid() &&
		!ip.IsLoopback() &&
		!ip.IsPrivate() &&
		!ip.IsLinkLocalUnicast() &&
		!ip.IsLinkLocalMulticast() &&
		!ip.IsMulticast() &&
		!ip.IsUnspecified() &&
		// 100.64.0.0/10 (carrier-grade NAT) is neither private nor global.
		!netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

// ownTransport dials only public addresses. The check runs in the dialer's Control hook, on
// the address actually being connected to, so a hostname that resolves to a public address
// when it is saved and to a private one when it is called (DNS rebinding) is still refused.
// No proxy is used for the same reason.
func ownTransport() http.RoundTripper {
	d := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || !IsPublicIP(ip) {
				return fmt.Errorf("%w: %s", ErrNonPublicAddress, host)
			}
			return nil
		},
	}
	return &http.Transport{
		DialContext:           d.DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 0, // the client's own per-call timeout bounds it
		MaxIdleConns:          10,
		IdleConnTimeout:       60 * time.Second,
	}
}
