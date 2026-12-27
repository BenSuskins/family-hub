package middleware

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// ClientAddress replaces RemoteAddr with the address that a trusted proxy
// reports, so logs and rate limits see the client. X-Forwarded-For from anyone
// else is ignored, because a client can put any address in it.
func ClientAddress(trustedProxies []netip.Prefix) func(http.Handler) http.Handler {
	trusted := func(address netip.Addr) bool {
		return slices.ContainsFunc(trustedProxies, func(network netip.Prefix) bool {
			return network.Contains(address)
		})
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			peer, err := netip.ParseAddrPort(request.RemoteAddr)
			if err == nil && trusted(peer.Addr().Unmap()) {
				if client, found := forwardedClient(request.Header.Values("X-Forwarded-For"), trusted); found {
					request.RemoteAddr = netip.AddrPortFrom(client, peer.Port()).String()
				}
			}
			next.ServeHTTP(writer, request)
		})
	}
}

// forwardedClient returns the last address that is not a trusted proxy. Each
// proxy adds the address it saw to the end, so earlier entries can be forged.
func forwardedClient(headers []string, trusted func(netip.Addr) bool) (netip.Addr, bool) {
	entries := strings.Split(strings.Join(headers, ","), ",")
	for _, entry := range slices.Backward(entries) {
		address, err := netip.ParseAddr(strings.TrimSpace(entry))
		if err != nil {
			return netip.Addr{}, false
		}
		if address = address.Unmap(); !trusted(address) {
			return address, true
		}
	}
	return netip.Addr{}, false
}
