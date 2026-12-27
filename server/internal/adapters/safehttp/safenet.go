// Package safehttp guards requests to addresses outside the household network.
package safehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bensuskins/family-hub/internal/cleanup"
)

func ValidateExternalURL(ctx context.Context, rawURL string) error {
	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("disallowed scheme: %s", parsed.Scheme)
	}

	hostname := parsed.Hostname()
	if hostname == "" {
		return fmt.Errorf("missing hostname")
	}

	if isBlockedHost(hostname) {
		return fmt.Errorf("disallowed host: %s", hostname)
	}

	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, hostname)
	if err != nil {
		return fmt.Errorf("resolving host: %w", err)
	}

	for _, address := range addresses {
		if isPrivateIP(address.IP) {
			return fmt.Errorf("disallowed IP address: %s resolves to %s", hostname, address.IP)
		}
	}

	return nil
}

func isBlockedHost(hostname string) bool {
	lower := strings.ToLower(hostname)
	blocked := []string{
		"localhost",
		"metadata.google.internal",
		"169.254.169.254",
	}
	for _, blocked := range blocked {
		if lower == blocked {
			return true
		}
	}
	return false
}

// isPrivateIP reports whether an address can reach this host or its networks.
func isPrivateIP(address net.IP) bool {
	if address.IsUnspecified() || address.IsMulticast() {
		return true
	}
	privateRanges := []struct {
		network *net.IPNet
	}{
		{parseCIDR("0.0.0.0/8")},
		{parseCIDR("10.0.0.0/8")},
		{parseCIDR("100.64.0.0/10")}, // carrier-grade NAT, which Tailscale uses
		{parseCIDR("172.16.0.0/12")},
		{parseCIDR("192.168.0.0/16")},
		{parseCIDR("127.0.0.0/8")},
		{parseCIDR("169.254.0.0/16")},
		{parseCIDR("198.18.0.0/15")},
		{parseCIDR("240.0.0.0/4")},
		{parseCIDR("::1/128")},
		{parseCIDR("64:ff9b::/96")}, // NAT64, which can carry a private IPv4 address
		{parseCIDR("64:ff9b:1::/48")},
		{parseCIDR("fc00::/7")},
		{parseCIDR("fe80::/10")},
	}

	for _, r := range privateRanges {
		if r.network.Contains(address) {
			return true
		}
	}
	return false
}

func parseCIDR(cidr string) *net.IPNet {
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		panic(err)
	}
	return network
}

const maxProviderResponseBytes = 2 << 20

// Drain lets the connection be reused. A failure only costs that reuse.
func Drain(body io.Reader) {
	if _, err := io.Copy(io.Discard, io.LimitReader(body, 4096)); err != nil {
		slog.Debug("draining response body", "error", err)
	}
}

// NewClient returns a client that refuses private addresses, including after a redirect.
func NewClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}

	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("splitting host:port: %w", err)
			}

			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, fmt.Errorf("resolving host: %w", err)
			}

			for _, ip := range ips {
				if isPrivateIP(ip.IP) {
					return nil, fmt.Errorf("blocked connection to private IP: %s resolves to %s", host, ip.IP)
				}
			}

			if len(ips) == 0 {
				return nil, fmt.Errorf("no IP addresses for host: %s", host)
			}

			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("too many redirects")
			}
			if err := ValidateExternalURL(req.Context(), req.URL.String()); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			return nil
		},
	}
}

// DecodeJSON sends request and reads a JSON reply into target. Its errors never include the address, which can hold a key.
func DecodeJSON(client *http.Client, request *http.Request, target any) error {
	response, err := client.Do(request)
	if err != nil {
		return errors.New("provider request failed")
	}
	defer cleanup.Close(response.Body)
	if response.StatusCode != http.StatusOK {
		return errors.New("provider unavailable")
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxProviderResponseBytes)).Decode(target); err != nil {
		return errors.New("invalid provider response")
	}
	return nil
}
