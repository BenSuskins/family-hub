package config_test

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/bensuskins/family-hub/internal/config"
)

func TestLoadReadsTrustedProxies(t *testing.T) {
	t.Setenv("OIDC_ISSUER", "https://auth.example.com")
	t.Setenv("TRUSTED_PROXIES", "192.0.2.10, 198.51.100.0/24")

	loaded, err := config.Load()
	if err != nil {
		t.Fatalf("loading config: %v", err)
	}
	want := []netip.Prefix{netip.MustParsePrefix("192.0.2.10/32"), netip.MustParsePrefix("198.51.100.0/24")}
	if !slices.Equal(loaded.TrustedProxies, want) {
		t.Fatalf("want %v, got %v", want, loaded.TrustedProxies)
	}
}

func TestLoadRejectsInvalidTrustedProxies(t *testing.T) {
	t.Setenv("OIDC_ISSUER", "https://auth.example.com")
	t.Setenv("TRUSTED_PROXIES", "traefik")

	if _, err := config.Load(); err == nil {
		t.Fatal("expected an error for a proxy that is not an address")
	}
}
