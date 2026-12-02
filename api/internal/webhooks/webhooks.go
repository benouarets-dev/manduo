// Package webhooks verwaltet signierte ausgehende Webhooks und Zustellprotokolle.
package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

const SecretPrefix = "whsec_"

var ValidEvents = []string{
	"customer.created",
	"request.created",
	"ticket.created",
	"ticket.replied",
	"quote.accepted",
	"invoice.created",
	"invoice.paid",
	"project.created",
	"booking.created",
	"booking.rescheduled",
	"booking.cancelled",
	"form.submitted",
	"cms_entry.published",
	"test.ping",
}

type Input struct {
	Name   string   `json:"name"`
	URL    string   `json:"url"`
	Events []string `json:"events"`
}

type Webhook struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Events    []string  `json:"events"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"createdAt"`
}

type Created struct {
	Webhook Webhook `json:"webhook"`
	Secret  string  `json:"secret"`
}

type Delivery struct {
	ID             uuid.UUID  `json:"id"`
	WebhookID      uuid.UUID  `json:"webhookId"`
	Event          string     `json:"event"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	ResponseStatus *int       `json:"responseStatus"`
	Error          *string    `json:"error"`
	DeliveredAt    *time.Time `json:"deliveredAt"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// Sign erzeugt den X-Manduo-Signature-Header im Format t=<unix>,v1=<hmac-sha256-hex>.
func Sign(secret string, ts int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(fmt.Appendf(nil, "%d.", ts))
	mac.Write(body)
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

// Verify prüft einen X-Manduo-Signature-Header zeitkonstant.
func Verify(secret, header string, body []byte, now time.Time, maxAge time.Duration) bool {
	var ts int64
	var sig string
	for part := range strings.SplitSeq(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		if k == "t" {
			ts, _ = strconv.ParseInt(v, 10, 64)
		} else if k == "v1" {
			sig = v
		}
	}
	if ts == 0 || sig == "" {
		return false
	}
	diff := now.Unix() - ts
	if diff < 0 {
		diff = -diff
	}
	if maxAge > 0 && time.Duration(diff)*time.Second > maxAge {
		return false
	}
	expected := Sign(secret, ts, body)
	_, expectedSig, _ := strings.Cut(expected, "v1=")
	return hmac.Equal([]byte(sig), []byte(expectedSig))
}

func List(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Webhook, error) {
	rows, err := tx.Query(ctx, `
SELECT id, name, url, events, active, created_at
FROM webhooks
WHERE tenant_id = $1
ORDER BY created_at DESC, id DESC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (w Webhook, err error) {
		err = row.Scan(&w.ID, &w.Name, &w.URL, &w.Events, &w.Active, &w.CreatedAt)
		return w, err
	})
	if items == nil {
		items = []Webhook{}
	}
	return items, err
}

func Create(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, sender *Sender, in Input) (Created, error) {
	v := customers.ValidationError{}
	in.Name = strings.TrimSpace(in.Name)
	in.URL = strings.TrimSpace(in.URL)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 {
		v["name"] = "Bezeichnung erforderlich (max. 100 Zeichen)."
	}
	if !sender.validURL(in.URL) {
		v["url"] = "Gib eine gültige HTTPS-Zieladresse an."
	}
	cleanEvents := make([]string, 0, len(in.Events))
	for _, ev := range in.Events {
		ev = strings.TrimSpace(ev)
		if !slices.Contains(ValidEvents, ev) {
			v["events"] = "Unbekanntes Ereignis."
			break
		}
		if !slices.Contains(cleanEvents, ev) {
			cleanEvents = append(cleanEvents, ev)
		}
	}
	if len(cleanEvents) == 0 && v["events"] == "" {
		v["events"] = "Mindestens ein Ereignis auswählen."
	}
	if len(v) > 0 {
		return Created{}, v
	}

	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return Created{}, err
	}
	secret := SecretPrefix + hex.EncodeToString(raw)
	encrypted := []byte(secret)
	if box != nil {
		encrypted = box.Seal(secret, a.TenantID.String())
	}

	var w Webhook
	err := tx.QueryRow(ctx, `
INSERT INTO webhooks (tenant_id, name, url, secret_encrypted, events)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, name, url, events, active, created_at`,
		a.TenantID, in.Name, in.URL, encrypted, cleanEvents).
		Scan(&w.ID, &w.Name, &w.URL, &w.Events, &w.Active, &w.CreatedAt)
	if err != nil {
		return Created{}, err
	}
	if err := database.Audit(ctx, tx, a, "webhook.created", "webhook", w.ID); err != nil {
		return Created{}, err
	}
	return Created{Webhook: w, Secret: secret}, nil
}

func Toggle(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Webhook, error) {
	var w Webhook
	err := tx.QueryRow(ctx, `
UPDATE webhooks SET active = NOT active
WHERE tenant_id = $1 AND id = $2
RETURNING id, name, url, events, active, created_at`, a.TenantID, id).
		Scan(&w.ID, &w.Name, &w.URL, &w.Events, &w.Active, &w.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Webhook{}, customers.ErrNotFound
	}
	if err != nil {
		return Webhook{}, err
	}
	if err := database.Audit(ctx, tx, a, "webhook.toggled", "webhook", w.ID); err != nil {
		return Webhook{}, err
	}
	return w, nil
}

func Delete(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Webhook, error) {
	var w Webhook
	err := tx.QueryRow(ctx, `
DELETE FROM webhooks
WHERE tenant_id = $1 AND id = $2
RETURNING id, name, url, events, active, created_at`, a.TenantID, id).
		Scan(&w.ID, &w.Name, &w.URL, &w.Events, &w.Active, &w.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Webhook{}, customers.ErrNotFound
	}
	if err != nil {
		return Webhook{}, err
	}
	if err := database.Audit(ctx, tx, a, "webhook.deleted", "webhook", w.ID); err != nil {
		return Webhook{}, err
	}
	return w, nil
}

func ListDeliveries(ctx context.Context, tx pgx.Tx, a database.Actor, webhookID uuid.UUID) ([]Delivery, error) {
	rows, err := tx.Query(ctx, `
SELECT id, webhook_id, event, status, attempts, response_status, error, delivered_at, created_at
FROM webhook_deliveries
WHERE tenant_id = $1 AND webhook_id = $2
ORDER BY created_at DESC, id DESC
LIMIT 50`, a.TenantID, webhookID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (d Delivery, err error) {
		err = row.Scan(&d.ID, &d.WebhookID, &d.Event, &d.Status, &d.Attempts, &d.ResponseStatus, &d.Error, &d.DeliveredAt, &d.CreatedAt)
		return d, err
	})
	if items == nil {
		items = []Delivery{}
	}
	return items, err
}

// SendTest sendet sofort ein signiertes test.ping-Ereignis und protokolliert das Ergebnis.
func SendTest(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, webhookID uuid.UUID, sender *Sender) (Delivery, error) {
	var (
		targetURL string
		encSecret []byte
	)
	err := tx.QueryRow(ctx, `SELECT url, secret_encrypted FROM webhooks WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, webhookID).Scan(&targetURL, &encSecret)
	if errors.Is(err, pgx.ErrNoRows) {
		return Delivery{}, customers.ErrNotFound
	}
	if err != nil {
		return Delivery{}, err
	}
	secret := string(encSecret)
	if box != nil {
		secret, err = box.Open(encSecret, a.TenantID.String())
		if err != nil {
			return Delivery{}, err
		}
	}

	now := time.Now().UTC()
	deliveryID, err := uuid.NewV7()
	if err != nil {
		return Delivery{}, err
	}
	payloadObj := map[string]any{
		"deliveryId": deliveryID,
		"event":      "test.ping",
		"tenantId":   a.TenantID.String(),
		"timestamp":  now.Format(time.RFC3339),
	}
	body, _ := json.Marshal(payloadObj)

	_, err = tx.Exec(ctx, `
INSERT INTO webhook_deliveries (tenant_id, webhook_id, event, payload, status, attempts, id)
VALUES ($1, $2, 'test.ping', $3, 'pending', 0, $4)`, a.TenantID, webhookID, body, deliveryID)
	if err != nil {
		return Delivery{}, err
	}

	out := sender.send(ctx, targetURL, "test.ping", secret, deliveryID, body)
	status := "failed"
	var delivered *time.Time
	if out.message == nil {
		status = "delivered"
		t := time.Now().UTC()
		delivered = &t
	}

	var d Delivery
	err = tx.QueryRow(ctx, `
UPDATE webhook_deliveries
SET status = $3, attempts = attempts + 1, response_status = $4, error = $5, delivered_at = $6, next_attempt_at = $7
WHERE tenant_id = $1 AND id = $2
RETURNING id, webhook_id, event, status, attempts, response_status, error, delivered_at, created_at`,
		a.TenantID, deliveryID, status, out.code, out.message, delivered, now).
		Scan(&d.ID, &d.WebhookID, &d.Event, &d.Status, &d.Attempts, &d.ResponseStatus, &d.Error, &d.DeliveredAt, &d.CreatedAt)
	return d, err
}
