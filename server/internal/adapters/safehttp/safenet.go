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
	"time"

	"code.dny.dev/ssrf"
	"github.com/bensuskins/family-hub/internal/cleanup"
)

// guard refuses private, reserved and multicast addresses. Calendars and recipes can use any port.
var guard = ssrf.New(ssrf.WithAnyPort())

// ValidateExternalURL gives early feedback. NewClient checks again when it connects,
// because a name can resolve to a different address by then.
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

	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, hostname)
	if err != nil {
		return fmt.Errorf("resolving host: %w", err)
	}

	for _, address := range addresses {
		if err := checkAddress(address.IP); err != nil {
			return fmt.Errorf("%s resolves to %s: %w", hostname, address.IP, err)
		}
	}

	return nil
}

func checkAddress(address net.IP) error {
	network := "tcp6"
	if address.To4() != nil {
		network = "tcp4"
	}
	return guard.Safe(network, net.JoinHostPort(address.String(), "443"), nil)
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
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: guard.Safe}

	return &http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{DialContext: dialer.DialContext},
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
