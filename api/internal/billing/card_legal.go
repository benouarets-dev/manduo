package billing

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

type CardLegalInput struct {
	PrivacyNotice string `json:"privacyNotice"`
	Terms         string `json:"terms"`
}

type CardLegalPatch struct {
	PrivacyNotice *string `json:"privacyNotice"`
	Terms         *string `json:"terms"`
}

type CardLegal struct {
	Revision *uuid.UUID `json:"revision"`
	CardLegalInput
}

func GetCardLegal(ctx context.Context, tx pgx.Tx, a database.Actor) (CardLegal, error) {
	var legal CardLegal
	err := tx.QueryRow(ctx, `
SELECT revision, privacy_notice, terms FROM payment_card_legal WHERE tenant_id=$1`, a.TenantID).
		Scan(&legal.Revision, &legal.PrivacyNotice, &legal.Terms)
	if errors.Is(err, pgx.ErrNoRows) {
		return CardLegal{}, nil
	}
	return legal, err
}

func SaveCardLegal(ctx context.Context, tx pgx.Tx, a database.Actor, in CardLegalInput) (CardLegal, error) {
	return UpdateCardLegal(ctx, tx, a, CardLegalPatch{PrivacyNotice: &in.PrivacyNotice, Terms: &in.Terms})
}

func UpdateCardLegal(ctx context.Context, tx pgx.Tx, a database.Actor, in CardLegalPatch) (CardLegal, error) {
	fields := customers.ValidationError{}
	if in.Terms == nil && in.PrivacyNotice == nil {
		return CardLegal{}, customers.ValidationError{"terms": "Bitte übermittle einen Rechtstext."}
	}
	if in.Terms != nil {
		terms := strings.TrimSpace(*in.Terms)
		in.Terms = &terms
		if terms == "" {
			fields["terms"] = "Bitte hinterlege die Geschäftsbedingungen."
		} else if utf8.RuneCountInString(terms) > 20000 {
			fields["terms"] = "Bitte verwende höchstens 20.000 Zeichen."
		}
	}
	if in.PrivacyNotice != nil {
		notice := strings.TrimSpace(*in.PrivacyNotice)
		in.PrivacyNotice = &notice
		if utf8.RuneCountInString(notice) > 20000 {
			fields["privacyNotice"] = "Bitte verwende höchstens 20.000 Zeichen."
		}
	}
	if len(fields) > 0 {
		return CardLegal{}, fields
	}

	revision := uuid.New()
	var legal CardLegal
	err := tx.QueryRow(ctx, `
INSERT INTO payment_card_legal (tenant_id, revision, privacy_notice, terms)
VALUES ($1,$2,COALESCE($3,''),COALESCE($4,''))
ON CONFLICT (tenant_id) DO UPDATE SET
  revision = CASE WHEN ($3 IS NOT NULL AND $3 IS DISTINCT FROM payment_card_legal.privacy_notice)
                    OR ($4 IS NOT NULL AND $4 IS DISTINCT FROM payment_card_legal.terms)
                  THEN excluded.revision ELSE payment_card_legal.revision END,
  privacy_notice = COALESCE($3,payment_card_legal.privacy_notice),
  terms = COALESCE($4,payment_card_legal.terms)
RETURNING revision, privacy_notice, terms`, a.TenantID, revision, in.PrivacyNotice, in.Terms).
		Scan(&legal.Revision, &legal.PrivacyNotice, &legal.Terms)
	if err != nil {
		return CardLegal{}, err
	}
	if *legal.Revision == revision {
		err = database.Audit(ctx, tx, a, "payment_card.legal_updated", "payment_card_legal", revision)
	}
	return legal, err
}
