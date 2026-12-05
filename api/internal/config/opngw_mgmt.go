package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/google/uuid"
)

// OpngwManagement beschreibt die optionale Verbindung zur opngw Management-API,
// um Manduo-Mandanten automatisch als Organization im opngw-Nutzerverzeichnis anzulegen.
type OpngwManagement struct {
	ControlURL string
	TenantID   uuid.UUID
	RealmID    uuid.UUID
	Token      string
	OIDCIssuer string
	CAFile     string
}

// LoadOpngwManagement liest die opngw Management-API-Konfiguration.
// Ist keiner der Management-Parameter gesetzt, wird (nil, nil) zurückgegeben. Die ID des
// Nutzerverzeichnisses zählt dabei nicht: opngw setzt sie immer (${auth-directory-id}).
func LoadOpngwManagement() (*OpngwManagement, error) {
	controlURL := strings.TrimRight(Env("MANDUO_OPNGW_CONTROL_URL"), "/")
	tenantRaw := Env("MANDUO_OPNGW_TENANT_ID")
	realmRaw := Env("MANDUO_OPNGW_REALM_ID")
	token := Env("MANDUO_OPNGW_MANAGEMENT_TOKEN")
	if controlURL == "" && tenantRaw == "" && token == "" {
		return nil, nil
	}
	dev := os.Getenv("MANDUO_ENV") == "development"
	if !trustedURL(controlURL, dev) {
		return nil, errors.New("MANDUO_OPNGW_CONTROL_URL must be HTTPS (or localhost in development)")
	}
	tenantID, err := uuid.Parse(tenantRaw)
	if err != nil || tenantID == uuid.Nil {
		return nil, fmt.Errorf("MANDUO_OPNGW_TENANT_ID must be a nonzero UUID")
	}
	realmID, err := uuid.Parse(realmRaw)
	if err != nil || realmID == uuid.Nil {
		return nil, fmt.Errorf("MANDUO_OPNGW_REALM_ID must be a nonzero UUID")
	}
	if token == "" {
		return nil, errors.New("MANDUO_OPNGW_MANAGEMENT_TOKEN is required when opngw management is configured")
	}
	issuer := strings.TrimSpace(os.Getenv("OIDC_ISSUER"))
	if !trustedURL(issuer, dev) {
		return nil, errors.New("OIDC_ISSUER must be HTTPS (or localhost in development) when opngw management is configured")
	}
	caFile := strings.TrimSpace(os.Getenv("MANDUO_OPNGW_CONTROL_CA_FILE"))
	if caFile == "" {
		caFile = strings.TrimSpace(os.Getenv("MANDUO_OPNGW_CA_FILE"))
	}
	return &OpngwManagement{
		ControlURL: controlURL,
		TenantID:   tenantID,
		RealmID:    realmID,
		Token:      token,
		OIDCIssuer: issuer,
		CAFile:     caFile,
	}, nil
}

// Env liest eine Einstellung. "-" gilt wie nicht gesetzt: opngw fragt Secrets ohne Wert vor dem
// Deployment ab, für ungenutzte Integrationen trägt man dort "-" ein.
func Env(name string) string {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "-" {
		return ""
	}
	return v
}
