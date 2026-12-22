package config

import (
	"fmt"
	"net/netip"
	"os"
	"strings"
)

type Config struct {
	APIDocsEnabled    bool
	APNsKeyID         string
	APNsTeamID        string
	APNsTopic         string
	APNsKeyPath       string
	GoogleMapsAPIKey  string
	DatabasePath      string
	OIDCIssuer        string
	OIDCClientID      string
	OIDCUserInfoURL   string
	WebOrigin         string
	HuxleyBaseURL     string
	HuxleyAccessToken string

	LogLevel string
	Port     string

	// TrustedProxies may report the client's address in X-Forwarded-For.
	TrustedProxies []netip.Prefix
}

func Load() (Config, error) {
	config := Config{
		APIDocsEnabled:    os.Getenv("API_DOCS_ENABLED") == "true",
		APNsKeyID:         os.Getenv("APNS_KEY_ID"),
		APNsTeamID:        os.Getenv("APNS_TEAM_ID"),
		APNsTopic:         os.Getenv("APNS_TOPIC"),
		APNsKeyPath:       os.Getenv("APNS_KEY_PATH"),
		GoogleMapsAPIKey:  os.Getenv("GOOGLE_MAPS_API_KEY"),
		DatabasePath:      envOrDefault("DATABASE_PATH", "./data/family-hub.db"),
		OIDCIssuer:        os.Getenv("OIDC_ISSUER"),
		OIDCClientID:      os.Getenv("OIDC_CLIENT_ID"),
		OIDCUserInfoURL:   envOrDefault("OIDC_USERINFO_URL", os.Getenv("OIDC_ISSUER")+"/api/oidc/userinfo"),
		WebOrigin:         os.Getenv("WEB_ORIGIN"),
		HuxleyBaseURL:     envOrDefault("HUXLEY_BASE_URL", "https://huxley2.azurewebsites.net"),
		HuxleyAccessToken: os.Getenv("HUXLEY_ACCESS_TOKEN"),

		LogLevel: envOrDefault("LOG_LEVEL", "info"),
		Port:     envOrDefault("PORT", "8080"),
	}

	trustedProxies, err := parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))
	if err != nil {
		return Config{}, err
	}
	config.TrustedProxies = trustedProxies

	pushValues := []string{config.APNsKeyID, config.APNsTeamID, config.APNsTopic, config.APNsKeyPath}
	pushCount := 0
	for _, value := range pushValues {
		if value != "" {
			pushCount++
		}
	}
	if pushCount != 0 && pushCount != len(pushValues) {
		return Config{}, fmt.Errorf("APNS_KEY_ID, APNS_TEAM_ID, APNS_TOPIC, and APNS_KEY_PATH must be configured together")
	}

	if config.OIDCIssuer == "" {
		return Config{}, fmt.Errorf("OIDC_ISSUER is required")
	}

	return config, nil
}

func parseTrustedProxies(value string) ([]netip.Prefix, error) {
	var proxies []netip.Prefix
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if address, err := netip.ParseAddr(entry); err == nil {
			proxies = append(proxies, netip.PrefixFrom(address, address.BitLen()))
			continue
		}
		network, err := netip.ParsePrefix(entry)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES must list IP addresses or CIDR ranges: %w", err)
		}
		proxies = append(proxies, network)
	}
	return proxies, nil
}

func envOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func (config Config) PushConfigured() bool {
	return config.APNsKeyID != "" && config.APNsTeamID != "" && config.APNsTopic != "" && config.APNsKeyPath != ""
}
