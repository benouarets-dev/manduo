package billing

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
)

type CardSetupInput struct {
	Provider            string     `json:"provider"`
	ReturnOrigin        string     `json:"returnOrigin"`
	Consent             bool       `json:"consent"`
	LegalRevision       *uuid.UUID `json:"legalRevision"`
	TermsAccepted       bool       `json:"termsAccepted"`
	PrivacyAcknowledged bool       `json:"privacyAcknowledged"`
	ReplaceCardID       *uuid.UUID `json:"replaceCardId"`
}

type CardSetupResult struct {
	CheckoutURL string `json:"checkoutUrl"`
}

type PortalCard struct {
	ID       uuid.UUID `json:"id"`
	Provider string    `json:"provider"`
	Brand    string    `json:"brand"`
	LastFour string    `json:"lastFour"`
}

type PortalCardMethods struct {
	Providers []string    `json:"providers"`
	Card      *PortalCard `json:"card"`
	PendingID *uuid.UUID  `json:"pendingId"`
	Legal     CardLegal   `json:"legal"`
}

func GetPortalCardMethods(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box) (PortalCardMethods, error) {
	items, err := ListPaymentProviders(ctx, tx, a)
	out := PortalCardMethods{Providers: make([]string, 0, len(items))}
	if err != nil {
		return out, err
	}
	for _, item := range items {
		out.Providers = append(out.Providers, item.Provider)
	}
	if len(out.Providers) == 0 {
		return out, nil
	}

	out.Legal, err = GetCardLegal(ctx, tx, a)
	if err != nil {
		return out, err
	}

	rows, err := tx.Query(ctx, `
SELECT c.id, c.provider, c.brand, c.last_four, c.status
FROM customer_payment_cards c
JOIN payment_providers p ON p.tenant_id=c.tenant_id AND p.provider=c.provider AND p.revision=c.provider_revision AND p.active
WHERE c.tenant_id=$1 AND c.customer_id=$2 AND (c.status='active' OR
      (c.status='pending' AND c.consented_at > now() - interval '24 hours'))
ORDER BY c.consented_at DESC`, a.TenantID, a.CustomerID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var c PortalCard
		var status string
		if err := rows.Scan(&c.ID, &c.Provider, &c.Brand, &c.LastFour, &status); err != nil {
			return out, err
		}
		if status == "active" {
			out.Card = &c
		} else if out.PendingID == nil {
			out.PendingID = &c.ID
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if out.Card != nil && out.Card.Provider == "mollie" {
		if out.Card.Brand == "" && out.Card.LastFour == "" {
			refreshMollieCardDetails(ctx, tx, a, box, out.Card)
		}
		if p, err := loadCardProvider(ctx, tx, a, box, "mollie"); err == nil && strings.HasPrefix(p.key, "test_") {
			out.Card.Brand = mollieTestCardBrand(out.Card.LastFour)
		}
	}
	return out, nil
}

func refreshMollieCardDetails(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, card *PortalCard) {
	var setup cardSetup
	var mandate string
	var revision uuid.UUID
	err := tx.QueryRow(ctx, `
SELECT provider_customer, provider_setup, provider_method, provider_revision
FROM customer_payment_cards
WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 AND status='active'`, a.TenantID, a.CustomerID, card.ID).
		Scan(&setup.customer, &setup.id, &mandate, &revision)
	if err != nil || !providerID.MatchString(mandate) {
		return
	}
	p, err := loadCardProvider(ctx, tx, a, box, "mollie")
	if err != nil || p.revision != revision {
		return
	}
	requestCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	m, err := hostedCards.getMollieCardMandate(requestCtx, p, setup.customer, mandate)
	if err != nil {
		return
	}
	method := mollieCardMethod(m.ID, m.Details)
	if method.brand == "" && method.lastFour == "" {
		method, err = hostedCards.confirmMollieSetup(requestCtx, p, setup)
		if err != nil || method.id != mandate {
			return
		}
	}
	if method.brand == "" && method.lastFour == "" {
		return
	}
	tag, err := tx.Exec(ctx, `
UPDATE customer_payment_cards SET brand=$4,last_four=$5
WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 AND status='active'`,
		a.TenantID, a.CustomerID, card.ID, method.brand, method.lastFour)
	if err == nil && tag.RowsAffected() != 0 {
		card.Brand, card.LastFour = method.brand, method.lastFour
	}
}
func loadCardProvider(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, name string) (cardProvider, error) {
	p := cardProvider{name: name}
	var encrypted []byte
	err := tx.QueryRow(ctx, `
SELECT account_id, api_key_encrypted, revision FROM payment_providers
WHERE tenant_id=$1 AND provider=$2 AND active FOR SHARE`, a.TenantID, name).
		Scan(&p.account, &encrypted, &p.revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrPaymentProviderMissing
	}
	if err != nil {
		return p, err
	}
	p.key, err = box.Open(encrypted, a.TenantID.String())
	if err != nil {
		return p, ErrCardProvider
	}
	return p, nil
}

func lockCustomerCards(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "cards/"+a.TenantID.String()+"/"+a.CustomerID.String())
	return err
}

func portalPaymentOrigin(ctx context.Context, tx pgx.Tx, a database.Actor, raw, slug string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") || u.Opaque != "" {
		return nil, customers.ValidationError{"returnOrigin": "Ungültige Portaladresse."}
	}
	host := strings.ToLower(u.Hostname())
	dev := os.Getenv("MANDUO_ENV") == "development"
	base := strings.ToLower(os.Getenv("MANDUO_BASE_HOST"))
	if base == "" {
		if root, err := url.Parse(os.Getenv("APP_ORIGIN")); err == nil {
			base = strings.ToLower(root.Hostname())
		}
	}
	if base == "" {
		base = "manduo.app"
	}
	local := dev && host == slug+".localhost"
	validHTTPS := u.Scheme == "https" && (u.Port() == "" || u.Port() == "443")
	if validHTTPS && host != slug+"."+base {
		resolved, err := customers.ResolvePortalHost(ctx, tx, host)
		if err != nil && !errors.Is(err, customers.ErrNotFound) {
			return nil, err
		}
		validHTTPS = resolved.TenantID == a.TenantID
	}
	if !validHTTPS && !(u.Scheme == "http" && local) {
		return nil, customers.ValidationError{"returnOrigin": "Ungültige Portaladresse."}
	}
	return u, nil
}

func cardReturnURL(ctx context.Context, tx pgx.Tx, a database.Actor, raw, slug string, id uuid.UUID) (string, error) {
	u, err := portalPaymentOrigin(ctx, tx, a, raw, slug)
	if err != nil {
		return "", err
	}
	u.Path = "/billing/payment-method/return"
	u.RawQuery = url.Values{"einrichtung": {id.String()}}.Encode()
	return u.String(), nil
}

func StartPortalCardSetup(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, in CardSetupInput) (CardSetupResult, error) {
	if !in.Consent {
		return CardSetupResult{}, customers.ValidationError{"consent": "Bitte bestätige die automatische Zahlung künftiger Abonnementrechnungen."}
	}
	if !validPaymentProvider(in.Provider) {
		return CardSetupResult{}, customers.ValidationError{"provider": "Bitte wähle einen aktiven Zahlungsanbieter."}
	}
	if err := lockCustomerCards(ctx, tx, a); err != nil {
		return CardSetupResult{}, err
	}
	var current uuid.UUID
	err := tx.QueryRow(ctx, `
SELECT c.id FROM customer_payment_cards c
JOIN payment_providers p ON p.tenant_id=c.tenant_id AND p.provider=c.provider AND p.revision=c.provider_revision AND p.active
WHERE c.tenant_id=$1 AND c.customer_id=$2 AND c.status='active'`,
		a.TenantID, a.CustomerID).Scan(&current)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return CardSetupResult{}, err
	}
	if (current != uuid.Nil && (in.ReplaceCardID == nil || *in.ReplaceCardID != current)) ||
		(current == uuid.Nil && in.ReplaceCardID != nil) {
		return CardSetupResult{}, ErrCardReplacementChanged
	}
	p, err := loadCardProvider(ctx, tx, a, box, in.Provider)
	if err != nil {
		return CardSetupResult{}, err
	}
	var slug, name string
	if err := tx.QueryRow(ctx, `
SELECT t.slug, c.display_name FROM tenants t JOIN customers c ON c.tenant_id=t.id
WHERE t.id=$1 AND c.id=$2 AND c.archived_at IS NULL`, a.TenantID, a.CustomerID).
		Scan(&slug, &name); err != nil {
		return CardSetupResult{}, err
	}
	id := uuid.New()
	callback, err := cardReturnURL(ctx, tx, a, in.ReturnOrigin, slug, id)
	if err != nil {
		return CardSetupResult{}, err
	}
	legal, err := GetCardLegal(ctx, tx, a)
	if err != nil {
		return CardSetupResult{}, err
	}
	if legal.Revision == nil || legal.Terms == "" {
		return CardSetupResult{}, customers.ValidationError{"legalRevision": "Die Geschäftsbedingungen für Kartenzahlungen sind noch nicht hinterlegt."}
	}
	if in.LegalRevision == nil || *in.LegalRevision != *legal.Revision {
		return CardSetupResult{}, customers.ValidationError{"legalRevision": "Bitte lade die Seite neu und prüfe die aktuellen Geschäftsbedingungen und Datenschutzhinweise."}
	}
	if !in.TermsAccepted || !in.PrivacyAcknowledged {
		return CardSetupResult{}, customers.ValidationError{"termsAccepted": "Bitte akzeptiere die Geschäftsbedingungen und bestätige den Datenschutzhinweis."}
	}

	requestCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	setup, err := hostedCards.beginSetup(requestCtx, p, id, name, callback)
	if err != nil {
		return CardSetupResult{}, ErrCardProvider
	}
	_, err = tx.Exec(ctx, `
UPDATE customer_payment_cards SET status='retired'
WHERE tenant_id=$1 AND customer_id=$2 AND status='pending'`, a.TenantID, a.CustomerID)
	if err != nil {
		return CardSetupResult{}, err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO customer_payment_cards (tenant_id,customer_id,id,provider,provider_revision,provider_customer,provider_setup,legal_snapshot)
VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, a.TenantID, a.CustomerID, id, p.name, p.revision, setup.customer, setup.id, legal)
	if err != nil {
		return CardSetupResult{}, err
	}
	return CardSetupResult{CheckoutURL: setup.checkout}, database.Audit(ctx, tx, a, "payment_card.setup_started", "payment_card", id)
}

func ConfirmPortalCardSetup(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, id uuid.UUID) error {
	if err := lockCustomerCards(ctx, tx, a); err != nil {
		return err
	}
	var setup cardSetup
	var provider, status string
	var revision uuid.UUID
	err := tx.QueryRow(ctx, `
SELECT provider, provider_revision, provider_customer, provider_setup, status
FROM customer_payment_cards
WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 AND
(status='active' OR (status='pending' AND consented_at > now() - interval '24 hours'))`,
		a.TenantID, a.CustomerID, id).Scan(&provider, &revision, &setup.customer, &setup.id, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	p, err := loadCardProvider(ctx, tx, a, box, provider)
	if err != nil {
		return err
	}
	if p.revision != revision {
		return ErrPaymentProviderMissing
	}
	if status == "active" {
		return nil
	}
	requestCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	method, err := hostedCards.confirmSetup(requestCtx, p, setup)
	if errors.Is(err, ErrCardPending) {
		return err
	}
	if err != nil {
		return ErrCardProvider
	}
	if _, err := tx.Exec(ctx, `
UPDATE customer_payment_cards SET status='retired'
WHERE tenant_id=$1 AND customer_id=$2 AND status='active'`, a.TenantID, a.CustomerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
UPDATE customer_payment_cards SET status='active', provider_method=$4, brand=$5, last_four=$6
WHERE tenant_id=$1 AND customer_id=$2 AND id=$3`, a.TenantID, a.CustomerID, id, method.id, method.brand, method.lastFour); err != nil {
		return err
	}
	return database.Audit(ctx, tx, a, "payment_card.activated", "payment_card", id)
}

func RemovePortalCards(ctx context.Context, tx pgx.Tx, a database.Actor) error {
	if err := lockCustomerCards(ctx, tx, a); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
UPDATE customer_payment_cards SET status='retired'
WHERE tenant_id=$1 AND customer_id=$2 AND status IN ('active','pending')`, a.TenantID, a.CustomerID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return database.Audit(ctx, tx, a, "payment_card.removed", "customer", a.CustomerID)
}
