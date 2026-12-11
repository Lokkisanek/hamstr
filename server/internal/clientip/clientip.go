// Package clientip finds the real address of whoever sent a request, also
// when Hamstr runs behind a reverse proxy, Cloudflare or a tunnel.
//
// Forwarding headers can be forged by anyone, so they are only read when the
// request comes directly from a trusted proxy. X-Forwarded-For is then read
// from the right: the first address that is not a trusted proxy is the
// client. That address was added by our own proxy chain, so a client can't
// choose it.
package clientip

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Default is used when HAMSTR_TRUSTED_PROXIES is empty: a reverse proxy or
// tunnel on the same machine or home network is trusted.
const Default = "private"

var namedRanges = map[string][]string{
	// Loopback, private IPv4 (RFC 1918), CGNAT/Tailscale, link-local and
	// unique local IPv6. Covers Docker networks and home LANs.
	"private": {
		"127.0.0.0/8", "::1/128",
		"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
		"100.64.0.0/10", "169.254.0.0/16",
		"fc00::/7", "fe80::/10",
	},
	// https://www.cloudflare.com/ips/ (checked 2026-12-11). For Cloudflare
	// proxying straight to a forwarded port, without a tunnel.
	"cloudflare": {
		"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
		"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
		"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
		"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
		"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
		"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
	},
}

// Resolver decides which address a request came from.
type Resolver struct {
	trusted []netip.Prefix
}

// Parse reads a comma-separated list of trusted proxies. Each item is
// "private", "cloudflare", "none", an IP address or a CIDR range.
// An empty spec means Default.
func Parse(spec string) (*Resolver, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		spec = Default
	}
	r := &Resolver{}
	for item := range strings.SplitSeq(spec, ",") {
		item = strings.ToLower(strings.TrimSpace(item))
		switch {
		case item == "":
			continue
		case item == "none":
			continue
		case namedRanges[item] != nil:
			for _, c := range namedRanges[item] {
				r.trusted = append(r.trusted, netip.MustParsePrefix(c))
			}
		case strings.Contains(item, "/"):
			p, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, fmt.Errorf("trusted proxy %q is not a valid range: %w", item, err)
			}
			r.trusted = append(r.trusted, p.Masked())
		default:
			a, err := netip.ParseAddr(item)
			if err != nil {
				return nil, fmt.Errorf("trusted proxy %q is not an IP address, a range, \"private\", \"cloudflare\" or \"none\"", item)
			}
			r.trusted = append(r.trusted, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		}
	}
	return r, nil
}

func (r *Resolver) isTrusted(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range r.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func peer(req *http.Request) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		host = req.RemoteAddr
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return a.Unmap(), true
}

// FromTrustedProxy reports whether the request came straight from a
// trusted proxy, so its forwarding headers may be believed.
func (r *Resolver) FromTrustedProxy(req *http.Request) bool {
	a, ok := peer(req)
	return ok && r.isTrusted(a)
}

// ClientIP returns the address of the client that sent the request.
func (r *Resolver) ClientIP(req *http.Request) string {
	direct, ok := peer(req)
	if !ok {
		return req.RemoteAddr
	}
	if !r.isTrusted(direct) {
		return direct.String()
	}

	// Walk X-Forwarded-For from the right, skipping our own proxies.
	var hops []string
	for _, v := range req.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(v, ",")...)
	}
	last := direct
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			// Garbage in the chain: stop at the last address we could verify.
			return last.String()
		}
		a = a.Unmap()
		if !r.isTrusted(a) {
			return a.String()
		}
		last = a
	}
	if len(hops) > 0 {
		return last.String() // every hop is a trusted proxy (e.g. a LAN client)
	}

	// Some proxies only send one of these.
	for _, h := range []string{"CF-Connecting-IP", "X-Real-IP"} {
		if a, err := netip.ParseAddr(strings.TrimSpace(req.Header.Get(h))); err == nil {
			return a.Unmap().String()
		}
	}
	return direct.String()
}
