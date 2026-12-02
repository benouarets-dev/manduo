// Package config liest die Konfiguration aus der Umgebung.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
)

type Config struct {
	Listen      string
	DatabaseURL string
	SecretKey   string
	Auth        string
	OpngwJWKS   string
	OpngwCAFile string
	OpngwPool   string
	OIDCIssuer  string
	// ClamAV ist die Adresse von clamd; leer ohne Virenscan.
	ClamAV string
}

func Load() (Config, error) {
	c := Config{Listen: os.Getenv("MANDUO_LISTEN"), DatabaseURL: os.Getenv("MANDUO_DATABASE_URL"), SecretKey: os.Getenv("MANDUO_SECRET_KEY"), ClamAV: os.Getenv("MANDUO_CLAMAV")}
	c.Auth = os.Getenv("MANDUO_AUTH")
	if c.Listen == "" {
		c.Listen = "127.0.0.1:8089"
	}
	if c.DatabaseURL == "" {
		return c, errors.New("MANDUO_DATABASE_URL is required")
	}
	dev := os.Getenv("MANDUO_ENV") == "development"
	host, _, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return c, fmt.Errorf("MANDUO_LISTEN: %w", err)
	}
	switch c.Auth {
	case "dev":
		if !devAuthAvailable {
			return c, errors.New("development authentication is not available in this build")
		}
		if ip := net.ParseIP(host); !dev || ip == nil || !ip.IsLoopback() {
			return c, errors.New("MANDUO_AUTH=dev requires MANDUO_ENV=development and a loopback address")
		}
	case "opngw":
		c.OpngwJWKS = os.Getenv("MANDUO_OPNGW_JWKS_URL")
		c.OpngwCAFile = os.Getenv("MANDUO_OPNGW_CA_FILE")
		c.OpngwPool = os.Getenv("MANDUO_OPNGW_POOL_ID")
		c.OIDCIssuer = os.Getenv("OIDC_ISSUER")
		if c.OpngwPool == "" || !trustedURL(c.OpngwJWKS, dev) || !trustedURL(c.OIDCIssuer, dev) {
			return c, errors.New("MANDUO_AUTH=opngw requires OIDC_ISSUER, MANDUO_OPNGW_POOL_ID and MANDUO_OPNGW_JWKS_URL (HTTPS or local development)")
		}
	default:
		return c, errors.New("MANDUO_AUTH must be opngw or dev")
	}
	return c, nil
}

func trustedURL(raw string, dev bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	host := u.Hostname()
	return u.Scheme == "https" || (dev && u.Scheme == "http" && (host == "localhost" || net.ParseIP(host).IsLoopback()))
}
