package collab

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// SignatureSettings speichert die mandantenweiten Vorgaben für elektronische Signaturen
// (unabhängig von DocuSeal, direkt für native Manduo-Signaturen und verbundene Anbieter).
type SignatureSettings struct {
	DefaultLevel               string     `json:"defaultLevel"`
	PreferredProvider          string     `json:"preferredProvider"`
	RetentionYears             int        `json:"retentionYears"`
	DefaultMessage             string     `json:"defaultMessage"`
	RequireIdentityCheckForAES bool       `json:"requireIdentityCheckForAes"`
	UpdatedAt                  *time.Time `json:"updatedAt"`
}

// SignatureSettingsInput aktualisiert die mandantenweiten Signatur-Einstellungen.
type SignatureSettingsInput struct {
	DefaultLevel               string `json:"defaultLevel"`
	PreferredProvider          string `json:"preferredProvider"`
	RetentionYears             int    `json:"retentionYears"`
	DefaultMessage             string `json:"defaultMessage"`
	RequireIdentityCheckForAES bool   `json:"requireIdentityCheckForAes"`
}

func defaultSignatureSettings() SignatureSettings {
	return SignatureSettings{
		DefaultLevel:               string(SignatureLevelSES),
		PreferredProvider:          "manduo",
		RetentionYears:             8,
		DefaultMessage:             "Bitte prüfen und elektronisch unterzeichnen.",
		RequireIdentityCheckForAES: false,
	}
}

// GetSignatureSettings liest die mandantenweiten Signatur-Vorgaben (oder sichere Standardwerte).
func GetSignatureSettings(ctx context.Context, tx pgx.Tx, a database.Actor) (SignatureSettings, error) {
	out := defaultSignatureSettings()
	var updatedAt time.Time
	err := tx.QueryRow(ctx, `
SELECT default_level, preferred_provider, retention_years, default_message, require_identity_check_for_aes, updated_at
FROM signature_settings
WHERE tenant_id = $1`, a.TenantID).
		Scan(&out.DefaultLevel, &out.PreferredProvider, &out.RetentionYears, &out.DefaultMessage, &out.RequireIdentityCheckForAES, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return SignatureSettings{}, err
	}
	out.UpdatedAt = &updatedAt
	return out, nil
}

// UpdateSignatureSettings speichert die mandantenweiten Signatur-Vorgaben.
func UpdateSignatureSettings(ctx context.Context, tx pgx.Tx, a database.Actor, in SignatureSettingsInput) (SignatureSettings, error) {
	v := customers.ValidationError{}
	level := strings.ToLower(strings.TrimSpace(in.DefaultLevel))
	if level == "" {
		level = string(SignatureLevelSES)
	}
	if !ValidSignatureLevel(level) {
		v["defaultLevel"] = "Erlaubt sind ses, aes oder qes."
	}
	provider := strings.ToLower(strings.TrimSpace(in.PreferredProvider))
	if provider == "" {
		provider = "manduo"
	}
	if provider != "manduo" && provider != "docuseal" {
		v["preferredProvider"] = "Erlaubt sind manduo oder docuseal."
	}
	if in.RetentionYears != 0 && in.RetentionYears != 6 && in.RetentionYears != 8 && in.RetentionYears != 10 {
		v["retentionYears"] = "Erlaubt sind 0, 6, 8 oder 10 Jahre."
	}
	msg := strings.TrimSpace(in.DefaultMessage)
	if utf8.RuneCountInString(msg) > 2000 {
		v["defaultMessage"] = "Standardtext zu lang (max. 2000 Zeichen)."
	}
	if len(v) > 0 {
		return SignatureSettings{}, v
	}

	var (
		out       SignatureSettings
		updatedAt time.Time
	)
	err := tx.QueryRow(ctx, `
INSERT INTO signature_settings (
  tenant_id, default_level, preferred_provider, retention_years, default_message, require_identity_check_for_aes, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, now())
ON CONFLICT (tenant_id) DO UPDATE
SET default_level = EXCLUDED.default_level,
    preferred_provider = EXCLUDED.preferred_provider,
    retention_years = EXCLUDED.retention_years,
    default_message = EXCLUDED.default_message,
    require_identity_check_for_aes = EXCLUDED.require_identity_check_for_aes,
    updated_at = now()
RETURNING default_level, preferred_provider, retention_years, default_message, require_identity_check_for_aes, updated_at`,
		a.TenantID, level, provider, in.RetentionYears, msg, in.RequireIdentityCheckForAES).
		Scan(&out.DefaultLevel, &out.PreferredProvider, &out.RetentionYears, &out.DefaultMessage, &out.RequireIdentityCheckForAES, &updatedAt)
	if err != nil {
		return SignatureSettings{}, err
	}
	out.UpdatedAt = &updatedAt
	if err := database.Audit(ctx, tx, a, "signature_settings.updated", "tenant", a.TenantID); err != nil {
		return SignatureSettings{}, err
	}
	return out, nil
}
