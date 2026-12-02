//go:build manduodev

package main

import (
	"context"
	"errors"
	"os"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/identity"
)

const devUsage = "|link-dev-identity <dev-subject> <oidc-subject>"

func runDevelopmentCommand(ctx context.Context, args []string) (bool, error) {
	if len(args) == 3 && args[0] == "link-dev-identity" {
		return true, linkDevIdentity(ctx, args[1], args[2])
	}
	return false, nil
}

func newDevAuthenticator() (identity.Authenticator, error) {
	return identity.Dev{}, nil
}

// Die Zuordnung ist ein expliziter lokaler Vorgang mit überprüftem OIDC-Subject.
func linkDevIdentity(ctx context.Context, devSubject, oidcSubject string) error {
	issuer := os.Getenv("OIDC_ISSUER")
	if os.Getenv("MANDUO_ENV") != "development" || issuer == "" || issuer == "dev" || devSubject == "" || oidcSubject == "" {
		return errors.New("local development, OIDC_ISSUER and both subjects are required")
	}
	dsn := os.Getenv("MANDUO_OWNER_DATABASE_URL")
	if dsn == "" {
		return errors.New("MANDUO_OWNER_DATABASE_URL is required")
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	tag, err := conn.Exec(ctx, `
INSERT INTO identities (issuer, subject, user_id)
SELECT $1, $2, user_id FROM identities WHERE issuer = 'dev' AND subject = $3
ON CONFLICT (issuer, subject) DO UPDATE SET user_id = excluded.user_id
WHERE identities.user_id = excluded.user_id`, issuer, oidcSubject, devSubject)
	if err == nil && tag.RowsAffected() != 1 {
		return errors.New("development identity missing or OIDC identity already assigned to a different user")
	}
	return err
}
