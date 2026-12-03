package outlook

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/msgraph"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

// Purpose ist ein Bereich, für den Manduo E-Mails versendet. Jeder Bereich kann eine eigene
// Shared Mailbox als Absender bekommen, etwa buchhaltung@ für das Rechnungswesen.
type Purpose struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// PurposeDefault gilt für alle Bereiche ohne eigenes Postfach.
const PurposeDefault = "default"

var Purposes = []Purpose{
	{PurposeDefault, "Allgemein", "Absender für alles, was keinem Bereich mit eigenem Postfach zugeordnet ist."},
	{"accounting", "Rechnungswesen", "Rechnungen, Gutschriften, Zahlungserinnerungen und Mahnungen."},
	{"sales", "Vertrieb", "Angebote und Auftragsbestätigungen."},
	{"support", "Support", "Antworten und Benachrichtigungen zu Tickets. Mit „Eingang mitlesen“ wird jede neue E-Mail eines bekannten Kunden ein Ticket."},
	{"documents", "Dokumente & Signaturen", "Signaturanfragen, Erinnerungen und unterschriebene Dokumente."},
	{"booking", "Termine", "Bestätigungen, Verschiebungen und Absagen von Buchungen."},
}

func validPurpose(key string) bool {
	for _, p := range Purposes {
		if p.Key == key {
			return true
		}
	}
	return false
}

// MailAccount ist ein angemeldetes Microsoft-Konto für den Mailversand.
type MailAccount struct {
	ID            uuid.UUID  `json:"id"`
	Kind          string     `json:"kind"` // shared | personal
	UserID        *uuid.UUID `json:"userId,omitempty"`
	OwnerName     string     `json:"ownerName"`
	AccountEmail  string     `json:"accountEmail"`
	AccountName   string     `json:"accountName"`
	ConnectedAt   time.Time  `json:"connectedAt"`
	LastTestedAt  *time.Time `json:"lastTestedAt,omitempty"`
	LastTestError string     `json:"lastTestError"`
	SignatureHTML string     `json:"signatureHtml"`
}

// MailSender ist das Postfach eines Bereichs.
type MailSender struct {
	Purpose       string `json:"purpose"`
	Mailbox       string `json:"mailbox"`
	DisplayName   string `json:"displayName"`
	SignatureHTML string `json:"signatureHtml"`
	SyncInbox     bool   `json:"syncInbox"`
	// SyncIntervalMinutes: so oft liest Manduo den Eingang (Standard 5 Minuten).
	SyncIntervalMinutes int        `json:"syncIntervalMinutes"`
	SyncedAt            *time.Time `json:"syncedAt,omitempty"`
	SyncError           string     `json:"syncError"`
	LastTestedAt        *time.Time `json:"lastTestedAt,omitempty"`
	LastTestError       string     `json:"lastTestError"`

	// target ist die Graph-Objekt-ID des Postfachs, sonst die Adresse.
	target string
}

// MailOverview ist der Stand der Mail-Anbindungen aus Sicht des angemeldeten Mitarbeiters.
type MailOverview struct {
	// SharedAvailable und PersonalAvailable sind falsch, solange auf dem Server die Entra-App fehlt.
	SharedAvailable   bool         `json:"sharedAvailable"`
	PersonalAvailable bool         `json:"personalAvailable"`
	Shared            *MailAccount `json:"shared,omitempty"`
	Personal          *MailAccount `json:"personal,omitempty"`
	// PersonalAccounts sind die Postfächer aller Mitarbeiter; nur für Admins.
	PersonalAccounts []MailAccount `json:"personalAccounts"`
	Purposes         []Purpose     `json:"purposes"`
	Senders          []MailSender  `json:"senders"`
	// LegalFooterHTML steht unter jeder E-Mail an Kunden (Inhaber, Impressum, Datenschutz …);
	// ohne eigene Fassung die Standard-Fußzeile aus den Firmendaten.
	LegalFooterHTML   string `json:"legalFooterHtml"`
	LegalFooterCustom bool   `json:"legalFooterCustom"`
	CanManage         bool   `json:"canManage"`
}

const mailAccountColumns = `a.id, a.kind, a.user_id, COALESCE(u.display_name, ''), a.account_email, a.account_name,
       a.connected_at, a.last_tested_at, a.last_test_error, a.signature_html`

func scanMailAccount(row pgx.Row) (MailAccount, error) {
	var m MailAccount
	err := row.Scan(&m.ID, &m.Kind, &m.UserID, &m.OwnerName, &m.AccountEmail, &m.AccountName,
		&m.ConnectedAt, &m.LastTestedAt, &m.LastTestError, &m.SignatureHTML)
	return m, err
}

func GetMailOverview(ctx context.Context, tx pgx.Tx, a database.Actor) (MailOverview, error) {
	out := MailOverview{
		SharedAvailable:   currentPlatform(AppMailShared).available(),
		PersonalAvailable: currentPlatform(AppMailPersonal).available(),
		PersonalAccounts:  []MailAccount{},
		Purposes:          Purposes,
		Senders:           []MailSender{},
		CanManage:         a.Role.CanManage(),
	}
	rows, err := tx.Query(ctx, `
SELECT `+mailAccountColumns+`
FROM outlook_mail_accounts a LEFT JOIN users u ON u.id = a.user_id
WHERE a.tenant_id = $1
ORDER BY a.kind DESC, lower(COALESCE(u.display_name, a.account_email))`, a.TenantID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMailAccount(rows)
		if err != nil {
			return out, err
		}
		switch {
		case m.Kind == "shared":
			out.Shared = &m
		case m.UserID != nil && *m.UserID == a.UserID:
			out.Personal = &m
			if out.CanManage {
				out.PersonalAccounts = append(out.PersonalAccounts, m)
			}
		case out.CanManage:
			out.PersonalAccounts = append(out.PersonalAccounts, m)
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	rows, err = tx.Query(ctx, `
SELECT purpose, mailbox, display_name, signature_html, sync_inbox, sync_interval_minutes, synced_at, sync_error, last_tested_at, last_test_error
FROM outlook_mail_senders WHERE tenant_id = $1`, a.TenantID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var s MailSender
		if err := rows.Scan(&s.Purpose, &s.Mailbox, &s.DisplayName, &s.SignatureHTML, &s.SyncInbox, &s.SyncIntervalMinutes, &s.SyncedAt, &s.SyncError, &s.LastTestedAt, &s.LastTestError); err != nil {
			return out, err
		}
		out.Senders = append(out.Senders, s)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	out.LegalFooterHTML, out.LegalFooterCustom, err = legalFooter(ctx, tx, a.TenantID)
	return out, err
}

// saveMailAccount speichert die Anmeldung nach dem Rückruf. Die Konto-ID ist Teil des
// Verschlüsselungskontexts; deshalb erst anlegen, dann versiegeln.
func saveMailAccount(ctx context.Context, tx pgx.Tx, box *secrets.Box, a database.Actor, app string, set msgraph.TokenSet, account msgraph.Account) (MailAccount, error) {
	kind, owner, conflict := "shared", (*uuid.UUID)(nil), "(tenant_id) WHERE kind = 'shared'"
	if app == AppMailPersonal {
		kind, owner, conflict = "personal", &a.UserID, "(tenant_id, user_id) WHERE kind = 'personal'"
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO outlook_mail_accounts (tenant_id, kind, user_id, account_email, account_name, graph_user_id,
  ms_tenant_id, refresh_token_encrypted, connected_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, ''::bytea, $8)
ON CONFLICT `+conflict+` DO UPDATE
SET account_email = EXCLUDED.account_email, account_name = EXCLUDED.account_name,
    graph_user_id = EXCLUDED.graph_user_id, ms_tenant_id = EXCLUDED.ms_tenant_id,
    connected_at = now(), connected_by = EXCLUDED.connected_by,
    last_tested_at = now(), last_test_error = '', updated_at = now()
RETURNING id`, a.TenantID, kind, owner, account.Mail, account.DisplayName, account.ID, set.TenantID, a.UserID).Scan(&id)
	if err != nil {
		return MailAccount{}, err
	}
	ctxName := tokenContext(a.TenantID, app, id)
	if _, err := tx.Exec(ctx, `
UPDATE outlook_mail_accounts SET refresh_token_encrypted = $3, access_token_encrypted = $4, access_expires_at = $5
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id,
		box.Seal(set.RefreshToken, ctxName+":refresh"), box.Seal(set.AccessToken, ctxName+":access"), set.Expires); err != nil {
		return MailAccount{}, err
	}
	m, err := scanMailAccount(tx.QueryRow(ctx, `
SELECT `+mailAccountColumns+` FROM outlook_mail_accounts a LEFT JOIN users u ON u.id = a.user_id
WHERE a.tenant_id = $1 AND a.id = $2`, a.TenantID, id))
	if err != nil {
		return m, err
	}
	return m, database.Audit(ctx, tx, a, "outlook.mail_connected."+kind, "outlook_mail_account", id)
}

// DeleteMailAccount trennt ein Konto: das Dienstkonto samt aller Absender-Postfächer, ein
// persönliches Postfach darf auch sein Besitzer trennen.
func DeleteMailAccount(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	var kind string
	var owner *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT kind, user_id FROM outlook_mail_accounts WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&kind, &owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !a.Role.CanManage() && (owner == nil || *owner != a.UserID) {
		return ErrForbidden
	}
	if kind == "shared" {
		if _, err := tx.Exec(ctx, `DELETE FROM outlook_mail_senders WHERE tenant_id = $1`, a.TenantID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM outlook_mail_accounts WHERE tenant_id = $1 AND id = $2`, a.TenantID, id); err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "outlook.mail_disconnected."+kind, "outlook_mail_account", id)
}

// SenderInput weist einem Bereich eine Shared Mailbox aus der Postfachsuche zu.
type SenderInput struct {
	Mailbox     string `json:"mailbox"`
	DisplayName string `json:"displayName"`
	GraphID     string `json:"graphId"`
}

// SetSender weist einem Bereich ein Postfach zu; dafür muss das Dienstkonto verbunden sein.
func SetSender(ctx context.Context, tx pgx.Tx, a database.Actor, purpose string, in SenderInput) (MailSender, error) {
	if !a.Role.CanManage() {
		return MailSender{}, ErrForbidden
	}
	if !validPurpose(purpose) {
		return MailSender{}, customers.ErrNotFound
	}
	in.Mailbox = strings.ToLower(strings.TrimSpace(in.Mailbox))
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.GraphID = strings.TrimSpace(in.GraphID)
	v := customers.ValidationError{}
	if addr, err := mail.ParseAddress(in.Mailbox); err != nil || addr.Address != in.Mailbox {
		v["mailbox"] = "Gültige E-Mail-Adresse des Postfachs angeben."
	}
	if utf8.RuneCountInString(in.DisplayName) > 120 {
		v["displayName"] = "Höchstens 120 Zeichen."
	}
	if utf8.RuneCountInString(in.GraphID) > 100 {
		v["graphId"] = "Ungültiges Postfach."
	}
	if len(v) > 0 {
		return MailSender{}, v
	}
	var connected bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM outlook_mail_accounts WHERE tenant_id = $1 AND kind = 'shared')`, a.TenantID).Scan(&connected); err != nil {
		return MailSender{}, err
	}
	if !connected {
		return MailSender{}, ErrNotConfigured
	}
	s := MailSender{Purpose: purpose, Mailbox: in.Mailbox, DisplayName: in.DisplayName}
	if _, err := tx.Exec(ctx, `
INSERT INTO outlook_mail_senders (tenant_id, purpose, mailbox, display_name, graph_user_id, updated_by)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (tenant_id, purpose) DO UPDATE
SET mailbox = EXCLUDED.mailbox, display_name = EXCLUDED.display_name, graph_user_id = EXCLUDED.graph_user_id,
    updated_by = EXCLUDED.updated_by, updated_at = now(), last_tested_at = NULL, last_test_error = ''`,
		a.TenantID, purpose, in.Mailbox, in.DisplayName, in.GraphID, a.UserID); err != nil {
		return MailSender{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT signature_html FROM outlook_mail_senders WHERE tenant_id = $1 AND purpose = $2`,
		a.TenantID, purpose).Scan(&s.SignatureHTML); err != nil {
		return MailSender{}, err
	}
	return s, database.Audit(ctx, tx, a, "outlook.mail_sender_set."+purpose, "tenant", a.TenantID)
}

func DeleteSender(ctx context.Context, tx pgx.Tx, a database.Actor, purpose string) error {
	if !a.Role.CanManage() {
		return ErrForbidden
	}
	tag, err := tx.Exec(ctx, `DELETE FROM outlook_mail_senders WHERE tenant_id = $1 AND purpose = $2`, a.TenantID, purpose)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "outlook.mail_sender_removed."+purpose, "tenant", a.TenantID)
}

// MailMailboxes sucht Postfächer im Verzeichnis des Mail-Dienstkontos.
func MailMailboxes(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box, a database.Actor, query string) ([]msgraph.Mailbox, error) {
	if !a.Role.CanManage() {
		return nil, ErrForbidden
	}
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) > 100 {
		query = string([]rune(query)[:100])
	}
	cred, err := Mailer{pool, box}.sharedCredentials(ctx, a.TenantID)
	if err != nil {
		return nil, err
	}
	out, err := client().Mailboxes(ctx, cred, query)
	if err != nil {
		return nil, customers.ValidationError{"mailbox": describe(err)}
	}
	return out, nil
}

// Mailer versendet E-Mails über Outlook: im Namen der Shared Mailbox eines Bereichs oder aus
// dem persönlichen Postfach eines Mitarbeiters.
type Mailer struct {
	Pool *pgxpool.Pool
	Box  *secrets.Box
}

// Sender liefert das Postfach eines Bereichs; ohne eigenes Postfach das allgemeine.
func (m Mailer) Sender(ctx context.Context, tenant uuid.UUID, purpose string) (MailSender, error) {
	var s MailSender
	err := database.WithWorkerTenant(ctx, m.Pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		return tx.QueryRow(ctx, `
SELECT purpose, mailbox, COALESCE(NULLIF(graph_user_id, ''), mailbox), display_name, signature_html,
       last_tested_at, last_test_error
FROM outlook_mail_senders WHERE tenant_id = $1 AND purpose IN ($2, 'default')
ORDER BY purpose = 'default' LIMIT 1`, tenant, purpose).
			Scan(&s.Purpose, &s.Mailbox, &s.target, &s.DisplayName, &s.SignatureHTML, &s.LastTestedAt, &s.LastTestError)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotConfigured
	}
	return s, err
}

// SendFor versendet im Namen des Postfachs, das dem Bereich zugewiesen ist, mit dessen Signatur
// und liefert die Adresse des Postfachs.
func (m Mailer) SendFor(ctx context.Context, tenant uuid.UUID, purpose string, out Outgoing) (string, error) {
	s, err := m.Sender(ctx, tenant, purpose)
	if err != nil {
		return "", err
	}
	cred, err := m.sharedCredentials(ctx, tenant)
	if err != nil {
		return "", err
	}
	from := msgraph.Recipient{Name: s.DisplayName, Email: s.Mailbox}
	return s.Mailbox, m.sendAndLog(ctx, tenant, s.Purpose, from, s.target, s.SignatureHTML, cred, out)
}

// SendAsUser versendet aus dem persönlichen Postfach des Mitarbeiters mit dessen Signatur und
// liefert die Adresse des Postfachs.
func (m Mailer) SendAsUser(ctx context.Context, tenant, user uuid.UUID, out Outgoing) (string, error) {
	var (
		id                       uuid.UUID
		address, name, signature string
	)
	err := database.WithWorkerTenant(ctx, m.Pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		return tx.QueryRow(ctx, `
SELECT id, account_email, account_name, signature_html FROM outlook_mail_accounts
WHERE tenant_id = $1 AND user_id = $2 AND kind = 'personal'`, tenant, user).Scan(&id, &address, &name, &signature)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotConfigured
	}
	if err != nil {
		return "", err
	}
	out.UserID = user
	from := msgraph.Recipient{Name: name, Email: address}
	return address, m.sendAndLog(ctx, tenant, "personal", from, "", signature, m.credentials(tenant, AppMailPersonal, id), out)
}

func (m Mailer) sharedCredentials(ctx context.Context, tenant uuid.UUID) (msgraph.Credentials, error) {
	var id uuid.UUID
	err := database.WithWorkerTenant(ctx, m.Pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		return tx.QueryRow(ctx, `SELECT id FROM outlook_mail_accounts WHERE tenant_id = $1 AND kind = 'shared'`, tenant).Scan(&id)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return msgraph.Credentials{}, ErrNotConfigured
	}
	return m.credentials(tenant, AppMailShared, id), err
}

func (m Mailer) credentials(tenant uuid.UUID, app string, id uuid.UUID) msgraph.Credentials {
	return msgraph.Credentials{Token: func(ctx context.Context) (string, error) { return m.token(ctx, tenant, app, id) }}
}

// token liefert ein gültiges Zugriffstoken und erneuert es bei Bedarf per Refresh-Token.
func (m Mailer) token(ctx context.Context, tenant uuid.UUID, app string, id uuid.UUID) (string, error) {
	p := currentPlatform(app)
	if !p.available() {
		return "", ErrUnavailable
	}
	ctxName := tokenContext(tenant, app, id)
	var (
		msTenant        string
		refresh, access []byte
		expires         *time.Time
	)
	err := database.WithWorkerTenant(ctx, m.Pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		return tx.QueryRow(ctx, `
SELECT ms_tenant_id, refresh_token_encrypted, access_token_encrypted, access_expires_at
FROM outlook_mail_accounts WHERE tenant_id = $1 AND id = $2`, tenant, id).Scan(&msTenant, &refresh, &access, &expires)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotConfigured
	}
	if err != nil {
		return "", err
	}
	if access != nil && expires != nil && time.Now().Before(*expires) {
		if tok, err := m.Box.Open(access, ctxName+":access"); err == nil {
			return tok, nil
		}
	}
	rt, err := m.Box.Open(refresh, ctxName+":refresh")
	if err != nil {
		return "", err
	}
	set, err := client().Refresh(ctx, p.app(), msTenant, rt, scopes(app))
	if err != nil {
		return "", err
	}
	// Auch bei abgebrochener Anfrage den neuen Refresh-Token sichern.
	saveCtx := context.WithoutCancel(ctx)
	err = database.WithWorkerTenant(saveCtx, m.Pool, tenant, func(tx pgx.Tx, _ database.Actor) error {
		_, err := tx.Exec(saveCtx, `
UPDATE outlook_mail_accounts
SET refresh_token_encrypted = $3, access_token_encrypted = $4, access_expires_at = $5, updated_at = now()
WHERE tenant_id = $1 AND id = $2`, tenant, id,
			m.Box.Seal(set.RefreshToken, ctxName+":refresh"), m.Box.Seal(set.AccessToken, ctxName+":access"), set.Expires)
		return err
	})
	return set.AccessToken, err
}

// testMessage ist eine Testmail mit Signatur, damit man sie vor dem echten Einsatz sieht.
func testMessage(to, from string, user uuid.UUID) Outgoing {
	return Outgoing{
		UserID: user,
		Message: msgraph.Message{
			Subject: "Testnachricht von Manduo",
			HTML: "<p>Hallo,</p><p>diese Nachricht wurde über <strong>" + html.EscapeString(from) +
				"</strong> versendet. Der E-Mail-Versand über Outlook funktioniert, darunter steht die Signatur.</p>",
			To: []msgraph.Recipient{{Email: to}},
		},
	}
}

// testRecipient ist die angegebene Adresse, sonst die des angemeldeten Mitarbeiters.
func testRecipient(ctx context.Context, pool *pgxpool.Pool, a database.Actor, to string) (string, error) {
	to = strings.TrimSpace(to)
	if to != "" {
		if addr, err := mail.ParseAddress(to); err != nil || addr.Address != to {
			return "", customers.ValidationError{"to": "Gültige E-Mail-Adresse angeben."}
		}
		return to, nil
	}
	err := database.WithWorkerTenant(ctx, pool, a.TenantID, func(tx pgx.Tx, _ database.Actor) error {
		return tx.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, a.UserID).Scan(&to)
	})
	return to, err
}

// TestSender sendet eine Testmail mit Signatur aus dem Postfach des Bereichs.
func TestSender(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box, a database.Actor, purpose, to string) (TestResult, error) {
	if !a.Role.CanManage() {
		return TestResult{}, ErrForbidden
	}
	var mailbox string
	err := database.WithWorkerTenant(ctx, pool, a.TenantID, func(tx pgx.Tx, _ database.Actor) error {
		return tx.QueryRow(ctx, `SELECT mailbox FROM outlook_mail_senders WHERE tenant_id = $1 AND purpose = $2`, a.TenantID, purpose).Scan(&mailbox)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return TestResult{}, customers.ErrNotFound
	}
	if err != nil {
		return TestResult{}, err
	}
	to, err = testRecipient(ctx, pool, a, to)
	if err != nil {
		return TestResult{}, err
	}
	res := TestResult{CheckedAt: time.Now().UTC()}
	_, err = Mailer{pool, box}.SendFor(ctx, a.TenantID, purpose, testMessage(to, mailbox, a.UserID))
	res.OK, res.Error = err == nil, DescribeMail(err)
	saveCtx := context.WithoutCancel(ctx)
	return res, database.WithWorkerTenant(saveCtx, pool, a.TenantID, func(tx pgx.Tx, _ database.Actor) error {
		_, err := tx.Exec(saveCtx, `UPDATE outlook_mail_senders SET last_tested_at = $3, last_test_error = $4 WHERE tenant_id = $1 AND purpose = $2`,
			a.TenantID, purpose, res.CheckedAt, res.Error)
		return err
	})
}

// TestMailAccount sendet eine Testmail mit Signatur aus dem eigenen Postfach oder prüft die
// Anmeldung des Dienstkontos.
func TestMailAccount(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box, a database.Actor, id uuid.UUID, to string) (TestResult, error) {
	var kind, email string
	var owner *uuid.UUID
	err := database.WithWorkerTenant(ctx, pool, a.TenantID, func(tx pgx.Tx, _ database.Actor) error {
		return tx.QueryRow(ctx, `SELECT kind, user_id, account_email FROM outlook_mail_accounts WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&kind, &owner, &email)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return TestResult{}, customers.ErrNotFound
	}
	if err != nil {
		return TestResult{}, err
	}
	m := Mailer{pool, box}
	res := TestResult{CheckedAt: time.Now().UTC()}
	switch {
	case kind == "shared" && a.Role.CanManage():
		_, err = client().Me(ctx, m.credentials(a.TenantID, AppMailShared, id))
	case kind == "personal" && owner != nil && *owner == a.UserID:
		if to, err = testRecipient(ctx, pool, a, to); err != nil {
			return TestResult{}, err
		}
		_, err = m.SendAsUser(ctx, a.TenantID, a.UserID, testMessage(to, email, a.UserID))
	default:
		return TestResult{}, ErrForbidden
	}
	res.OK, res.Error = err == nil, DescribeMail(err)
	saveCtx := context.WithoutCancel(ctx)
	return res, database.WithWorkerTenant(saveCtx, pool, a.TenantID, func(tx pgx.Tx, _ database.Actor) error {
		_, err := tx.Exec(saveCtx, `UPDATE outlook_mail_accounts SET last_tested_at = $3, last_test_error = $4 WHERE tenant_id = $1 AND id = $2`,
			a.TenantID, id, res.CheckedAt, res.Error)
		return err
	})
}

// SetSenderName ändert den Absendernamen, den Empfänger im Kopf der E-Mail sehen.
func SetSenderName(ctx context.Context, tx pgx.Tx, a database.Actor, purpose, name string) (string, error) {
	if !a.Role.CanManage() {
		return "", ErrForbidden
	}
	name, err := cleanSenderName(name)
	if err != nil {
		return "", err
	}
	tag, err := tx.Exec(ctx, `UPDATE outlook_mail_senders SET display_name = $3, updated_at = now() WHERE tenant_id = $1 AND purpose = $2`,
		a.TenantID, purpose, name)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", customers.ErrNotFound
	}
	return name, database.Audit(ctx, tx, a, "outlook.mail_sender_name_set."+purpose, "tenant", a.TenantID)
}

// SetAccountName ändert den Absendernamen des eigenen persönlichen Postfachs.
func SetAccountName(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, name string) (string, error) {
	name, err := cleanSenderName(name)
	if err != nil {
		return "", err
	}
	tag, err := tx.Exec(ctx, `
UPDATE outlook_mail_accounts SET account_name = $3, updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND kind = 'personal' AND user_id = $4`, a.TenantID, id, name, a.UserID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", customers.ErrNotFound
	}
	return name, database.Audit(ctx, tx, a, "outlook.mail_account_name_set", "outlook_mail_account", id)
}

func cleanSenderName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if utf8.RuneCountInString(name) > 120 || strings.ContainsAny(name, "<>\"\r\n") {
		return "", customers.ValidationError{"displayName": "Höchstens 120 Zeichen, ohne spitze Klammern und Anführungszeichen."}
	}
	return name, nil
}

// SetSenderSignature speichert die HTML-Signatur eines Bereichs-Postfachs.
func SetSenderSignature(ctx context.Context, tx pgx.Tx, a database.Actor, purpose, signature string) (string, error) {
	if !a.Role.CanManage() {
		return "", ErrForbidden
	}
	clean, err := cleanSignature(signature)
	if err != nil {
		return "", err
	}
	tag, err := tx.Exec(ctx, `UPDATE outlook_mail_senders SET signature_html = $3, updated_at = now() WHERE tenant_id = $1 AND purpose = $2`,
		a.TenantID, purpose, clean)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", customers.ErrNotFound
	}
	return clean, database.Audit(ctx, tx, a, "outlook.mail_signature_set."+purpose, "tenant", a.TenantID)
}

// SetAccountSignature speichert die Signatur des eigenen persönlichen Postfachs.
func SetAccountSignature(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, signature string) (string, error) {
	clean, err := cleanSignature(signature)
	if err != nil {
		return "", err
	}
	tag, err := tx.Exec(ctx, `
UPDATE outlook_mail_accounts SET signature_html = $3, updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND kind = 'personal' AND user_id = $4`, a.TenantID, id, clean, a.UserID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", customers.ErrNotFound
	}
	return clean, database.Audit(ctx, tx, a, "outlook.mail_signature_set.personal", "outlook_mail_account", id)
}

func cleanSignature(signature string) (string, error) {
	if len(signature) > 100000 {
		return "", customers.ValidationError{"signature": "Die Signatur ist zu groß (höchstens 100 KB, Bilder am besten verlinken)."}
	}
	return strings.TrimSpace(SafeHTML.Sanitize(signature)), nil
}

// SetInboxSync schaltet das Mitlesen des Posteingangs eines Bereichs-Postfachs und setzt auf
// Wunsch das Intervall in Minuten (1 bis 1440). Nach dem Einschalten wird sofort gelesen.
func SetInboxSync(ctx context.Context, tx pgx.Tx, a database.Actor, purpose string, on bool, interval *int) error {
	if !a.Role.CanManage() {
		return ErrForbidden
	}
	if interval != nil && (*interval < 1 || *interval > 1440) {
		return customers.ValidationError{"intervalMinutes": "Zwischen 1 Minute und 24 Stunden (1440 Minuten)."}
	}
	tag, err := tx.Exec(ctx, `
UPDATE outlook_mail_senders
SET delta_link = CASE WHEN $3 THEN delta_link ELSE '' END, sync_error = '',
    sync_attempted_at = CASE WHEN $3 AND NOT sync_inbox THEN NULL ELSE sync_attempted_at END,
    sync_inbox = $3, sync_interval_minutes = COALESCE($4, sync_interval_minutes)
WHERE tenant_id = $1 AND purpose = $2`, a.TenantID, purpose, on, interval)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, fmt.Sprintf("outlook.mail_inbox_sync.%s.%t", purpose, on), "tenant", a.TenantID)
}

// DescribeMail ergänzt die Hinweise für fehlende Senderechte in Exchange.
func DescribeMail(err error) string {
	var gErr *msgraph.Error
	if errors.As(err, &gErr) && (gErr.Status == 401 || gErr.Status == 403) {
		return "Senden verweigert: Das angemeldete Konto braucht in Exchange „Senden als“ oder „Senden im Auftrag von“ für dieses Postfach, und die App braucht die Berechtigung Mail.Send bzw. Mail.Send.Shared."
	}
	return describe(err)
}
