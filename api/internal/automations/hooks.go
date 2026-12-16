package automations

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/pkg/flows"
)

// ErrSignature meldet eine fehlende oder falsche Signatur eines eingehenden Webhooks.
var ErrSignature = errors.New("invalid automation signature")

// Hook ist eine eingehende Anfrage an /v1/automations/hooks/{token}.
type Hook struct {
	Token   string
	Method  string
	Body    []byte
	Header  http.Header
	Query   map[string][]string
	Address string
}

var skippedHeaders = map[string]bool{"authorization": true, "cookie": true, "x-manduo-identity": true,
	"x-forwarded-for": true, "forwarded": true, "proxy-authorization": true}

// Receive startet einen Lauf für einen aktiven Webhook-Flow.
func (s *Service) Receive(ctx context.Context, pool *pgxpool.Pool, h Hook) (uuid.UUID, error) {
	if !strings.HasPrefix(h.Token, HookTokenPrefix) || len(h.Token) < 20 || len(h.Token) > 100 {
		return uuid.Nil, customers.ErrNotFound
	}
	var runID uuid.UUID
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.automation_hook_hash', $1, true)`,
			hex.EncodeToString(flows.HashToken(h.Token))); err != nil {
			return err
		}
		var (
			tenant, flowID uuid.UUID
			active         bool
			trigger        string
			requireSig     bool
			sealed         []byte
		)
		err := tx.QueryRow(ctx, `
SELECT tenant_id, id, active, trigger_type, require_signature, secret_encrypted
FROM automation_flows WHERE hook_token_hash = $1`, flows.HashToken(h.Token)).
			Scan(&tenant, &flowID, &active, &trigger, &requireSig, &sealed)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && (!active || trigger != flows.TriggerWebhook) {
			return customers.ErrNotFound
		}
		if err != nil {
			return err
		}
		a := database.Actor{TenantID: tenant}
		if requireSig {
			secret, err := s.secret(a, sealed)
			if err != nil {
				return err
			}
			if !flows.Verify(secret, h.Header.Get(SignatureHeader), h.Body, time.Now(), 5*time.Minute) {
				return ErrSignature
			}
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.automation_hook_hash', '', true)`); err != nil {
			return err
		}
		if err := database.Enter(ctx, tx, a); err != nil {
			return err
		}
		input := map[string]any{
			"event":      "webhook",
			"method":     h.Method,
			"headers":    headers(h.Header),
			"query":      query(h.Query),
			"receivedAt": time.Now().UTC().Format(time.RFC3339),
		}
		var body any
		if len(h.Body) > 0 {
			if json.Unmarshal(h.Body, &body) != nil {
				body = string(h.Body)
			}
		}
		input["body"] = body
		runID, err = enqueue(ctx, tx, tenant, flowID, "webhook", input)
		return err
	})
	return runID, err
}

func headers(h http.Header) map[string]any {
	out := map[string]any{}
	for k, v := range h {
		k = strings.ToLower(k)
		if skippedHeaders[k] || strings.HasPrefix(k, "x-opngw") || len(v) == 0 {
			continue
		}
		out[k] = v[0]
	}
	return out
}

func query(q map[string][]string) map[string]any {
	out := map[string]any{}
	for k, v := range q {
		if len(v) > 0 {
			out[k] = v[0]
		}
	}
	return out
}
