package customers

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/opngw"
)

type Status string

const (
	StatusNone     Status = "none"
	StatusInvited  Status = "invited"
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

type ContactInput struct {
	FirstName string               `json:"firstName"`
	LastName  string               `json:"lastName"`
	Email     string               `json:"email"`
	Phone     string               `json:"phone"`
	Role      identity.ContactRole `json:"role"`
	// Approver darf Vorgänge freigeben; bei Admins immer gesetzt.
	Approver bool `json:"approver"`
}

type Contact struct {
	ID         uuid.UUID `json:"id"`
	CustomerID uuid.UUID `json:"customerId"`
	ContactInput
	Status    Status    `json:"status"`
	Managed   bool      `json:"managed"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	kind      Kind
}

func (in *ContactInput) Validate() error {
	trim(&in.FirstName, &in.LastName, &in.Email, &in.Phone)
	if in.Role == "" {
		in.Role = identity.ContactEmployee
	}
	in.Approver = in.Approver || in.Role == identity.ContactAdmin
	v := ValidationError{}
	checkText(v, map[string]string{"firstName": in.FirstName, "lastName": in.LastName, "email": in.Email, "phone": in.Phone})
	checkEmail(v, in.Email)
	required(v, "firstName", in.FirstName)
	required(v, "lastName", in.LastName)
	if !in.Role.Valid() {
		v["role"] = "Unbekannte Rolle."
	}
	if len(v) > 0 {
		return v
	}
	return nil
}

const contactColumns = `id, customer_id, customer_kind, first_name, last_name, email, phone, role, approver, status,
  source = 'sevdesk' AND EXISTS (SELECT 1 FROM tenants t WHERE t.id = contacts.tenant_id AND t.master = 'sevdesk'), version, created_at`

func scanContact(row pgx.CollectableRow) (Contact, error) {
	var c Contact
	err := row.Scan(&c.ID, &c.CustomerID, &c.kind, &c.FirstName, &c.LastName, &c.Email, &c.Phone, &c.Role, &c.Approver, &c.Status, &c.Managed, &c.Version, &c.CreatedAt)
	return c, err
}

// ListContacts sortiert nach Namen und kennt deshalb keinen Cursor.
func ListContacts(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, p database.Paging) (database.List[Contact], error) {
	if _, err := Get(ctx, tx, a, customer); err != nil {
		return database.List[Contact]{}, err
	}
	return database.SelectPage(ctx, tx, p, database.PageQuery{
		Select:  `SELECT ` + contactColumns + ` FROM contacts WHERE tenant_id = $1 AND customer_id = $2`,
		Order:   "last_name, first_name, id",
		Search:  []string{"first_name || ' ' || last_name", "email", "phone"},
		Filters: map[string]string{"role": "role", "approver": "approver::text", "status": "status"},
	}, []any{a.TenantID, customer}, scanContact, nil)
}

func GetContact(ctx context.Context, tx pgx.Tx, a database.Actor, customer, id uuid.UUID) (Contact, error) {
	rows, err := tx.Query(ctx, `SELECT `+contactColumns+` FROM contacts WHERE tenant_id = $1 AND customer_id = $2 AND id = $3`, a.TenantID, customer, id)
	if err != nil {
		return Contact{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, scanContact)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return c, err
}

// Lock serialisiert Änderungen an einem Kunden und lehnt archivierte Kunden ab.
func Lock(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID) (Kind, error) {
	var kind Kind
	var archived bool
	err := tx.QueryRow(ctx, `SELECT kind, archived_at IS NOT NULL FROM customers WHERE tenant_id = $1 AND id = $2 AND (source = 'sevdesk' OR NOT app_managed()) FOR UPDATE`, a.TenantID, customer).Scan(&kind, &archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return kind, ErrNotFound
	} else if err != nil {
		return kind, err
	}
	if archived {
		return kind, ErrArchived
	}
	return kind, nil
}

// LockAsAdmin prüft nach der Sperre, ob ein Endkunde noch Admin ist: ein anderer Admin
// kann ihm das gerade entzogen haben. Mitarbeiter des Mandanten sind nicht betroffen.
func LockAsAdmin(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID) (Kind, error) {
	kind, err := Lock(ctx, tx, a, customer)
	if err != nil || !a.IsPortal() {
		return kind, err
	}
	var admin bool
	err = tx.QueryRow(ctx, `SELECT role = 'admin' AND status = 'active' FROM contacts WHERE tenant_id = $1 AND customer_id = $2 AND id = $3`,
		a.TenantID, customer, a.ContactID).Scan(&admin)
	if err == nil && !admin {
		err = database.ErrNoAccess
	}
	return kind, err
}

func CreateContact(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, in ContactInput) (Contact, error) {
	if err := in.Validate(); err != nil {
		return Contact{}, err
	}
	kind, err := LockAsAdmin(ctx, tx, a, customer)
	if err != nil {
		return Contact{}, err
	}
	contact, err := insertContact(ctx, tx, a, customer, kind, in)
	if err != nil {
		return Contact{}, err
	}
	if err := enqueue(ctx, tx, a, customer, &contact.ID); err != nil {
		return Contact{}, err
	}
	if err := database.Audit(ctx, tx, a, "contact.created", "contact", contact.ID); err != nil {
		return Contact{}, err
	}
	return GetContact(ctx, tx, a, customer, contact.ID)
}

func insertContact(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, kind Kind, in ContactInput) (Contact, error) {
	rows, err := tx.Query(ctx, `
INSERT INTO contacts (tenant_id, customer_id, customer_kind, first_name, last_name, email, phone, role, approver)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING `+contactColumns,
		a.TenantID, customer, kind, in.FirstName, in.LastName, in.Email, in.Phone, in.Role, in.Approver)
	if err != nil {
		return Contact{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, scanContact)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "contacts_one_per_person" {
		err = ErrPersonContact
	}
	return c, err
}

// UpdateContact ändert Ansprechpartner von Organisationen. Privatkunden werden über
// ihre Stammdaten geändert.
func UpdateContact(ctx context.Context, tx pgx.Tx, a database.Actor, customer, id uuid.UUID, version int, in ContactInput) (Contact, error) {
	if err := in.Validate(); err != nil {
		return Contact{}, err
	}
	kind, err := LockAsAdmin(ctx, tx, a, customer)
	if err != nil {
		return Contact{}, err
	}
	current, err := GetContact(ctx, tx, a, customer, id)
	if err != nil {
		return Contact{}, err
	}
	switch {
	case kind == Person:
		return Contact{}, ErrPersonContact
	case current.Version != version:
		return Contact{}, ErrStale
	case current.Managed && (in.FirstName != current.FirstName || in.LastName != current.LastName || in.Email != current.Email || in.Phone != current.Phone):
		// Die Rolle im Portal gehört immer Manduo.
		return Contact{}, ErrManaged
	case id == a.ContactID && (in.Role != current.Role || in.Approver != current.Approver):
		return Contact{}, ErrSelf
	}
	if err := writeContact(ctx, tx, a, current, in); err != nil {
		return Contact{}, err
	}
	if err := database.Audit(ctx, tx, a, "contact.updated", "contact", id); err != nil {
		return Contact{}, err
	}
	if current.Status == StatusActive && (in.Role != current.Role || in.Approver != current.Approver) {
		if err := opngw.EnqueueIfLinked(ctx, tx, a); err != nil {
			return Contact{}, err
		}
	}
	return GetContact(ctx, tx, a, customer, id)
}

// writeContact verwirft bei neuer E-Mail-Adresse die Einladung an die alte.
func writeContact(ctx context.Context, tx pgx.Tx, a database.Actor, current Contact, in ContactInput) error {
	_, err := tx.Exec(ctx, `
UPDATE contacts SET first_name = $3, last_name = $4, email = $5, phone = $6, role = $7, approver = $8, version = version + 1
WHERE tenant_id = $1 AND id = $2`, a.TenantID, current.ID, in.FirstName, in.LastName, in.Email, in.Phone, in.Role, in.Approver)
	if err != nil || current.Email == in.Email || current.Status != StatusInvited {
		return err
	}
	if err := closeInvitations(ctx, tx, a, current.ID); err != nil {
		return err
	}
	return setStatus(ctx, tx, a, current.ID, StatusNone)
}

func setStatus(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, status Status) error {
	_, err := tx.Exec(ctx, `UPDATE contacts SET status = $3, version = version + 1 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, status)
	return err
}

// SetEnabled sperrt einen Portalzugang oder gibt ihn wieder frei.
func SetEnabled(ctx context.Context, tx pgx.Tx, a database.Actor, customer, id uuid.UUID, enabled bool) (Contact, error) {
	if _, err := LockAsAdmin(ctx, tx, a, customer); err != nil {
		return Contact{}, err
	}
	current, err := GetContact(ctx, tx, a, customer, id)
	if err != nil {
		return Contact{}, err
	}
	if id == a.ContactID {
		return Contact{}, ErrSelf
	}
	if enabled != (current.Status == StatusDisabled) {
		return current, nil
	}
	status, action := StatusDisabled, "contact.disabled"
	if enabled {
		action = "contact.enabled"
		err = tx.QueryRow(ctx, `SELECT CASE WHEN user_id IS NULL THEN 'none' ELSE 'active' END FROM contacts WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&status)
	} else {
		err = closeInvitations(ctx, tx, a, id)
	}
	if err != nil {
		return Contact{}, err
	}
	if err := setStatus(ctx, tx, a, id, status); err != nil {
		return Contact{}, err
	}
	if err := database.Audit(ctx, tx, a, action, "contact", id); err != nil {
		return Contact{}, err
	}
	if err := opngw.EnqueueIfLinked(ctx, tx, a); err != nil {
		return Contact{}, err
	}
	return GetContact(ctx, tx, a, customer, id)
}

// ImportContact übernimmt einen Ansprechpartner aus dem führenden System, ohne Portalzugang.
func ImportContact(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, in ContactInput) (uuid.UUID, error) {
	if err := in.Validate(); err != nil {
		return uuid.Nil, err
	}
	contact, err := insertContact(ctx, tx, a, customer, Organization, in)
	if err != nil {
		return uuid.Nil, err
	}
	return contact.ID, database.Audit(ctx, tx, a, "contact.imported", "contact", contact.ID)
}

// RefreshContact übernimmt Änderungen; Rolle, Freigabe und Zugang bleiben.
func RefreshContact(ctx context.Context, tx pgx.Tx, a database.Actor, customer, id uuid.UUID, in ContactInput) (bool, error) {
	current, err := GetContact(ctx, tx, a, customer, id)
	if err != nil {
		return false, err
	}
	in.Role, in.Approver = current.Role, current.Approver
	if err := in.Validate(); err != nil || in == current.ContactInput {
		return false, nil
	}
	if err := writeContact(ctx, tx, a, current, in); err != nil {
		return false, err
	}
	return true, database.Audit(ctx, tx, a, "contact.refreshed", "contact", id)
}
