// Package httpapi stellt die REST-API bereit.
package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"

	"github.com/benouarets-dev/manduo/api/internal/apikeys"
	"github.com/benouarets-dev/manduo/api/internal/assistant"
	"github.com/benouarets-dev/manduo/api/internal/automations"
	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/mcpoauth"
	"github.com/benouarets-dev/manduo/api/internal/projects"
	"github.com/benouarets-dev/manduo/api/internal/realtime"
	"github.com/benouarets-dev/manduo/api/internal/sales"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/benouarets-dev/manduo/api/internal/webhooks"
)

const maxBody = 1 << 20

type server struct {
	pool             *pgxpool.Pool
	auth             identity.Authenticator
	box              *secrets.Box
	log              *slog.Logger
	hub              *realtime.Hub
	webhookSender    *webhooks.Sender
	paymentTransport http.RoundTripper
	printHub         *printHub
	notifications    *notificationBus
	automations      *automations.Service
	assistant        *assistant.Service
	assistantEvents  *notificationBus
}

type result struct {
	status      int
	etag        string
	body        any
	afterCommit func()
	stream      func(http.ResponseWriter) error
	// header ergänzt die Antwort, zum Beispiel um einen Dateinamen.
	header map[string]string
}

type call struct {
	ctx        context.Context
	tx         pgx.Tx
	actor      database.Actor
	req        *http.Request
	body       []byte
	chatUpload *collab.MessageInput
	principal  identity.Principal
}

// problem ist eine Fehlerantwort nach RFC 9457.
type problem struct {
	Type   string            `json:"type"`
	Title  string            `json:"title"`
	Status int               `json:"status"`
	Code   string            `json:"code"`
	Errors map[string]string `json:"errors,omitempty"`
}

func (p problem) Error() string { return p.Code }

func fail(status int, code string) problem {
	return problem{Type: "about:blank", Title: http.StatusText(status), Status: status, Code: code}
}

func newHandler(pool *pgxpool.Pool, auth identity.Authenticator, box *secrets.Box, log *slog.Logger, webhookSender *webhooks.Sender, paymentTransport http.RoundTripper) http.Handler {
	h, _ := newHandlerWithServer(pool, auth, box, log, webhookSender, paymentTransport)
	return h
}

// NewWithPrintGateway liefert den API-Handler und den gRPC-Dienst des Druck-Gateways. Beide
// teilen den Zustand, damit neue Druckaufträge auch per gRPC verbundene Gateways wecken.
func NewWithPrintGateway(pool *pgxpool.Pool, auth identity.Authenticator, box *secrets.Box, log *slog.Logger, webhookSender *webhooks.Sender, oauthConfig mcpoauth.Config) (http.Handler, *grpc.Server) {
	h, s := newHandlerWithServer(pool, auth, box, log, webhookSender, nil, oauthConfig)
	return h, s.printGatewayGRPC()
}

func newHandlerWithServer(pool *pgxpool.Pool, auth identity.Authenticator, box *secrets.Box, log *slog.Logger, webhookSender *webhooks.Sender, paymentTransport http.RoundTripper, oauthConfig ...mcpoauth.Config) (http.Handler, *server) {
	s := &server{pool, auth, box, log, realtime.NewHub(), webhookSender, paymentTransport, newPrintHub(), &notificationBus{pool: pool},
		automations.NewService(automations.NewRegistry(webhookSender), box), newAssistantService(),
		&notificationBus{pool: pool, channel: "manduo_assistant"}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if pool.Ping(ctx) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v1/me", s.handle(me))
	// Die eigenen Angaben darf jeder Mitarbeiter ändern, auch mit Leserechten.
	mux.HandleFunc("PUT /v1/me", s.staff(func(identity.Role) bool { return true }, updateMe))
	mux.HandleFunc("POST /v1/sandbox/reset", s.staff(identity.Role.CanManage, resetSandbox))
	mux.HandleFunc("GET /v1/stats", s.handle(stats))
	mux.HandleFunc("GET /v1/customers", s.handle(listCustomers))
	mux.HandleFunc("POST /v1/customers", s.handle(createCustomer))
	mux.HandleFunc("GET /v1/customers/{id}", s.handle(getCustomer))
	mux.HandleFunc("PUT /v1/customers/{id}", s.handle(updateCustomer))
	mux.HandleFunc("POST /v1/customers/{id}/archive", s.handle(setArchived(true)))
	mux.HandleFunc("POST /v1/customers/{id}/restore", s.handle(setArchived(false)))
	mux.HandleFunc("GET /v1/customers/{id}/contacts", s.handle(listContacts))
	mux.HandleFunc("POST /v1/customers/{id}/contacts", s.handle(createContact))
	mux.HandleFunc("PUT /v1/customers/{id}/contacts/{contact}", s.handle(updateContact))
	mux.HandleFunc("POST /v1/customers/{id}/contacts/{contact}/invitation", s.handle(invite))
	mux.HandleFunc("POST /v1/customers/{id}/contacts/{contact}/disable", s.handle(setEnabled(false)))
	mux.HandleFunc("POST /v1/customers/{id}/contacts/{contact}/enable", s.handle(setEnabled(true)))

	s.salesRoutes(mux)
	s.customerCRMRoutes(mux)
	s.crmRoutes(mux)
	s.objectRoutes(mux)
	s.articleRoutes(mux)
	s.billingRoutes(mux)
	s.paymentRoutes(mux)
	s.projectRoutes(mux)
	s.collabRoutes(mux)
	s.realtimeRoutes(mux)
	s.savedViewRoutes(mux)
	s.m2Routes(mux)
	s.webhookRoutes(mux)
	s.automationRoutes(mux)
	s.assistantRoutes(mux)
	s.signatureRoutes(mux)
	s.docusealRoutes(mux)
	s.stalwartRoutes(mux)
	s.letterRoutes(mux)
	s.gdprRoutes(mux)
	s.portalLegalRoutes(mux)
	s.saasRoutes(mux)
	s.transferRoutes(mux)
	s.enterpriseRoutes(mux)
	s.bookingRoutes(mux)
	s.outlookRoutes(mux)
	s.deliveryRoutes(mux)
	s.formRoutes(mux)
	s.cmsRoutes(mux)
	s.analyticsRoutes(mux)
	s.reportingRoutes(mux)
	s.printingRoutes(mux)
	s.printGatewayRoutes(mux)
	s.platformRoutes(mux)
	s.opngwRoutes(mux)
	var oauth *mcpoauth.Provider
	if len(oauthConfig) > 0 {
		oauth = mcpoauth.New(oauthConfig[0], box, pool)
	}
	if oauth != nil {
		s.mcpOAuthRoutes(mux, oauth)
	}
	mux.Handle("/mcp", s.mcpHandler(mux, oauth))

	mux.HandleFunc("GET /v1/portals/{slug}", s.public(s.portalInfo))
	mux.HandleFunc("GET /v1/portals/by-host/{host}", s.public(s.portalByHost))
	mux.HandleFunc("GET /v1/domains", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if !c.actor.Role.CanManage() {
			return result{}, fail(http.StatusForbidden, "forbidden")
		}
		items, err := customers.ListDomains(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/domains", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in customers.DomainInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		d, err := customers.CreateDomain(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: d}, err
	}))
	mux.HandleFunc("POST /v1/domains/{id}/verify", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		d, err := customers.VerifyDomain(c.ctx, c.tx, c.actor, id, customers.DefaultDNSResolver)
		return result{status: http.StatusOK, body: d}, err
	}))
	mux.HandleFunc("DELETE /v1/domains/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := customers.DeleteDomain(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, err
		}
		return result{status: http.StatusOK, body: map[string]any{"deleted": true}}, nil
	}))
	mux.HandleFunc("POST /v1/invitations/accept", s.public(s.accept))
	mux.HandleFunc("GET /v1/portal/access", s.public(s.portalAccess))
	mux.HandleFunc("GET /v1/portal/me", s.portal(anyContact, portalMe))
	mux.HandleFunc("GET /v1/portal/contacts", s.portal(adminContact, listContacts))
	mux.HandleFunc("POST /v1/portal/contacts", s.portal(adminContact, createContact))
	mux.HandleFunc("PUT /v1/portal/contacts/{contact}", s.portal(adminContact, updateContact))
	mux.HandleFunc("POST /v1/portal/contacts/{contact}/invitation", s.portal(adminContact, invite))
	mux.HandleFunc("POST /v1/portal/contacts/{contact}/disable", s.portal(adminContact, setEnabled(false)))
	mux.HandleFunc("POST /v1/portal/contacts/{contact}/enable", s.portal(adminContact, setEnabled(true)))
	return mux, s
}

// handle bedient Mitarbeiter, die Kunden verwalten.
func (s *server) handle(fn func(call) (result, error)) http.HandlerFunc {
	return s.staff(identity.Role.CanWriteCustomers, fn)
}

// staff bedient Mitarbeiter des Mandanten; write entscheidet über ändernde Anfragen.
func (s *server) staff(write func(identity.Role) bool, fn func(call) (result, error)) http.HandlerFunc {
	return s.public(func(w http.ResponseWriter, r *http.Request) (result, error) {
		if rawKey, ok := bearerAPIKey(r); ok {
			body, err := s.readBody(w, r)
			if err != nil {
				return result{}, err
			}
			var expectedTenant uuid.UUID
			if header := r.Header.Get("X-Manduo-Tenant"); header != "" {
				parsed, err := uuid.Parse(header)
				if err != nil || parsed == uuid.Nil {
					return result{}, fail(http.StatusBadRequest, "tenant_required")
				}
				expectedTenant = parsed
			}
			var res result
			err = apikeys.WithAPIKey(r.Context(), s.pool, rawKey, expectedTenant, func(tx pgx.Tx, a database.Actor) error {
				if r.Method != http.MethodGet && !write(a.Role) {
					return fail(http.StatusForbidden, "forbidden")
				}
				res, err = execute(call{ctx: r.Context(), tx: tx, actor: a, req: r, body: body}, fn)
				return err
			})
			return previewResult(res, err)
		}
		principal, tenant, body, err := s.prepare(w, r)
		if err != nil {
			return result{}, err
		}
		var res result
		err = database.WithTenant(r.Context(), s.pool, principal, tenant, func(tx pgx.Tx, a database.Actor) error {
			if grant, ok := r.Context().Value(mcpStaffKey{}).(mcpoauth.Grant); ok && grant.User != a.UserID {
				return database.ErrNoAccess
			}
			if r.Method != http.MethodGet && !write(a.Role) {
				return fail(http.StatusForbidden, "forbidden")
			}
			res, err = execute(call{ctx: r.Context(), tx: tx, actor: a, req: r, body: body, principal: principal}, fn)
			return err
		})
		return previewResult(res, err)
	})
}

func anyContact(identity.ContactRole) bool { return true }

func adminContact(r identity.ContactRole) bool { return r == identity.ContactAdmin }

// portal bedient Ansprechpartner eines Endkunden.
func (s *server) portal(allowed func(identity.ContactRole) bool, fn func(call) (result, error)) http.HandlerFunc {
	return s.public(func(w http.ResponseWriter, r *http.Request) (result, error) {
		principal, tenant, body, err := s.prepare(w, r)
		if err != nil {
			return result{}, err
		}
		customer, err := uuid.Parse(r.Header.Get("X-Manduo-Customer"))
		if err != nil || customer == uuid.Nil {
			return result{}, fail(http.StatusBadRequest, "customer_required")
		}
		var res result
		err = database.WithPortal(r.Context(), s.pool, principal, tenant, customer, func(tx pgx.Tx, a database.Actor) error {
			if !allowed(a.ContactRole) {
				return fail(http.StatusForbidden, "forbidden")
			}
			res, err = execute(call{ctx: r.Context(), tx: tx, actor: a, req: r, body: body, principal: principal}, fn)
			return err
		})
		return res, err
	})
}

// public schreibt die Antwort; die Prüfung des Zugangs übernimmt fn.
func (s *server) public(fn func(http.ResponseWriter, *http.Request) (result, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		res, err := fn(w, r)
		if err != nil {
			p := toProblem(err)
			if p.Status >= 500 {
				s.log.Error("request failed", "pattern", r.Pattern, "error", err)
			}
			res = result{status: p.Status, body: p}
			w.Header().Set("Content-Type", "application/problem+json")
		} else {
			w.Header().Set("Content-Type", "application/json")
			if res.afterCommit != nil {
				res.afterCommit()
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		for name, value := range res.header {
			w.Header().Set(name, value)
		}
		if res.etag != "" {
			w.Header().Set("ETag", res.etag)
		}
		if res.stream != nil {
			controller := http.NewResponseController(w)
			// Large downloads stream for longer than the standard JSON response budget.
			_ = controller.SetWriteDeadline(time.Time{})
			w.WriteHeader(res.status)
			if err := res.stream(w); err != nil {
				s.log.Warn("download stream interrupted", "pattern", r.Pattern)
				panic(http.ErrAbortHandler)
			}
			s.log.Info("request", "pattern", r.Pattern, "status", res.status, "duration_ms", time.Since(start).Milliseconds())
			return
		}
		data, ok := res.body.([]byte)
		if !ok {
			data, _ = json.Marshal(res.body)
		}
		w.WriteHeader(res.status)
		_, _ = w.Write(data)
		s.log.Info("request", "pattern", r.Pattern, "status", res.status, "duration_ms", time.Since(start).Milliseconds())
	}
}

func (s *server) readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	limit := int64(maxBody)
	if _, ok := multipartChat(r); ok || strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		limit = collab.MaxUpload + maxBody
	} else if isUpload(r) {
		limit = collab.MaxUpload + 1
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, fail(http.StatusRequestEntityTooLarge, "body_too_large")
		}
		return nil, fail(http.StatusBadRequest, "body_unreadable")
	}
	return body, nil
}

func (s *server) prepare(w http.ResponseWriter, r *http.Request) (identity.Principal, uuid.UUID, []byte, error) {
	grant, isMCP := r.Context().Value(mcpStaffKey{}).(mcpoauth.Grant)
	principal, tenant := grant.Principal, grant.Tenant
	var err error
	if !isMCP {
		principal, err = s.auth.Authenticate(r)
		if err != nil {
			return principal, uuid.Nil, nil, err
		}
		principal.Sandbox = r.Header.Get("X-Manduo-Sandbox") == "1"
	}
	if principal.Sandbox && r.Method != http.MethodGet && sandboxBlocked(r.URL.Path) {
		return principal, uuid.Nil, nil, fail(http.StatusForbidden, "sandbox_unavailable")
	}
	if !SevdeskEnabled() && r.Method != http.MethodGet && (r.URL.Path == "/v1/integrations/sevdesk" || strings.HasPrefix(r.URL.Path, "/v1/integrations/sevdesk/")) {
		return principal, uuid.Nil, nil, fail(http.StatusConflict, "sevdesk_disabled")
	}
	if !isMCP {
		tenant, err = s.requestTenant(r, principal)
		if err != nil {
			return principal, uuid.Nil, nil, err
		}
	}
	body, err := s.readBody(w, r)
	if err != nil {
		return principal, tenant, nil, err
	}
	// Aufrufe des KI-Assistenten prüft die zentrale Sperre ein zweites Mal.
	if _, ok := r.Context().Value(assistantKey{}).(assistant.Identity); ok {
		if err := assistant.Permitted(r.Method, r.URL.Path, body); err != nil {
			return principal, tenant, nil, err
		}
	}
	return principal, tenant, body, nil
}

// Im Testbereich bleiben Änderungen gesperrt, die nach außen wirken: Abo, Mailserver,
// Integrationen, Zahlungsanbieter, Zugänge und Mitglieder.
var sandboxBlockedPrefixes = []string{
	"/v1/integrations", "/v1/stalwart", "/v1/domains", "/v1/subscription", "/v1/support-access",
	"/v1/tenant-links", "/v1/tenant/", "/v1/enterprise", "/v1/members", "/v1/roles", "/v1/invitations",
	"/v1/payment-accounts", "/v1/payment-methods", "/v1/print-gateway", "/v1/api-keys", "/v1/operator",
}

// SevdeskEnabled schaltet die sevDesk-Integration ein (MANDUO_SEVDESK_ENABLED=1). Ohne den
// Schalter ist sie deaktiviert: Verbindung, Abgleich und Übertragung ruhen, gespeicherte
// Verbindungen und Daten bleiben erhalten und lassen sich weiter ansehen.
func SevdeskEnabled() bool {
	switch strings.ToLower(os.Getenv("MANDUO_SEVDESK_ENABLED")) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}

func sandboxBlocked(path string) bool {
	for _, prefix := range sandboxBlockedPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func (s *server) requestTenant(r *http.Request, principal identity.Principal) (uuid.UUID, error) {
	header := r.Header.Get("X-Manduo-Tenant")
	if header == "" && principal.Organization != uuid.Nil {
		return database.OrganizationTenant(r.Context(), s.pool, principal)
	}
	id, err := uuid.Parse(header)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fail(http.StatusBadRequest, "tenant_required")
	}
	return id, nil
}

func execute(c call, fn func(call) (result, error)) (result, error) {
	if boundary, ok := multipartChat(c.req); ok {
		input, fingerprint, err := readChatUpload(boundary, c.body)
		if err != nil {
			return result{}, err
		}
		c.chatUpload = &input
		c.body = append([]byte("\x00multipart\n"), fingerprint...)
	}
	// Antworten mit Einladungstoken oder Passwörtern dürfen nicht gespeichert werden.
	path := c.req.URL.Path
	hasSecret := path == "/v1/portal/mailboxes" || strings.HasSuffix(path, "/reset-password") ||
		strings.HasSuffix(path, "/invitation") || strings.HasSuffix(path, "/app-passwords")
	if isPreview(c.req) && !c.actor.IsPortal() {
		res, err := fn(c)
		if err != nil {
			return result{}, err
		}
		return renderPreview(c, res.body)
	}
	if c.req.Method == http.MethodPost && c.req.Header.Get("Idempotency-Key") != "" && !hasSecret {
		return idempotent(c, fn)
	}
	return fn(c)
}

// idempotent speichert die Antwort in derselben Transaktion wie die Änderung.
// Eine parallele Anfrage mit gleichem Schlüssel wartet auf deren Abschluss.
func idempotent(c call, fn func(call) (result, error)) (result, error) {
	key := c.req.Header.Get("Idempotency-Key")
	if len(key) > 200 {
		return result{}, fail(http.StatusBadRequest, "idempotency_key_too_long")
	}
	hash := sha256.Sum256(fmt.Appendf(nil, "%s %s %s\n%s", c.req.Method, c.req.URL.RequestURI(), c.actor.CustomerID, c.body))
	tag, err := c.tx.Exec(c.ctx, `INSERT INTO idempotency_keys (tenant_id, user_id, key, request_hash) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
		c.actor.TenantID, c.actor.UserID, key, hash[:])
	if err != nil {
		return result{}, err
	}
	if tag.RowsAffected() == 0 {
		var stored, body []byte
		var res result
		err := c.tx.QueryRow(c.ctx, `SELECT request_hash, status, etag, body FROM idempotency_keys WHERE tenant_id = $1 AND user_id = $2 AND key = $3`,
			c.actor.TenantID, c.actor.UserID, key).Scan(&stored, &res.status, &res.etag, &body)
		if err != nil {
			return result{}, err
		}
		if !bytes.Equal(stored, hash[:]) {
			return result{}, fail(http.StatusUnprocessableEntity, "idempotency_key_reused")
		}
		res.body = body
		return res, nil
	}
	res, err := fn(c)
	if err != nil {
		return result{}, err
	}
	data, err := json.Marshal(res.body)
	if err != nil {
		return result{}, err
	}
	res.body = data
	_, err = c.tx.Exec(c.ctx, `UPDATE idempotency_keys SET status = $4, etag = $5, body = $6 WHERE tenant_id = $1 AND user_id = $2 AND key = $3`,
		c.actor.TenantID, c.actor.UserID, key, res.status, res.etag, data)
	return res, err
}

func toProblem(err error) problem {
	var p problem
	var v customers.ValidationError
	switch {
	case errors.As(err, &p):
		return p
	case errors.As(err, &v):
		p = fail(http.StatusUnprocessableEntity, "validation_failed")
		p.Errors = v
		return p
	case errors.Is(err, identity.ErrUnauthenticated), errors.Is(err, database.ErrUnknownUser), errors.Is(err, apikeys.ErrInvalidKey):
		return fail(http.StatusUnauthorized, "unauthenticated")
	case errors.Is(err, database.ErrNoAccess):
		return fail(http.StatusForbidden, "forbidden")
	case errors.Is(err, assistant.ErrForbiddenAction):
		return fail(http.StatusForbidden, "assistant_forbidden")
	case errors.Is(err, assistant.ErrUnavailable):
		return fail(http.StatusServiceUnavailable, "assistant_unavailable")
	case errors.Is(err, assistant.ErrInactive):
		return fail(http.StatusPaymentRequired, "assistant_inactive")
	case errors.Is(err, assistant.ErrLimit):
		return fail(http.StatusTooManyRequests, "assistant_limit_reached")
	case errors.Is(err, assistant.ErrSandbox):
		return fail(http.StatusConflict, "assistant_sandbox")
	case errors.Is(err, assistant.ErrState):
		return fail(http.StatusConflict, "assistant_state")
	case errors.Is(err, customers.ErrNotFound):
		return fail(http.StatusNotFound, "not_found")
	case errors.Is(err, customers.ErrStale):
		return fail(http.StatusPreconditionFailed, "version_stale")
	case errors.Is(err, customers.ErrPersonContact):
		return fail(http.StatusConflict, "person_has_one_contact")
	case errors.Is(err, customers.ErrArchived):
		return fail(http.StatusConflict, "customer_archived")
	case errors.Is(err, customers.ErrManaged):
		return fail(http.StatusConflict, "managed_by_sevdesk")
	case errors.Is(err, customers.ErrSelfLink):
		return fail(http.StatusConflict, "self_tenant_link")
	case errors.Is(err, customers.ErrLinkExists):
		return fail(http.StatusConflict, "tenant_link_exists")
	case errors.Is(err, customers.ErrLinkState):
		return fail(http.StatusConflict, "tenant_link_state_conflict")
	case errors.Is(err, projects.ErrCompleted):
		return fail(http.StatusConflict, "project_completed")
	case errors.Is(err, projects.ErrNotAccepted):
		return fail(http.StatusConflict, "quote_not_accepted")
	case errors.Is(err, projects.ErrExists):
		return fail(http.StatusConflict, "project_exists")
	case errors.Is(err, database.ErrInvalidRange):
		return fail(http.StatusUnprocessableEntity, "invalid_number_range")
	case errors.Is(err, collab.ErrNotSigner):
		return fail(http.StatusForbidden, "not_signer")
	case errors.Is(err, collab.ErrSigningOrder):
		return fail(http.StatusConflict, "signing_order")
	case errors.Is(err, collab.ErrAlreadySigned):
		return fail(http.StatusConflict, "signature_already_finalized")
	case errors.Is(err, collab.ErrSignatureProviderMissing):
		return fail(http.StatusConflict, "signature_provider_not_configured")
	case errors.Is(err, collab.ErrSignatureLevelUnsupported):
		return fail(http.StatusUnprocessableEntity, "signature_level_unsupported")
	case errors.Is(err, collab.ErrInvalidDocuSealWebhook):
		return fail(http.StatusUnauthorized, "invalid_webhook_signature")
	case errors.Is(err, collab.ErrDocumentNotPDF):
		return fail(http.StatusUnprocessableEntity, "document_not_pdf")
	case errors.Is(err, collab.ErrSignatureExternallyManaged):
		return fail(http.StatusConflict, "signature_managed_externally")
	case errors.Is(err, collab.ErrSignatureProviderFailed):
		return fail(http.StatusBadGateway, "signature_provider_failed")
	case errors.Is(err, collab.ErrInfected):
		return fail(http.StatusUnprocessableEntity, "infected")
	case errors.Is(err, collab.ErrScanFailed):
		return fail(http.StatusServiceUnavailable, "scan_failed")
	case errors.Is(err, collab.ErrNotArchived):
		return fail(http.StatusConflict, "not_archived")
	case errors.Is(err, billing.ErrManagedExternally):
		return fail(http.StatusConflict, "billing_managed_externally")
	case errors.Is(err, billing.ErrSubscriptionOnlineOnly):
		return fail(http.StatusConflict, "subscription_online_only")
	case errors.Is(err, billing.ErrCardPending):
		return fail(http.StatusConflict, "payment_card_pending")
	case errors.Is(err, billing.ErrCardReplacementChanged):
		return fail(http.StatusConflict, "payment_card_replacement_changed")
	case errors.Is(err, billing.ErrInvoiceCardChargePending):
		return fail(http.StatusConflict, "invoice_card_charge_pending")
	case errors.Is(err, billing.ErrHostedPaymentPending):
		return fail(http.StatusConflict, "hosted_payment_pending")
	case errors.Is(err, billing.ErrCardProvider):
		return fail(http.StatusBadGateway, "payment_card_provider_error")
	case errors.Is(err, billing.ErrInvalidInvoiceState):
		return fail(http.StatusConflict, "invoice_state_conflict")
	case errors.Is(err, billing.ErrInvoiceBuyerIncomplete):
		return fail(http.StatusConflict, "invoice_buyer_incomplete")
	case errors.Is(err, billing.ErrExternalZUGFeRDUnavailable):
		return fail(http.StatusConflict, "zugferd_unavailable")
	case errors.Is(err, billing.ErrNotManagedBySevdesk):
		return fail(http.StatusConflict, "sevdesk_not_active")
	case errors.Is(err, billing.ErrCutoverBlocked):
		return fail(http.StatusConflict, "cutover_blockers_present")
	case errors.Is(err, billing.ErrAdvanceAlreadySettled):
		return fail(http.StatusConflict, "advance_already_settled")
	case errors.Is(err, billing.ErrAdvancesExceedTotal):
		return fail(http.StatusConflict, "advances_exceed_total")
	case errors.Is(err, customers.ErrDomainExists):
		return fail(http.StatusConflict, "domain_already_exists")
	case errors.Is(err, customers.ErrDomainForbidden):
		return fail(http.StatusUnprocessableEntity, "domain_not_allowed")
	case errors.Is(err, billing.ErrPaymentProviderMissing):
		return fail(http.StatusConflict, "payment_provider_not_configured")
	case errors.Is(err, billing.ErrInvalidPaymentWebhook):
		return fail(http.StatusUnauthorized, "invalid_webhook_signature")
	case errors.Is(err, billing.ErrRefundExceedsPaid):
		return fail(http.StatusConflict, "refund_exceeds_paid")
	case errors.Is(err, billing.ErrCardRefundAtProvider):
		return fail(http.StatusConflict, "card_refund_at_provider")
	case errors.Is(err, collab.ErrRetained), errors.Is(err, billing.ErrRetained):
		return fail(http.StatusConflict, "retained")
	case errors.Is(err, collab.ErrInUse), errors.Is(err, sales.ErrWarehouseInUse):
		return fail(http.StatusConflict, "in_use")
	case errors.Is(err, collab.ErrLetterSent):
		return fail(http.StatusConflict, "letter_sent")
	case errors.Is(err, collab.ErrArchived), errors.Is(err, projects.ErrArchived), errors.Is(err, sales.ErrWarehouseArchived):
		return fail(http.StatusConflict, "archived")
	case errors.Is(err, sales.ErrInsufficientStock):
		return fail(http.StatusConflict, "insufficient_stock")
	case errors.Is(err, projects.ErrInvoiced):
		return fail(http.StatusConflict, "time_invoiced")
	case errors.Is(err, projects.ErrNotHourly):
		return fail(http.StatusConflict, "not_hourly")
	case errors.Is(err, projects.ErrNoOpenExtraWork):
		return fail(http.StatusConflict, "no_open_extra_work")
	case errors.Is(err, projects.ErrBilling):
		return fail(http.StatusConflict, "billing_not_possible")
	case errors.Is(err, projects.ErrInstallmentProcessed):
		return fail(http.StatusConflict, "installment_already_processed")
	case errors.Is(err, projects.ErrChanged):
		return fail(http.StatusConflict, "billing_changed")
	case errors.Is(err, projects.ErrRunning):
		return fail(http.StatusConflict, "timer_running")
	case errors.Is(err, projects.ErrTimerChanged):
		return fail(http.StatusConflict, "timer_changed")
	case errors.Is(err, projects.ErrNoTimer):
		return fail(http.StatusConflict, "no_timer")
	case errors.Is(err, projects.ErrMemberRefExists):
		return fail(http.StatusConflict, "external_ref_exists")
	case errors.Is(err, customers.ErrSelf):
		return fail(http.StatusConflict, "own_access")
	case errors.Is(err, customers.ErrActive):
		return fail(http.StatusConflict, "access_active")
	case errors.Is(err, customers.ErrDisabled):
		return fail(http.StatusConflict, "access_disabled")
	case errors.Is(err, customers.ErrInvitation):
		return fail(http.StatusNotFound, "invitation_invalid")
	case errors.Is(err, customers.ErrAlreadyMember):
		return fail(http.StatusConflict, "already_member")
	case errors.Is(err, customers.ErrStaffInvitation):
		return fail(http.StatusForbidden, "staff_invitation")
	case errors.Is(err, customers.ErrInvitationEmail):
		return fail(http.StatusForbidden, "invitation_email_mismatch")
	case errors.Is(err, sales.ErrStatus):
		return fail(http.StatusConflict, "status_conflict")
	case errors.Is(err, sales.ErrExpired):
		return fail(http.StatusConflict, "quote_expired")
	case errors.Is(err, sales.ErrRevision):
		return fail(http.StatusConflict, "quote_changed")
	case errors.Is(err, sales.ErrApprovalRequired):
		return fail(http.StatusConflict, "approval_required")
	case errors.Is(err, sales.ErrSelfApproval):
		return fail(http.StatusForbidden, "self_approval")
	case errors.Is(err, sales.ErrNotRequired):
		return fail(http.StatusConflict, "approval_not_required")
	case errors.Is(err, sales.ErrWithdrawalNotApplicable):
		return fail(http.StatusConflict, "withdrawal_not_applicable")
	case errors.Is(err, sales.ErrWithdrawalExpired):
		return fail(http.StatusConflict, "withdrawal_expired")
	case errors.Is(err, sales.ErrAlreadyWithdrawn):
		return fail(http.StatusConflict, "already_withdrawn")
	case errors.Is(err, sales.ErrWithdrawalStepRequired):
		return fail(http.StatusConflict, "withdrawal_step_required")
	case errors.Is(err, customers.ErrKindImmutable):
		return fail(http.StatusConflict, "kind_immutable")
	}
	return fail(http.StatusInternalServerError, "internal")
}

func decode(c call, dst any) error {
	d := json.NewDecoder(bytes.NewReader(c.body))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil {
		return fail(http.StatusBadRequest, "invalid_json")
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return fail(http.StatusBadRequest, "invalid_json")
	}
	return nil
}

// customerID stammt im Portal nie aus der Anfrage-URL.
func customerID(c call) (uuid.UUID, error) {
	if c.actor.IsPortal() {
		return c.actor.CustomerID, nil
	}
	return pathID(c, "id")
}

func pathID(c call, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.req.PathValue(name))
	if err != nil {
		return id, customers.ErrNotFound
	}
	return id, nil
}

func contactIDs(c call) (customer, contact uuid.UUID, err error) {
	if customer, err = customerID(c); err != nil {
		return
	}
	contact, err = pathID(c, "contact")
	return
}

func ifMatch(c call) (int, error) {
	match := c.req.Header.Get("If-Match")
	if match == "" {
		return 0, fail(http.StatusPreconditionRequired, "if_match_required")
	}
	version, err := strconv.Atoi(strings.Trim(match, `"`))
	if err != nil {
		return 0, customers.ErrStale
	}
	return version, nil
}

func etag(version int) string { return strconv.Quote(strconv.Itoa(version)) }

func me(c call) (result, error) {
	body := struct {
		User           string        `json:"user"`
		Email          string        `json:"email"`
		Tenant         string        `json:"tenant"`
		TenantSlug     string        `json:"tenantSlug"`
		Role           identity.Role `json:"role"`
		Managed        bool          `json:"managed"`
		EmployeeNumber int           `json:"employeeNumber"`
		ExternalRef    string        `json:"externalRef"`
		Sandbox        bool          `json:"sandbox"`
		Phone          string        `json:"phone"`
		JobTitle       string        `json:"jobTitle"`
	}{Role: c.actor.Role, Sandbox: c.actor.IsSandbox()}
	err := c.tx.QueryRow(c.ctx, `
SELECT u.display_name, u.email, t.name, t.slug, app_managed(), m.employee_number, m.external_ref, u.phone, u.job_title
FROM users u
JOIN memberships m ON m.user_id = u.id AND m.tenant_id = $2
JOIN tenants t ON t.id = m.tenant_id
WHERE u.id = $1`,
		c.actor.UserID, c.actor.TenantID).Scan(&body.User, &body.Email, &body.Tenant, &body.TenantSlug, &body.Managed, &body.EmployeeNumber, &body.ExternalRef, &body.Phone, &body.JobTitle)
	return result{status: http.StatusOK, body: body}, err
}

// updateMe ändert die eigenen Angaben: Name, E-Mail, Telefon und Position.
func updateMe(c call) (result, error) {
	var in struct {
		DisplayName string `json:"displayName"`
		Email       string `json:"email"`
		Phone       string `json:"phone"`
		JobTitle    string `json:"jobTitle"`
	}
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	in.DisplayName, in.Email = strings.TrimSpace(in.DisplayName), strings.ToLower(strings.TrimSpace(in.Email))
	in.Phone, in.JobTitle = strings.TrimSpace(in.Phone), strings.TrimSpace(in.JobTitle)
	v := customers.ValidationError{}
	if in.DisplayName == "" || utf8.RuneCountInString(in.DisplayName) > 120 {
		v["displayName"] = "Name mit höchstens 120 Zeichen angeben."
	}
	if addr, err := mail.ParseAddress(in.Email); err != nil || addr.Address != in.Email {
		v["email"] = "Gültige E-Mail-Adresse angeben."
	}
	if utf8.RuneCountInString(in.Phone) > 50 {
		v["phone"] = "Höchstens 50 Zeichen."
	}
	if utf8.RuneCountInString(in.JobTitle) > 100 {
		v["jobTitle"] = "Höchstens 100 Zeichen."
	}
	if len(v) > 0 {
		return result{}, v
	}
	if _, err := c.tx.Exec(c.ctx, `UPDATE users SET display_name = $2, email = $3, phone = $4, job_title = $5 WHERE id = $1`,
		c.actor.UserID, in.DisplayName, in.Email, in.Phone, in.JobTitle); err != nil {
		return result{}, err
	}
	if err := database.Audit(c.ctx, c.tx, c.actor, "user.profile_updated", "user", c.actor.UserID); err != nil {
		return result{}, err
	}
	return me(c)
}

// resetSandbox leert den Testbereich; der echte Mandant bleibt unberührt.
func resetSandbox(c call) (result, error) {
	if !c.actor.IsSandbox() {
		return result{}, fail(http.StatusConflict, "not_sandbox")
	}
	deleted, err := database.ResetSandbox(c.ctx, c.tx)
	return result{status: http.StatusOK, body: map[string]int64{"deleted": deleted}}, err
}

func stats(c call) (result, error) {
	body, err := customers.Count(c.ctx, c.tx, c.actor)
	return result{status: http.StatusOK, body: body}, err
}

func customerResult(status int, customer customers.Customer, err error) (result, error) {
	return result{status: status, etag: etag(customer.Version), body: customer}, err
}

func listCustomers(c call) (result, error) {
	p, err := paging(c)
	if err != nil {
		return result{}, err
	}
	page, err := customers.List(c.ctx, c.tx, c.actor, p)
	return result{status: http.StatusOK, body: page}, err
}

func parseListSearch(raw string) (string, error) {
	search := strings.TrimSpace(raw)
	if len(search) > 200 || strings.ContainsRune(search, 0) {
		return "", fail(http.StatusBadRequest, "invalid_search")
	}
	return search, nil
}

// paging liest limit und entweder cursor oder page (ab 1).
func paging(c call) (p database.Paging, err error) {
	q := c.req.URL.Query()
	p.Limit = 50
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			return p, fail(http.StatusBadRequest, "invalid_limit")
		}
		p.Limit = n
	}
	p.Search, err = parseListSearch(q.Get("search"))
	if err != nil {
		return p, err
	}
	p.Filter = map[string]string{}
	for name, values := range q {
		if value := values[0]; len(value) <= 500 && !strings.ContainsRune(value, 0) {
			p.Filter[name] = value
		}
	}
	if raw := q.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100_000 || q.Get("cursor") != "" {
			return p, fail(http.StatusBadRequest, "invalid_page")
		}
		p.Offset = (n - 1) * p.Limit
	}
	if raw := q.Get("cursor"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return p, fail(http.StatusBadRequest, "invalid_cursor")
		}
		p.Cursor = &id
	}
	return p, nil
}

func getCustomer(c call) (result, error) {
	id, err := customerID(c)
	if err != nil {
		return result{}, err
	}
	customer, err := customers.Get(c.ctx, c.tx, c.actor, id)
	return customerResult(http.StatusOK, customer, err)
}

func createCustomer(c call) (result, error) {
	var in struct {
		customers.Input
		CustomerType string `json:"customerType"`
	}
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	customer, err := customers.CreateWithType(c.ctx, c.tx, c.actor, in.Input, in.CustomerType)
	return customerResult(http.StatusCreated, customer, err)
}

func updateCustomer(c call) (result, error) {
	id, err := customerID(c)
	if err != nil {
		return result{}, err
	}
	version, err := ifMatch(c)
	if err != nil {
		return result{}, err
	}
	var in customers.Input
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	customer, err := customers.Update(c.ctx, c.tx, c.actor, id, version, in)
	return customerResult(http.StatusOK, customer, err)
}

func listContacts(c call) (result, error) {
	id, err := customerID(c)
	if err != nil {
		return result{}, err
	}
	p, err := paging(c)
	if err != nil {
		return result{}, err
	}
	if p.Cursor != nil {
		return result{}, fail(http.StatusBadRequest, "invalid_cursor")
	}
	page, err := customers.ListContacts(c.ctx, c.tx, c.actor, id, p)
	return result{status: http.StatusOK, body: page}, err
}

func createContact(c call) (result, error) {
	id, err := customerID(c)
	if err != nil {
		return result{}, err
	}
	var in customers.ContactInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	contact, err := customers.CreateContact(c.ctx, c.tx, c.actor, id, in)
	return contactResult(http.StatusCreated, contact, err)
}

func contactResult(status int, contact customers.Contact, err error) (result, error) {
	return result{status: status, etag: etag(contact.Version), body: contact}, err
}

func updateContact(c call) (result, error) {
	customer, id, err := contactIDs(c)
	if err != nil {
		return result{}, err
	}
	version, err := ifMatch(c)
	if err != nil {
		return result{}, err
	}
	var in customers.ContactInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	contact, err := customers.UpdateContact(c.ctx, c.tx, c.actor, customer, id, version, in)
	return contactResult(http.StatusOK, contact, err)
}

func setArchived(archived bool) func(call) (result, error) {
	return func(c call) (result, error) {
		id, err := customerID(c)
		if err != nil {
			return result{}, err
		}
		customer, err := customers.SetArchived(c.ctx, c.tx, c.actor, id, archived)
		return customerResult(http.StatusOK, customer, err)
	}
}

func setEnabled(enabled bool) func(call) (result, error) {
	return func(c call) (result, error) {
		customer, id, err := contactIDs(c)
		if err != nil {
			return result{}, err
		}
		contact, err := customers.SetEnabled(c.ctx, c.tx, c.actor, customer, id, enabled)
		return contactResult(http.StatusOK, contact, err)
	}
}

func invite(c call) (result, error) {
	customer, id, err := contactIDs(c)
	if err != nil {
		return result{}, err
	}
	inv, err := customers.Invite(c.ctx, c.tx, c.actor, customer, id)
	return result{status: http.StatusCreated, body: inv}, err
}
