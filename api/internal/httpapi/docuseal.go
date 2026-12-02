package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/apikeys"
	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

func (s *server) docusealRoutes(mux *http.ServeMux) {
	manage := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanManage, func(c call) (result, error) {
			if !c.actor.Role.CanManage() {
				return result{}, fail(http.StatusForbidden, "forbidden")
			}
			return fn(c)
		}))
	}

	mux.HandleFunc("GET /v1/signature-settings", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		cfg, err := collab.GetSignatureSettings(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: cfg}, err
	}))
	manage("PUT /v1/signature-settings", func(c call) (result, error) {
		var in collab.SignatureSettingsInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := collab.UpdateSignatureSettings(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: out}, err
	})
	mux.HandleFunc("PUT /v1/documents/{id}/signature-fields", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in struct {
			Fields []collab.SignatureField `json:"fields"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		doc, err := collab.UpdateSignatureFields(c.ctx, c.tx, c.actor, id, in.Fields)
		return result{status: http.StatusOK, body: doc}, err
	}))
	mux.HandleFunc("GET /v1/documents/{id}/signing-preferences", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		prefs, err := collab.GetSigningPreferences(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: prefs}, err
	}))
	mux.HandleFunc("PUT /v1/documents/{id}/signing-preferences", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in collab.SigningPreferences
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		prefs, err := collab.UpdateSigningPreferences(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: prefs}, err
	}))
	mux.HandleFunc("GET /v1/number-ranges", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		items, err := database.ListNumberRanges(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	manage("PUT /v1/number-ranges/{kind}", func(c call) (result, error) {
		var in database.NumberRangeInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := database.UpdateNumberRange(c.ctx, c.tx, c.actor, c.req.PathValue("kind"), in)
		return result{status: http.StatusOK, body: out}, err
	})

	manage("GET /v1/integrations/docuseal", func(c call) (result, error) {
		cfg, err := collab.GetDocuSealConfig(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: cfg}, err
	})
	manage("PUT /v1/integrations/docuseal", func(c call) (result, error) {
		var in collab.DocuSealConfigInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := collab.ConfigureDocuSeal(c.ctx, c.tx, c.actor, s.box, in)
		return result{status: http.StatusOK, body: out}, err
	})
	manage("DELETE /v1/integrations/docuseal", func(c call) (result, error) {
		if err := collab.DisconnectDocuSeal(c.ctx, c.tx, c.actor); err != nil {
			return result{}, err
		}
		return result{status: http.StatusOK, body: map[string]bool{"ok": true}}, nil
	})
	mux.HandleFunc("POST /v1/integrations/docuseal/test", s.staffExternal(identity.Role.CanManage, func(ctx context.Context, actor database.Actor, _ []byte, _ *http.Request) (result, error) {
		res, err := collab.TestDocuSealConnection(ctx, s.pool, s.box, actor, nil)
		return result{status: http.StatusOK, body: res}, err
	}))
	mux.HandleFunc("POST /v1/integrations/docuseal/migrate", s.staffExternal(identity.Role.CanManage, func(ctx context.Context, actor database.Actor, body []byte, _ *http.Request) (result, error) {
		var in collab.DocuSealMigrationInput
		if len(body) > 0 {
			if err := decode(call{body: body}, &in); err != nil {
				return result{}, err
			}
		}
		res, err := collab.MigrateFromDocuSeal(ctx, s.pool, s.box, actor, in, nil)
		return result{status: http.StatusOK, body: res}, err
	}))

	mux.HandleFunc("GET /v1/docuseal/submissions", s.staff(identity.Role.CanTrack, listDocuSealSubmissions))
	mux.HandleFunc("POST /v1/documents/{id}/docuseal-submissions", s.staffExternal(identity.Role.CanTrack, func(ctx context.Context, actor database.Actor, body []byte, r *http.Request) (result, error) {
		docID, err := uuid.Parse(r.PathValue("id"))
		if err != nil || docID == uuid.Nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		var in collab.DocuSealSubmissionInput
		if err := decode(call{body: body}, &in); err != nil {
			return result{}, err
		}
		out, err := collab.CreateDocuSealSubmission(ctx, s.pool, s.box, actor, docID, in, nil)
		return result{status: http.StatusCreated, body: out}, err
	}))
	mux.HandleFunc("POST /v1/docuseal/submissions/{id}/sign", s.staff(identity.Role.CanTrack, signNativeDocumentSubmission))
	mux.HandleFunc("GET /v1/docuseal/submissions/{id}/audit-log", s.staff(identity.Role.CanTrack, getDocuSealAuditLog))

	mux.HandleFunc("GET /v1/portal/docuseal/submissions", s.portal(anyContact, listDocuSealSubmissions))
	mux.HandleFunc("POST /v1/portal/docuseal/submissions/{id}/sign", s.portal(anyContact, signNativeDocumentSubmission))
	mux.HandleFunc("GET /v1/portal/docuseal/submissions/{id}/audit-log", s.portal(anyContact, getDocuSealAuditLog))

	mux.HandleFunc("POST /v1/webhooks/signatures/{provider}/{tenantId}", s.public(func(w http.ResponseWriter, r *http.Request) (result, error) {
		if r.PathValue("provider") != "docuseal" {
			return result{}, fail(http.StatusNotFound, "not_found")
		}
		body, err := s.readBody(w, r)
		if err != nil {
			return result{}, err
		}
		tenantID, err := uuid.Parse(r.PathValue("tenantId"))
		if err != nil || tenantID == uuid.Nil {
			return result{}, fail(http.StatusBadRequest, "invalid_tenant_id")
		}
		sigHeader := r.Header.Get("X-DocuSeal-Signature")
		secretHeader := r.Header.Get("X-DocuSeal-Secret")
		out, err := collab.ProcessDocuSealWebhook(r.Context(), s.pool, s.box, tenantID, body, sigHeader, secretHeader, nil)
		return result{status: http.StatusOK, body: out}, err
	}))
}

// staffExternal prüft Authentifizierung und Rolle in einer kurzen Transaktion,
// damit externe HTTP-Aufrufe (z. B. DocuSeal API) keine Datenbank-Transaktion offenhalten.
func (s *server) staffExternal(
	allowed func(identity.Role) bool,
	fn func(context.Context, database.Actor, []byte, *http.Request) (result, error),
) http.HandlerFunc {
	return s.public(func(w http.ResponseWriter, r *http.Request) (result, error) {
		var (
			actor database.Actor
			body  []byte
		)
		if rawKey, ok := bearerAPIKey(r); ok {
			var err error
			body, err = s.readBody(w, r)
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
			err = apikeys.WithAPIKey(r.Context(), s.pool, rawKey, expectedTenant, func(_ pgx.Tx, a database.Actor) error {
				if !allowed(a.Role) {
					return fail(http.StatusForbidden, "forbidden")
				}
				actor = a
				return nil
			})
			if err != nil {
				return result{}, err
			}
		} else {
			principal, tenant, raw, err := s.prepare(w, r)
			if err != nil {
				return result{}, err
			}
			body = raw
			err = database.WithTenant(r.Context(), s.pool, principal, tenant, func(_ pgx.Tx, a database.Actor) error {
				if !allowed(a.Role) {
					return fail(http.StatusForbidden, "forbidden")
				}
				actor = a
				return nil
			})
			if err != nil {
				return result{}, err
			}
		}
		return fn(r.Context(), actor, body, r)
	})
}

func listDocuSealSubmissions(c call) (result, error) {
	var docID uuid.UUID
	if raw := c.req.URL.Query().Get("documentId"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		docID = parsed
	}
	items, err := collab.ListDocuSealSubmissions(c.ctx, c.tx, c.actor, docID)
	return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
}

func getDocuSealAuditLog(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	file, err := collab.GetDocuSealAuditLog(c.ctx, c.tx, c.actor, id)
	if err != nil {
		return result{}, err
	}
	return pdfResult(c, file.Name, file.Content), nil
}

func signNativeDocumentSubmission(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	var in collab.NativeSignSubmissionInput
	if err := decode(c, &in); err != nil {
		return result{}, err
	}
	ip := c.req.Header.Get("X-Forwarded-For")
	if ip != "" {
		ip, _, _ = strings.Cut(ip, ",")
		ip = strings.TrimSpace(ip)
	} else {
		ip = c.req.RemoteAddr
	}
	ua := c.req.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	out, err := collab.SignNativeDocumentSubmission(c.ctx, c.tx, c.actor, id, in, ip, ua)
	return result{status: http.StatusOK, body: out}, err
}
