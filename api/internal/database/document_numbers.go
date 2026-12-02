package database

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const DocumentNumberLimit = 120

var (
	ErrDocumentNumberTaken   = errors.New("document number already issued")
	ErrDocumentNumberInvalid = errors.New("invalid document number")
)

func ValidDocumentNumber(number string) bool {
	return utf8.RuneCountInString(number) <= DocumentNumberLimit &&
		strings.IndexFunc(number, unicode.IsControl) < 0
}

func documentNumberTaken(ctx context.Context, tx pgx.Tx, a Actor, quote bool, number string) (bool, error) {
	query := `SELECT EXISTS (SELECT 1 FROM invoices WHERE tenant_id = $1 AND issuer = 'manduo'
		AND kind = 'invoice' AND (lower(number) = lower($2) OR lower(external_id) = lower($2)))`
	if quote {
		query = `SELECT EXISTS (SELECT 1 FROM quotes WHERE tenant_id = $1 AND lower(number) = lower($2))`
	}
	var taken bool
	err := tx.QueryRow(ctx, query, a.TenantID, number).Scan(&taken)
	return taken, err
}

// IssueDocumentNumber serialisiert die Vergabe innerhalb des Nummernbestands.
// Bei automatischer Vergabe werden früher manuell vergebene Nummern übersprungen.
func IssueDocumentNumber(ctx context.Context, tx pgx.Tx, a Actor, quote bool, prefix, override string) (string, error) {
	namespace := ":native-invoices"
	if quote {
		namespace = ":native-quotes"
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, a.TenantID.String()+namespace); err != nil {
		return "", err
	}
	override = strings.TrimSpace(override)
	if !ValidDocumentNumber(override) {
		return "", ErrDocumentNumberInvalid
	}
	for {
		number := override
		if number == "" {
			var err error
			if !quote && prefix != "RE" && prefix != "GS" && prefix != "ST" {
				var configured bool
				number, configured, err = NumberIfConfigured(ctx, tx, a, "invoice")
				if err != nil {
					return "", err
				}
				if !configured {
					number, err = Number(ctx, tx, a, prefix)
				}
			} else {
				number, err = Number(ctx, tx, a, prefix)
			}
			if err != nil {
				return "", err
			}
		}
		taken, err := documentNumberTaken(ctx, tx, a, quote, number)
		if err != nil {
			return "", err
		}
		if !taken {
			return number, nil
		}
		if override != "" {
			return "", ErrDocumentNumberTaken
		}
	}
}
