package auth

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// TrustedProxies are the reverse proxies whose X-Forwarded-For header lifed
// believes (lifed.toml trusted_proxies). Behind a proxy every request comes
// from the proxy's address; without the client's own address the limiter of
// failed logins would count all clients as one, and one client failing
// would lock out the others. The header is believed only from these
// addresses: anyone else could write any address into it.
type TrustedProxies []netip.Prefix

// ParseTrustedProxies reads addresses ("192.168.1.55", "::1") and networks
// ("10.0.0.0/8").
func ParseTrustedProxies(list []string) (TrustedProxies, error) {
	var out TrustedProxies
	for _, s := range list {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if strings.Contains(s, "/") {
			p, err := netip.ParsePrefix(s)
			if err != nil {
				return nil, fmt.Errorf("%q: not an address or a network", s)
			}
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(s)
		if err != nil {
			return nil, fmt.Errorf("%q: not an address or a network", s)
		}
		a = a.Unmap()
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

func (p TrustedProxies) trusts(a netip.Addr) bool {
	a = a.Unmap()
	for _, n := range p {
		if n.Contains(a) {
			return true
		}
	}
	return false
}

// parseHost reads an address with or without a port.
func parseHost(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(s)
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap(), true
	}
	a, err := netip.ParseAddr(strings.Trim(s, "[]"))
	return a.Unmap(), err == nil
}

// ClientAddr is the address of the client behind remoteAddr (host:port, as
// in http.Request.RemoteAddr). When remoteAddr is a trusted proxy, it walks
// the X-Forwarded-For entries from the right (the proxy nearest lifed
// appends last) past the trusted ones and returns the first other address.
// An entry that is not an address stops the walk at the hop that wrote it.
// Otherwise it is remoteAddr's host.
func (p TrustedProxies) ClientAddr(remoteAddr string, forwardedFor []string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	hop, ok := parseHost(host)
	if !ok || !p.trusts(hop) {
		return host
	}
	var entries []string
	for _, h := range forwardedFor {
		entries = append(entries, strings.Split(h, ",")...)
	}
	for i := len(entries) - 1; i >= 0; i-- {
		a, ok := parseHost(entries[i])
		if !ok {
			break
		}
		hop = a
		if !p.trusts(a) {
			break
		}
	}
	return hop.String()
}

// Wrap sets each request's RemoteAddr to the client's address (ClientAddr),
// so the handlers, their limiter and their request log see the client
// rather than the proxy. With no trusted proxies it returns h unchanged.
func (p TrustedProxies) Wrap(h http.Handler) http.Handler {
	if len(p) == 0 {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fwd := r.Header.Values("X-Forwarded-For"); len(fwd) > 0 {
			client := p.ClientAddr(r.RemoteAddr, fwd)
			if host, _, _ := net.SplitHostPort(r.RemoteAddr); client != host {
				r2 := r.Clone(r.Context())
				r2.RemoteAddr = net.JoinHostPort(client, "0")
				r = r2
			}
		}
		h.ServeHTTP(w, r)
	})
}
