package collab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// ErrSigningOrder: Bei beibehaltener Reihenfolge unterschreiben erst die vorherigen Parteien.
var ErrSigningOrder = errors.New("previous signers have not signed yet")

// PreferredRecipient ist der vorgemerkte Empfänger einer Partei.
type PreferredRecipient struct {
	Role  string `json:"role"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// SigningPreferences sind die Voreinstellungen zum Versand eines Dokuments zur Unterschrift.
type SigningPreferences struct {
	Recipients []PreferredRecipient `json:"recipients"`
	// Ordered lässt die Parteien in der Reihenfolge der Empfänger unterschreiben.
	Ordered bool `json:"ordered"`
	// CompletionMessage sehen Unterzeichnende nach der Unterschrift.
	CompletionMessage string `json:"completionMessage"`
	// RedirectURL öffnet sich nach der Unterschrift über den persönlichen Link.
	RedirectURL string `json:"redirectUrl"`
}

// GetSigningPreferences liest die Voreinstellungen eines Dokuments (nur Verwaltung).
func GetSigningPreferences(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (SigningPreferences, error) {
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT signing_preferences FROM documents WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return SigningPreferences{}, customers.ErrNotFound
	}
	if err != nil {
		return SigningPreferences{}, err
	}
	var out SigningPreferences
	_ = json.Unmarshal(raw, &out)
	if out.Recipients == nil {
		out.Recipients = []PreferredRecipient{}
	}
	return out, nil
}

// UpdateSigningPreferences prüft und speichert die Voreinstellungen eines Dokuments.
func UpdateSigningPreferences(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in SigningPreferences) (SigningPreferences, error) {
	v := customers.ValidationError{}
	if len(in.Recipients) > 10 {
		v["recipients"] = "Höchstens 10 Empfänger."
	}
	recipients := make([]PreferredRecipient, 0, len(in.Recipients))
	for i, r := range in.Recipients {
		r.Role = strings.TrimSpace(r.Role)
		r.Name = strings.TrimSpace(r.Name)
		r.Email = strings.ToLower(strings.TrimSpace(r.Email))
		if r.Role == "" || utf8.RuneCountInString(r.Role) > 60 {
			v[fmt.Sprintf("recipients.%d.role", i)] = "Partei erforderlich (max. 60 Zeichen)."
		}
		if utf8.RuneCountInString(r.Name) > 150 {
			v[fmt.Sprintf("recipients.%d.name", i)] = "Name zu lang."
		}
		if r.Email != "" {
			if addr, err := mail.ParseAddress(r.Email); err != nil || addr.Address != r.Email || len(r.Email) > 254 {
				v[fmt.Sprintf("recipients.%d.email", i)] = "Gültige E-Mail-Adresse erforderlich."
			}
		}
		recipients = append(recipients, r)
	}
	in.Recipients = recipients
	in.CompletionMessage = strings.TrimSpace(in.CompletionMessage)
	if utf8.RuneCountInString(in.CompletionMessage) > 1000 {
		v["completionMessage"] = "Höchstens 1000 Zeichen."
	}
	in.RedirectURL = strings.TrimSpace(in.RedirectURL)
	if in.RedirectURL != "" {
		u, err := url.Parse(in.RedirectURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(in.RedirectURL) > 500 {
			v["redirectUrl"] = "Bitte eine vollständige Adresse mit https:// angeben."
		}
	}
	if len(v) > 0 {
		return SigningPreferences{}, v
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return SigningPreferences{}, err
	}
	tag, err := tx.Exec(ctx, `UPDATE documents SET signing_preferences = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, raw)
	if err != nil {
		return SigningPreferences{}, err
	}
	if tag.RowsAffected() == 0 {
		return SigningPreferences{}, customers.ErrNotFound
	}
	if err := database.Audit(ctx, tx, a, "document.signing_preferences_updated", "document", id); err != nil {
		return SigningPreferences{}, err
	}
	return in, nil
}
