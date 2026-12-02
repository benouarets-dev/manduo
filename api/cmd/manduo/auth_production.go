//go:build !manduodev

package main

import (
	"context"
	"errors"

	"github.com/benouarets-dev/manduo/api/internal/identity"
)

const devUsage = ""

func runDevelopmentCommand(context.Context, []string) (bool, error) {
	return false, nil
}

func newDevAuthenticator() (identity.Authenticator, error) {
	return nil, errors.New("development authentication is not available in this build")
}
