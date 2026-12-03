package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/outlook"
)

const outlookSyncTimeout = 20 * time.Second

func (s *server) calendars() outlook.Calendars {
	return outlook.Calendars{Pool: s.pool, Box: s.box}
}

// syncOutlook überträgt eine Buchung nach Outlook. Fehler halten Buchung und Antwort nicht auf:
// Die Buchung ist als „failed“ markiert und lässt sich in der Terminliste erneut übertragen.
func (s *server) syncOutlook(ctx context.Context, tenant, bookingID uuid.UUID) outlook.SyncResult {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), outlookSyncTimeout)
	defer cancel()
	res, err := s.calendars().SyncBooking(ctx, tenant, bookingID)
	if err != nil {
		s.log.Warn("outlook sync failed", "tenant", tenant, "booking", bookingID, "err", err)
	}
	return res
}

func mapOutlookError(err error) error {
	switch {
	case errors.Is(err, outlook.ErrForbidden):
		return fail(http.StatusForbidden, "forbidden")
	case errors.Is(err, outlook.ErrNotConfigured):
		return fail(http.StatusConflict, "outlook_not_configured")
	case errors.Is(err, outlook.ErrUnavailable):
		return fail(http.StatusServiceUnavailable, "outlook_unavailable")
	default:
		return err
	}
}

func (s *server) outlookRoutes(mux *http.ServeMux) {
	// Jeder Mitarbeiter sieht die Kalender, um sie Terminarten zuzuordnen und den eigenen zu verbinden.
	mux.HandleFunc("GET /v1/integrations/outlook", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		out, err := outlook.GetOverview(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: out}, err
	}))
	// Anmelden darf jeder Mitarbeiter mit seinem eigenen Konto; das Dienstkonto für Gruppenkalender nur Admins.
	mux.HandleFunc("POST /v1/integrations/outlook/connect", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		var in outlook.ConnectInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := outlook.StartConnect(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: out}, mapOutlookError(err)
	}))
	mux.HandleFunc("POST /v1/integrations/outlook/callback", s.staffExternal(identity.Role.CanTrack, func(ctx context.Context, actor database.Actor, body []byte, _ *http.Request) (result, error) {
		var in outlook.CallbackInput
		if err := json.Unmarshal(body, &in); err != nil {
			return result{}, fail(http.StatusBadRequest, "invalid_json")
		}
		out, err := outlook.CompleteConnect(ctx, s.pool, s.box, actor, in)
		return result{status: http.StatusOK, body: out}, mapOutlookError(err)
	}))
	mux.HandleFunc("GET /v1/integrations/outlook/mailboxes", s.staffExternal(identity.Role.CanManage, func(ctx context.Context, actor database.Actor, _ []byte, r *http.Request) (result, error) {
		out, err := outlook.Mailboxes(ctx, s.pool, s.box, actor, r.URL.Query().Get("q"))
		return result{status: http.StatusOK, body: map[string]any{"items": out}}, mapOutlookError(err)
	}))
	mux.HandleFunc("DELETE /v1/integrations/outlook/apps/{app}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if err := outlook.DeleteApp(c.ctx, c.tx, c.actor, c.req.PathValue("app")); err != nil {
			return result{}, mapOutlookError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))
	mux.HandleFunc("POST /v1/integrations/outlook/apps/{app}/test", s.staffExternal(identity.Role.CanManage, func(ctx context.Context, actor database.Actor, _ []byte, r *http.Request) (result, error) {
		out, err := outlook.TestApp(ctx, s.pool, s.box, actor, r.PathValue("app"))
		return result{status: http.StatusOK, body: out}, mapOutlookError(err)
	}))
	mux.HandleFunc("POST /v1/integrations/outlook/calendars", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in outlook.CalendarInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := outlook.AddSharedCalendar(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: out}, mapOutlookError(err)
	}))
	mux.HandleFunc("DELETE /v1/integrations/outlook/calendars/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := outlook.DeleteCalendar(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, mapOutlookError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))
	mux.HandleFunc("POST /v1/integrations/outlook/calendars/{id}/test", s.staffExternal(identity.Role.CanTrack, func(ctx context.Context, actor database.Actor, _ []byte, r *http.Request) (result, error) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil || id == uuid.Nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		out, err := outlook.TestCalendar(ctx, s.pool, s.box, actor, id)
		return result{status: http.StatusOK, body: out}, mapOutlookError(err)
	}))
	// Mailversand: Dienstkonto für Shared Mailboxes und je Mitarbeiter das eigene Postfach.
	mux.HandleFunc("GET /v1/integrations/outlook/mail", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		out, err := outlook.GetMailOverview(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("GET /v1/integrations/outlook/mail/mailboxes", s.staffExternal(identity.Role.CanManage, func(ctx context.Context, actor database.Actor, _ []byte, r *http.Request) (result, error) {
		out, err := outlook.MailMailboxes(ctx, s.pool, s.box, actor, r.URL.Query().Get("q"))
		return result{status: http.StatusOK, body: map[string]any{"items": out}}, mapOutlookError(err)
	}))
	mux.HandleFunc("DELETE /v1/integrations/outlook/mail/accounts/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		if err := outlook.DeleteMailAccount(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, mapOutlookError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))
	mux.HandleFunc("POST /v1/integrations/outlook/mail/accounts/{id}/test", s.staffExternal(identity.Role.CanTrack, func(ctx context.Context, actor database.Actor, body []byte, r *http.Request) (result, error) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil || id == uuid.Nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		to, err := testTo(body)
		if err != nil {
			return result{}, err
		}
		out, err := outlook.TestMailAccount(ctx, s.pool, s.box, actor, id, to)
		return result{status: http.StatusOK, body: out}, mapOutlookError(err)
	}))
	mux.HandleFunc("PUT /v1/integrations/outlook/mail/senders/{purpose}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in outlook.SenderInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := outlook.SetSender(c.ctx, c.tx, c.actor, c.req.PathValue("purpose"), in)
		return result{status: http.StatusOK, body: out}, mapOutlookError(err)
	}))
	mux.HandleFunc("DELETE /v1/integrations/outlook/mail/senders/{purpose}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		if err := outlook.DeleteSender(c.ctx, c.tx, c.actor, c.req.PathValue("purpose")); err != nil {
			return result{}, mapOutlookError(err)
		}
		return result{status: http.StatusOK, body: map[string]bool{"deleted": true}}, nil
	}))
	mux.HandleFunc("POST /v1/integrations/outlook/mail/senders/{purpose}/test", s.staffExternal(identity.Role.CanManage, func(ctx context.Context, actor database.Actor, body []byte, r *http.Request) (result, error) {
		to, err := testTo(body)
		if err != nil {
			return result{}, err
		}
		out, err := outlook.TestSender(ctx, s.pool, s.box, actor, r.PathValue("purpose"), to)
		return result{status: http.StatusOK, body: out}, mapOutlookError(err)
	}))
	mux.HandleFunc("PUT /v1/integrations/outlook/mail/senders/{purpose}/signature", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in signatureInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		html, err := outlook.SetSenderSignature(c.ctx, c.tx, c.actor, c.req.PathValue("purpose"), in.HTML)
		return result{status: http.StatusOK, body: signatureInput{HTML: html}}, mapOutlookError(err)
	}))
	mux.HandleFunc("PUT /v1/integrations/outlook/mail/legal-footer", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in signatureInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		html, err := outlook.SetLegalFooter(c.ctx, c.tx, c.actor, in.HTML)
		return result{status: http.StatusOK, body: signatureInput{HTML: html}}, mapOutlookError(err)
	}))
	mux.HandleFunc("PUT /v1/integrations/outlook/mail/senders/{purpose}/name", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in senderNameInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		name, err := outlook.SetSenderName(c.ctx, c.tx, c.actor, c.req.PathValue("purpose"), in.DisplayName)
		return result{status: http.StatusOK, body: senderNameInput{DisplayName: name}}, mapOutlookError(err)
	}))
	mux.HandleFunc("PUT /v1/integrations/outlook/mail/accounts/{id}/name", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in senderNameInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		name, err := outlook.SetAccountName(c.ctx, c.tx, c.actor, id, in.DisplayName)
		return result{status: http.StatusOK, body: senderNameInput{DisplayName: name}}, mapOutlookError(err)
	}))
	mux.HandleFunc("PUT /v1/integrations/outlook/mail/senders/{purpose}/inbox", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in struct {
			Sync            bool `json:"sync"`
			IntervalMinutes *int `json:"intervalMinutes,omitempty"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		if err := outlook.SetInboxSync(c.ctx, c.tx, c.actor, c.req.PathValue("purpose"), in.Sync, in.IntervalMinutes); err != nil {
			return result{}, mapOutlookError(err)
		}
		return result{status: http.StatusOK, body: in}, nil
	}))
	mux.HandleFunc("PUT /v1/integrations/outlook/mail/accounts/{id}/signature", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in signatureInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		html, err := outlook.SetAccountSignature(c.ctx, c.tx, c.actor, id, in.HTML)
		return result{status: http.StatusOK, body: signatureInput{HTML: html}}, mapOutlookError(err)
	}))
	// E-Mail-Protokoll: alle gesendeten und mitgelesenen E-Mails, Zuordnung zu Tickets.
	mux.HandleFunc("GET /v1/mail-messages", s.staff(identity.Role.CanTrack, list(outlook.ListMails)))
	mux.HandleFunc("GET /v1/mail-messages/{id}", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := outlook.GetMail(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("PUT /v1/mail-messages/{id}/ticket", s.staff(identity.Role.CanTrack, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in struct {
			TicketID *uuid.UUID `json:"ticketId"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := outlook.AssignMail(c.ctx, c.tx, c.actor, id, in.TicketID)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("POST /v1/bookings/{id}/outlook-sync", s.staffExternal(identity.Role.CanWriteSales, func(ctx context.Context, actor database.Actor, _ []byte, r *http.Request) (result, error) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil || id == uuid.Nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		ctx, cancel := context.WithTimeout(ctx, outlookSyncTimeout)
		defer cancel()
		out, err := s.calendars().SyncBooking(ctx, actor.TenantID, id)
		if err != nil && out.Status != "failed" {
			return result{}, err
		}
		return result{status: http.StatusOK, body: out}, nil
	}))
}

type senderNameInput struct {
	DisplayName string `json:"displayName"`
}

type signatureInput struct {
	HTML string `json:"html"`
}

// testTo liest die optionale Empfängeradresse einer Testmail.
func testTo(body []byte) (string, error) {
	var in struct {
		To string `json:"to"`
	}
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &in); err != nil {
			return "", fail(http.StatusBadRequest, "invalid_json")
		}
	}
	return in.To, nil
}
