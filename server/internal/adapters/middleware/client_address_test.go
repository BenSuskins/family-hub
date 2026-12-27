package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/middleware"
)

func TestClientAddress(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("192.0.2.10/32"), netip.MustParsePrefix("198.51.100.0/24")}
	for _, test := range []struct {
		name, peer string
		forwarded  []string
		want       string
	}{
		{"trusted proxy reports the client", "192.0.2.10:4000", []string{"203.0.113.7"}, "203.0.113.7:4000"},
		{"forged entries before the client are ignored", "192.0.2.10:4000", []string{"10.0.0.1, 203.0.113.7"}, "203.0.113.7:4000"},
		{"a chain of trusted proxies is skipped", "192.0.2.10:4000", []string{"203.0.113.7", "198.51.100.4"}, "203.0.113.7:4000"},
		{"IPv6 client", "192.0.2.10:4000", []string{"2001:db8::1"}, "[2001:db8::1]:4000"},
		{"untrusted peer keeps its own address", "203.0.113.9:4000", []string{"203.0.113.7"}, "203.0.113.9:4000"},
		{"missing header keeps the peer", "192.0.2.10:4000", nil, "192.0.2.10:4000"},
		{"malformed header keeps the peer", "192.0.2.10:4000", []string{"nonsense"}, "192.0.2.10:4000"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var got string
			handler := middleware.ClientAddress(proxies)(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) { got = request.RemoteAddr }))
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.RemoteAddr = test.peer
			request.Header["X-Forwarded-For"] = test.forwarded
			handler.ServeHTTP(httptest.NewRecorder(), request)
			if got != test.want {
				t.Fatalf("want %q, got %q", test.want, got)
			}
		})
	}
}
