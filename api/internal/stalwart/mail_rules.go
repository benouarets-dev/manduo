package stalwart

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

const sieveCapability = "urn:ietf:params:jmap:sieve"

// sieveScriptName ist das Skript, das Manduo im Postfach verwaltet. Stalwart führt nur ein
// Sieve-Skript aktiv; Abwesenheitsnotiz und Weiterleitung stehen deshalb gemeinsam darin.
const sieveScriptName = "manduo"

// MailRules sind Abwesenheitsnotiz und Weiterleitung eines Postfachs.
type MailRules struct {
	Vacation Vacation `json:"vacation"`
	Forward  Forward  `json:"forward"`
}

type Vacation struct {
	Enabled bool   `json:"enabled"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	// FromDate und ToDate (YYYY-MM-DD, einschließlich) begrenzen die Abwesenheit; leer heißt offen.
	FromDate string `json:"fromDate"`
	ToDate   string `json:"toDate"`
}

type Forward struct {
	Enabled bool     `json:"enabled"`
	To      []string `json:"to"`
	// KeepCopy behält die E-Mail zusätzlich im Postfach.
	KeepCopy bool `json:"keepCopy"`
}

func (r *MailRules) validate() error {
	v := customers.ValidationError{}
	r.Vacation.Subject = strings.TrimSpace(r.Vacation.Subject)
	r.Vacation.Text = strings.TrimSpace(r.Vacation.Text)
	if r.Vacation.Enabled {
		if r.Vacation.Text == "" {
			v["vacation.text"] = "Bitte den Text der Abwesenheitsnotiz angeben."
		}
		if len([]rune(r.Vacation.Text)) > 4000 || len([]rune(r.Vacation.Subject)) > 200 {
			v["vacation.text"] = "Betreff höchstens 200, Text höchstens 4000 Zeichen."
		}
		var from, to time.Time
		var err error
		if r.Vacation.FromDate != "" {
			if from, err = time.Parse(time.DateOnly, r.Vacation.FromDate); err != nil {
				v["vacation.fromDate"] = "Ungültiges Datum."
			}
		}
		if r.Vacation.ToDate != "" {
			if to, err = time.Parse(time.DateOnly, r.Vacation.ToDate); err != nil {
				v["vacation.toDate"] = "Ungültiges Datum."
			} else if !from.IsZero() && to.Before(from) {
				v["vacation.toDate"] = "Das Ende liegt vor dem Beginn."
			}
		}
	}
	var to []string
	for _, addr := range r.Forward.To {
		addr = strings.TrimSpace(addr)
		if addr == "" {
			continue
		}
		parsed, err := mail.ParseAddress(addr)
		if err != nil || parsed.Address != addr {
			v["forward.to"] = "Ungültige E-Mail-Adresse: " + addr
			continue
		}
		to = append(to, strings.ToLower(addr))
	}
	r.Forward.To = to
	if r.Forward.Enabled && len(to) == 0 {
		v["forward.to"] = "Bitte mindestens eine Zieladresse angeben."
	}
	if len(to) > 5 {
		v["forward.to"] = "Höchstens fünf Zieladressen."
	}
	if r.Forward.To == nil {
		r.Forward.To = []string{}
	}
	if len(v) > 0 {
		return v
	}
	return nil
}

// sieveQuote setzt einen Text als Sieve-String (RFC 5228, Abschnitt 2.4.2).
func sieveQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// SieveScript erzeugt das Skript; leer, wenn keine Regel aktiv ist.
func (r MailRules) SieveScript(own string) string {
	if !r.Vacation.Enabled && !r.Forward.Enabled {
		return ""
	}
	req := []string{}
	var body strings.Builder
	if r.Vacation.Enabled {
		req = append(req, `"vacation"`)
		var conds []string
		if r.Vacation.FromDate != "" || r.Vacation.ToDate != "" {
			req = append(req, `"date"`, `"relational"`)
			if r.Vacation.FromDate != "" {
				conds = append(conds, `currentdate :value "ge" "date" `+sieveQuote(r.Vacation.FromDate))
			}
			if r.Vacation.ToDate != "" {
				conds = append(conds, `currentdate :value "le" "date" `+sieveQuote(r.Vacation.ToDate))
			}
		}
		subject := r.Vacation.Subject
		if subject == "" {
			subject = "Abwesenheitsnotiz"
		}
		action := `vacation :days 1 :subject ` + sieveQuote(subject) + ` :from ` + sieveQuote(own) + ` ` + sieveQuote(r.Vacation.Text) + ";\n"
		if len(conds) > 0 {
			fmt.Fprintf(&body, "if allof(%s) {\n  %s}\n", strings.Join(conds, ", "), action)
		} else {
			body.WriteString(action)
		}
	}
	if r.Forward.Enabled {
		if r.Forward.KeepCopy {
			req = append(req, `"copy"`)
		}
		for _, to := range r.Forward.To {
			if r.Forward.KeepCopy {
				body.WriteString("redirect :copy " + sieveQuote(to) + ";\n")
			} else {
				body.WriteString("redirect " + sieveQuote(to) + ";\n")
			}
		}
	}
	return "# Von Manduo verwaltet: Abwesenheitsnotiz und Weiterleitung. Änderungen hier werden überschrieben.\nrequire [" +
		strings.Join(req, ", ") + "];\n" + body.String()
}

// GetMailRules liefert den gespeicherten Stand der Regeln eines Postfachs.
func GetMailRules(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (MailRules, error) {
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT mail_rules FROM customer_stalwart_mailboxes WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return MailRules{}, customers.ErrNotFound
	}
	if err != nil {
		return MailRules{}, err
	}
	var r MailRules
	_ = json.Unmarshal(raw, &r)
	if r.Forward.To == nil {
		r.Forward.To = []string{}
	}
	return r, nil
}

// SaveMailRules schreibt Abwesenheitsnotiz und Weiterleitung als Sieve-Skript nach Stalwart und
// aktiviert es; ohne aktive Regel wird das Skript entfernt.
func SaveMailRules(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, id uuid.UUID, in MailRules) (MailRules, error) {
	if err := in.validate(); err != nil {
		return MailRules{}, err
	}
	var m Mailbox
	err := tx.QueryRow(ctx, `SELECT email, principal_name, status FROM customer_stalwart_mailboxes WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
		a.TenantID, id).Scan(&m.Email, &m.PrincipalName, &m.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return MailRules{}, customers.ErrNotFound
	}
	if err != nil {
		return MailRules{}, err
	}
	cli, err := loadClient(ctx, tx, a, box)
	if err != nil {
		return MailRules{}, err
	}
	if cli == nil {
		return MailRules{}, customers.ValidationError{"mailbox": "Stalwart ist noch nicht verbunden."}
	}
	account, err := cli.mailboxAccount(ctx, m)
	if err != nil {
		return MailRules{}, customers.ValidationError{"mailbox": "Das Postfach ist in Stalwart nicht erreichbar."}
	}
	if err := cli.writeSieve(ctx, account.ID, in.SieveScript(m.Email)); err != nil {
		return MailRules{}, customers.ValidationError{"mailbox": "Stalwart hat die Regeln nicht übernommen: " + err.Error()}
	}
	raw, _ := json.Marshal(in)
	if _, err := tx.Exec(ctx, `UPDATE customer_stalwart_mailboxes SET mail_rules = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, raw); err != nil {
		return MailRules{}, err
	}
	_ = database.Audit(ctx, tx, a, "stalwart.mail_rules_saved", "stalwart_mailbox", id)
	return in, nil
}

type sieveScript struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IsActive bool   `json:"isActive"`
}

// writeSieve legt das Manduo-Skript an oder ersetzt es (JMAP for Sieve, RFC 9661). Ein leeres
// Skript entfernt es.
func (c *apiClient) writeSieve(ctx context.Context, account, script string) error {
	res, _, err := c.callJMAP(ctx, [][]any{{"SieveScript/get", map[string]any{"accountId": account, "properties": []string{"id", "name", "isActive"}}, "list"}}, sieveCapability)
	if err != nil {
		return err
	}
	var list struct{ List []sieveScript }
	if err := decodeJMAPResult(res, "list", "SieveScript/get", &list); err != nil {
		return errors.New("Sieve wird nicht unterstützt")
	}
	var existing *sieveScript
	for i := range list.List {
		if list.List[i].Name == sieveScriptName {
			existing = &list.List[i]
		}
	}
	if script == "" {
		if existing == nil {
			return nil
		}
		// Ein aktives Skript lässt sich erst nach dem Deaktivieren löschen.
		if existing.IsActive {
			if err := c.sieveSet(ctx, map[string]any{"accountId": account, "onSuccessDeactivateScript": true}); err != nil {
				return err
			}
		}
		return c.sieveSet(ctx, map[string]any{"accountId": account, "destroy": []string{existing.ID}})
	}
	blob, err := c.uploadBlob(ctx, account, "application/sieve", []byte(script))
	if err != nil {
		return err
	}
	args := map[string]any{"accountId": account}
	if existing != nil {
		args["update"] = map[string]any{existing.ID: map[string]any{"blobId": blob}}
		args["onSuccessActivateScript"] = existing.ID
	} else {
		args["create"] = map[string]any{"s": map[string]any{"name": sieveScriptName, "blobId": blob}}
		args["onSuccessActivateScript"] = "#s"
	}
	return c.sieveSet(ctx, args)
}

func (c *apiClient) sieveSet(ctx context.Context, args map[string]any) error {
	res, _, err := c.callJMAP(ctx, [][]any{{"SieveScript/set", args, "set"}}, sieveCapability)
	if err != nil {
		return err
	}
	var out struct {
		NotCreated   map[string]struct{ Description string }
		NotUpdated   map[string]struct{ Description string }
		NotDestroyed map[string]struct{ Description string }
	}
	if err := decodeJMAPResult(res, "set", "SieveScript/set", &out); err != nil {
		return errors.New("ungültige Antwort")
	}
	for _, m := range []map[string]struct{ Description string }{out.NotCreated, out.NotUpdated, out.NotDestroyed} {
		for _, e := range m {
			if e.Description != "" {
				return errors.New(e.Description)
			}
			return errors.New("Skript abgelehnt")
		}
	}
	return nil
}

// uploadBlob lädt Daten über die Upload-URL der JMAP-Session hoch und liefert die Blob-ID.
func (c *apiClient) uploadBlob(ctx context.Context, account, contentType string, data []byte) (string, error) {
	status, raw, err := c.do(ctx, http.MethodGet, "/jmap/session", nil)
	if err != nil || status != http.StatusOK {
		return "", errors.New("JMAP-Session nicht erreichbar")
	}
	var session struct {
		UploadURL string `json:"uploadUrl"`
	}
	if json.Unmarshal(raw, &session) != nil || !strings.Contains(session.UploadURL, "{accountId}") {
		return "", errors.New("keine Upload-Adresse")
	}
	target, err := url.Parse(strings.ReplaceAll(session.UploadURL, "{accountId}", url.PathEscape(account)))
	base, berr := url.Parse(c.baseURL)
	// Zugangsdaten nur an den eingerichteten Stalwart-Server senden.
	if err != nil || berr != nil || target.Scheme != base.Scheme || target.Host != base.Host {
		return "", errors.New("Upload-Adresse zeigt auf einen anderen Server")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", contentType)
	c.authorize(req)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var out struct {
		BlobID string `json:"blobId"`
	}
	if resp.StatusCode/100 != 2 || json.Unmarshal(body, &out) != nil || out.BlobID == "" {
		return "", fmt.Errorf("Upload fehlgeschlagen (HTTP %d)", resp.StatusCode)
	}
	return out.BlobID, nil
}
