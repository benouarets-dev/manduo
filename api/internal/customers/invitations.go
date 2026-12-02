package customers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/opngw"
)

const invitationLifetime = 7 * 24 * time.Hour

// Invitation enthält das Token im Klartext und wird nur einmal ausgegeben.
type Invitation struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type Accepted struct {
	CustomerID uuid.UUID `json:"customerId"`
}

func closeInvitations(ctx context.Context, tx pgx.Tx, a database.Actor, contact uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE invitations SET closed_at = now() WHERE tenant_id = $1 AND contact_id = $2 AND closed_at IS NULL`, a.TenantID, contact)
	return err
}

// Invite ersetzt eine noch offene Einladung.
func Invite(ctx context.Context, tx pgx.Tx, a database.Actor, customer, id uuid.UUID) (Invitation, error) {
	if _, err := LockAsAdmin(ctx, tx, a, customer); err != nil {
		return Invitation{}, err
	}
	contact, err := GetContact(ctx, tx, a, customer, id)
	if err != nil {
		return Invitation{}, err
	}
	switch {
	case contact.Status == StatusActive:
		return Invitation{}, ErrActive
	case contact.Status == StatusDisabled:
		return Invitation{}, ErrDisabled
	case contact.Email == "":
		return Invitation{}, ValidationError{"email": "Für eine Einladung wird eine E-Mail-Adresse benötigt."}
	}
	if err := closeInvitations(ctx, tx, a, id); err != nil {
		return Invitation{}, err
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	inv := Invitation{Token: base64.RawURLEncoding.EncodeToString(raw)}
	hash := sha256.Sum256([]byte(inv.Token))
	err = tx.QueryRow(ctx, `
INSERT INTO invitations (tenant_id, customer_id, contact_id, token_hash, expires_at)
VALUES ($1, $2, $3, $4, now() + make_interval(secs => $5)) RETURNING expires_at`,
		a.TenantID, customer, id, hash[:], invitationLifetime.Seconds()).Scan(&inv.ExpiresAt)
	if err != nil {
		return Invitation{}, err
	}
	if err := setStatus(ctx, tx, a, id, StatusInvited); err != nil {
		return Invitation{}, err
	}
	return inv, database.Audit(ctx, tx, a, "contact.invited", "contact", id)
}

// Accept verknüpft die angemeldete Identität mit dem eingeladenen Kontakt.
// verifiedEmail ist die bestätigte E-Mail der Anmeldung (leer, wenn keine vorliegt); sie muss zur
// E-Mail des eingeladenen Kontakts passen.
func Accept(ctx context.Context, pool *pgxpool.Pool, p identity.Principal, tenant uuid.UUID, token, verifiedEmail string) (Accepted, error) {
	var out Accepted
	hash := sha256.Sum256([]byte(token))
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.invitation', $1, true)`, hex.EncodeToString(hash[:])); err != nil {
			return err
		}
		var contact uuid.UUID
		err := tx.QueryRow(ctx, `SELECT customer_id, contact_id FROM invitations WHERE token_hash = $1 AND tenant_id = $2`, hash[:], tenant).Scan(&out.CustomerID, &contact)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvitation
		} else if err != nil {
			return err
		}
		userID, err := database.ResolveUser(ctx, tx, p)
		create := errors.Is(err, database.ErrUnknownUser)
		if create {
			userID, err = database.NewUser(ctx, tx)
		}
		if err != nil {
			return err
		}
		a := database.Actor{UserID: userID, TenantID: tenant, CustomerID: out.CustomerID}
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		if err := database.CheckOrganization(ctx, tx, p, tenant); err != nil {
			return err
		}
		// Mitarbeiter des Mandanten werden nicht zu Kundenkontakten: Sonst könnte sich jemand aus
		// der Verwaltung selbst als Portal-Admin einladen und im Namen des Kunden freigeben oder kaufen.
		var staff bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memberships WHERE tenant_id = $1 AND user_id = $2)`, tenant, userID).Scan(&staff); err != nil {
			return err
		}
		if staff {
			return ErrStaffInvitation
		}
		if verifiedEmail != "" {
			var invited string
			if err := tx.QueryRow(ctx, `SELECT email FROM contacts WHERE tenant_id = $1 AND id = $2`, tenant, contact).Scan(&invited); err != nil {
				return err
			}
			if !strings.EqualFold(strings.TrimSpace(invited), strings.TrimSpace(verifiedEmail)) {
				return ErrInvitationEmail
			}
		}
		// Gleiche Reihenfolge wie bei Änderungen im Portal: erst der Kunde, dann die Einladung.
		var archived bool
		err = tx.QueryRow(ctx, `SELECT archived_at IS NOT NULL OR (source = 'manduo' AND app_managed()) FROM customers WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, tenant, out.CustomerID).Scan(&archived)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE invitations SET closed_at = now() WHERE token_hash = $1 AND closed_at IS NULL AND expires_at > now()`, hash[:])
		if err != nil {
			return err
		}
		if archived || tag.RowsAffected() != 1 {
			return ErrInvitation
		}
		if create {
			if err := database.InsertUser(ctx, tx, p, userID, contact); err != nil {
				return err
			}
		}
		tag, err = tx.Exec(ctx, `UPDATE contacts SET user_id = $3, status = 'active', version = version + 1 WHERE tenant_id = $1 AND id = $2 AND status = 'invited'`, tenant, contact, userID)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "contacts_user" {
			return ErrAlreadyMember
		} else if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrInvitation
		}
		if err := database.Audit(ctx, tx, a, "contact.accepted", "contact", contact); err != nil {
			return err
		}
		return opngw.EnqueueIfLinked(ctx, tx, a)
	})
	return out, err
}
