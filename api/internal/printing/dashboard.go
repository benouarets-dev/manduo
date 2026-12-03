package printing

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

// Dashboard-Zugang: Admins melden sich im lokalen Gateway-Dashboard mit einem Einmalcode (TOTP,
// RFC 6238) an. Manduo erzeugt und entzieht die Schlüssel und überträgt sie über die
// Gateway-Verbindung (DashboardAccess); das Gateway prüft die Codes selbst, auch ohne Manduo.

// DashboardKey ist ein Zugang ohne Geheimnis (Liste).
type DashboardKey struct {
	ID            uuid.UUID `json:"id"`
	Label         string    `json:"label"`
	CreatedBy     string    `json:"createdBy"`
	CreatedAt     time.Time `json:"createdAt"`
	Digits        int       `json:"digits"`
	PeriodSeconds int       `json:"periodSeconds"`
	Algorithm     string    `json:"algorithm"`
}

// NewDashboardKey ist ein neuer Zugang; Geheimnis und otpauth-Adresse gibt es nur einmal.
type NewDashboardKey struct {
	ID         uuid.UUID `json:"id"`
	Label      string    `json:"label"`
	Secret     string    `json:"secret"`
	OtpauthURL string    `json:"otpauthUrl"`
}

// TotpKey ist ein Zugang, wie ihn das Gateway bekommt (DashboardAccess im Vertrag).
type TotpKey struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	Secret        string `json:"secret"`
	Digits        int32  `json:"digits"`
	PeriodSeconds int32  `json:"periodSeconds"`
	Algorithm     string `json:"algorithm"`
}

func dashboardSealContext(tenant, gateway, id uuid.UUID) string {
	return "print-gateway-totp:" + tenant.String() + ":" + gateway.String() + ":" + id.String()
}

// activeGatewayName prüft, dass das Gateway existiert und nicht gesperrt ist.
func activeGatewayName(ctx context.Context, tx pgx.Tx, a database.Actor, gateway uuid.UUID) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `SELECT name FROM print_gateways WHERE tenant_id = $1 AND id = $2 AND status <> 'revoked'`,
		a.TenantID, gateway).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", customers.ErrNotFound
	}
	return name, err
}

// ListDashboardKeys liefert die Zugänge eines Gateways (ohne Geheimnis).
func ListDashboardKeys(ctx context.Context, tx pgx.Tx, a database.Actor, gateway uuid.UUID) ([]DashboardKey, error) {
	if _, err := activeGatewayName(ctx, tx, a, gateway); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
SELECT k.id, k.label, coalesce(nullif(u.display_name, ''), k.created_by), k.created_at, k.digits, k.period_seconds, k.algorithm
FROM print_gateway_dashboard_keys k LEFT JOIN users u ON u.id::text = k.created_by
WHERE k.tenant_id = $1 AND k.gateway_id = $2 ORDER BY k.created_at, k.id`, a.TenantID, gateway)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (k DashboardKey, err error) {
		err = row.Scan(&k.ID, &k.Label, &k.CreatedBy, &k.CreatedAt, &k.Digits, &k.PeriodSeconds, &k.Algorithm)
		return k, err
	})
}

// CreateDashboardKey erzeugt einen Zugang (160 Bit, SHA1, 6 Stellen, 30 s – was jede
// Authenticator-App kann). Ohne Label gilt der Name des Admins.
func CreateDashboardKey(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, gateway uuid.UUID, label string) (NewDashboardKey, error) {
	name, err := activeGatewayName(ctx, tx, a, gateway)
	if err != nil {
		return NewDashboardKey{}, err
	}
	label = strings.TrimSpace(label)
	if label == "" && a.UserID != uuid.Nil {
		_ = tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, a.UserID).Scan(&label)
		label = strings.TrimSpace(label)
	}
	if label == "" {
		label = "Admin"
	}
	if utf8.RuneCountInString(label) > 80 {
		return NewDashboardKey{}, customers.ValidationError{"label": "Höchstens 80 Zeichen."}
	}
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return NewDashboardKey{}, err
	}
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
	id, err := uuid.NewV7()
	if err != nil {
		return NewDashboardKey{}, err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO print_gateway_dashboard_keys (id, tenant_id, gateway_id, label, secret_sealed, created_by)
VALUES ($1, $2, $3, $4, $5, $6)`, id, a.TenantID, gateway, label, box.Seal(secret, dashboardSealContext(a.TenantID, gateway, id)), a.UserID.String()); err != nil {
		return NewDashboardKey{}, err
	}
	if err := database.Audit(ctx, tx, a, "print.gateway_dashboard_key_created", "print_gateway", gateway); err != nil {
		return NewDashboardKey{}, err
	}
	issuer := "Manduo"
	otpauth := "otpauth://totp/" + url.PathEscape(issuer+":"+name+" ("+label+")") +
		"?" + url.Values{"secret": {secret}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}.Encode()
	return NewDashboardKey{ID: id, Label: label, Secret: secret, OtpauthURL: otpauth}, nil
}

// DeleteDashboardKey entzieht einen Zugang; das Gateway beendet offene Sitzungen damit sofort.
func DeleteDashboardKey(ctx context.Context, tx pgx.Tx, a database.Actor, gateway, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM print_gateway_dashboard_keys WHERE tenant_id = $1 AND gateway_id = $2 AND id = $3`,
		a.TenantID, gateway, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "print.gateway_dashboard_key_revoked", "print_gateway", gateway)
}

// DashboardAccessFor liefert alle Zugänge des Gateways entschlüsselt – nur wenn sie sich seit
// last (Kennung der zuletzt gesendeten Liste) geändert haben. version ist die neue Kennung.
func DashboardAccessFor(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box, tenant, gateway uuid.UUID, last string) (keys []TotpKey, version string, changed bool, err error) {
	type row struct {
		id                    uuid.UUID
		label, algorithm      string
		sealed                []byte
		digits, periodSeconds int32
	}
	var list []row
	err = database.WithWorkerTenant(ctx, pool, tenant, func(tx pgx.Tx, a database.Actor) error {
		rows, err := tx.Query(ctx, `
SELECT id, label, secret_sealed, digits, period_seconds, algorithm FROM print_gateway_dashboard_keys
WHERE tenant_id = $1 AND gateway_id = $2 ORDER BY created_at, id`, tenant, gateway)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (k row, err error) {
			err = r.Scan(&k.id, &k.label, &k.sealed, &k.digits, &k.periodSeconds, &k.algorithm)
			return k, err
		})
		return err
	})
	if err != nil {
		return nil, "", false, err
	}
	ids := make([]string, 0, len(list))
	for _, k := range list {
		ids = append(ids, k.id.String())
	}
	sort.Strings(ids)
	sum := sha256.Sum256([]byte(strings.Join(ids, ",")))
	version = hex.EncodeToString(sum[:])
	if version == last {
		return nil, version, false, nil
	}
	keys = make([]TotpKey, 0, len(list))
	for _, k := range list {
		secret, err := box.Open(k.sealed, dashboardSealContext(tenant, gateway, k.id))
		if err != nil {
			return nil, "", false, fmt.Errorf("dashboard key %s: %w", k.id, err)
		}
		keys = append(keys, TotpKey{ID: k.id.String(), Label: k.label, Secret: secret, Digits: k.digits, PeriodSeconds: k.periodSeconds, Algorithm: k.algorithm})
	}
	return keys, version, true, nil
}
