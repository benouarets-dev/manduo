package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/printing"
)

// printHub weckt verbundene Gateways eines Mandanten, sobald es neue Aufträge gibt.
// Ohne Weckruf prüft jedes Gateway ohnehin bei jedem Lebenszeichen.
type printHub struct {
	mu   sync.Mutex
	subs map[uuid.UUID]map[chan struct{}]struct{}
}

func newPrintHub() *printHub {
	return &printHub{subs: map[uuid.UUID]map[chan struct{}]struct{}{}}
}

func (h *printHub) subscribe(tenant uuid.UUID) (chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	if h.subs[tenant] == nil {
		h.subs[tenant] = map[chan struct{}]struct{}{}
	}
	h.subs[tenant][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[tenant], ch)
		h.mu.Unlock()
	}
}

func (h *printHub) notify(tenant uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[tenant] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Nachrichten im Protobuf-JSON-Format (proto/manduo/printgateway/v1/gateway.proto).
type gatewayMessage struct {
	Hello *struct {
		Version      string                    `json:"version"`
		Hostname     string                    `json:"hostname"`
		Printers     []printing.GatewayPrinter `json:"printers"`
		ActiveJobIDs []string                  `json:"activeJobIds"`
	} `json:"hello,omitempty"`
	Heartbeat *struct {
		Printers []printing.GatewayPrinter `json:"printers"`
	} `json:"heartbeat,omitempty"`
	JobUpdate *struct {
		JobID        string `json:"jobId"`
		State        string `json:"state"`
		PagesPrinted int32  `json:"pagesPrinted"`
		Message      string `json:"message"`
	} `json:"jobUpdate,omitempty"`
}

type serverMessage struct {
	Welcome *struct {
		GatewayID        string `json:"gatewayId"`
		TenantID         string `json:"tenantId"`
		HeartbeatSeconds int32  `json:"heartbeatSeconds"`
	} `json:"welcome,omitempty"`
	AssignJob *printing.Assignment `json:"assignJob,omitempty"`
	CancelJob *struct {
		JobID string `json:"jobId"`
	} `json:"cancelJob,omitempty"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func errorMessage(code, message string) serverMessage {
	var m serverMessage
	m.Error = &struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{code, message}
	return m
}

// gatewayAuth prüft „Authorization: Bearer mpg_<gatewayId>_<secret>“.
func (s *server) gatewayAuth(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	return printing.AuthenticateGateway(r.Context(), s.pool, bearerToken(r.Header.Get("Authorization")))
}

func bearerToken(header string) string {
	token, _ := strings.CutPrefix(header, "Bearer ")
	return strings.TrimSpace(token)
}

func (s *server) printGatewayRoutes(mux *http.ServeMux) {
	// Kopplung: Code gegen Zugangsdaten (ohne Anmeldung, der Code ist kurzlebig).
	mux.HandleFunc("POST /v1/print-gateway/pair", s.public(func(w http.ResponseWriter, r *http.Request) (result, error) {
		body, err := s.readBody(w, r)
		if err != nil {
			return result{}, err
		}
		var in struct {
			Code     string `json:"code"`
			Hostname string `json:"hostname"`
			Version  string `json:"version"`
		}
		if err := decode(call{body: body}, &in); err != nil {
			return result{}, err
		}
		out, err := printing.PairGateway(r.Context(), s.pool, in.Code, in.Hostname, in.Version)
		if errors.Is(err, printing.ErrGatewayAuth) {
			return result{}, fail(http.StatusUnauthorized, "pairing_invalid")
		}
		return result{status: http.StatusOK, body: out}, err
	}))

	// Druckdatei des zugewiesenen Auftrags (Trennseite und Brief).
	mux.HandleFunc("GET /v1/print-gateway/jobs/{id}/file", s.public(func(w http.ResponseWriter, r *http.Request) (result, error) {
		tenant, gateway, err := s.gatewayAuth(r)
		if err != nil {
			return result{}, fail(http.StatusUnauthorized, "gateway_unauthorized")
		}
		job, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			return result{}, fail(http.StatusBadRequest, "invalid_id")
		}
		content, err := printing.GatewayFile(r.Context(), s.pool, tenant, gateway, job)
		if errors.Is(err, customers.ErrNotFound) {
			return result{}, fail(http.StatusNotFound, "not_found")
		}
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusOK, body: content, header: map[string]string{
			"Content-Type":           "application/pdf",
			"Content-Disposition":    `attachment; filename="druck-` + job.String() + `.pdf"`,
			"X-Content-Type-Options": "nosniff",
			"Cache-Control":          "no-store",
		}}, nil
	}))

	mux.HandleFunc("GET /v1/print-gateway/ws", s.printGatewaySocket)

	// Verwaltung: Gateways koppeln, sperren, Standarddrucker wählen.
	mux.HandleFunc("GET /v1/print/gateways", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		items, err := printing.ListGateways(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/print/gateways", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in struct {
			Name string `json:"name"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := printing.CreateGateway(c.ctx, c.tx, c.actor, in.Name)
		return result{status: http.StatusCreated, body: out}, err
	}))
	mux.HandleFunc("POST /v1/print/gateways/{id}/pairing-code", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		out, err := printing.NewPairingCode(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: out}, err
	}))
	mux.HandleFunc("POST /v1/print/gateways/{id}/revoke", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		tenant := c.actor.TenantID
		return result{status: http.StatusNoContent, afterCommit: func() { s.printHub.notify(tenant) }},
			printing.RevokeGateway(c.ctx, c.tx, c.actor, id)
	}))
	mux.HandleFunc("PUT /v1/print/printers/default", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		var in struct {
			GatewayID uuid.UUID `json:"gatewayId"`
			PrinterID string    `json:"printerId"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		return result{status: http.StatusNoContent}, printing.SetDefaultPrinter(c.ctx, c.tx, c.actor, in.GatewayID, in.PrinterID)
	}))
}

// printGatewaySocket ist der WebSocket-Transport: Nachrichten als Protobuf-JSON.
func (s *server) printGatewaySocket(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r.Header.Get("Authorization"))
	tenant, gateway, err := printing.AuthenticateGateway(r.Context(), s.pool, token)
	if err != nil {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"type":"about:blank","title":"Unauthorized","status":401,"code":"gateway_unauthorized"}`))
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	incoming := make(chan gatewayMessage)
	readErr := make(chan error, 1)
	go func() {
		for {
			var m gatewayMessage
			if err := wsjson.Read(ctx, conn, &m); err != nil {
				readErr <- err
				return
			}
			select {
			case incoming <- m:
			case <-ctx.Done():
				return
			}
		}
	}()
	send := func(m serverMessage) error {
		wctx, done := context.WithTimeout(ctx, 10*time.Second)
		defer done()
		return wsjson.Write(wctx, conn, m)
	}
	switch err := s.runGatewaySession(ctx, token, tenant, gateway, incoming, readErr, send); {
	case errors.Is(err, errHeartbeatMissing):
		_ = conn.Close(websocket.StatusPolicyViolation, "heartbeat missing")
	case errors.Is(err, printing.ErrGatewayAuth):
		_ = conn.Close(websocket.StatusPolicyViolation, "gateway revoked")
	case err != nil:
		_ = conn.Close(websocket.StatusInternalError, "server error")
	}
}

var errHeartbeatMissing = errors.New("gateway heartbeat missing")

// runGatewaySession hält die Sitzung eines Gateways unabhängig vom Transport (WebSocket, gRPC):
// Hello → Welcome, dann Aufträge zuweisen, Rückmeldungen verarbeiten und zurückgezogene
// Aufträge abbrechen. Sie endet mit dem Lesefehler des Transports oder einem Serverfehler.
func (s *server) runGatewaySession(ctx context.Context, token string, tenant, gateway uuid.UUID, incoming <-chan gatewayMessage, readErr <-chan error, send func(serverMessage) error) error {
	wake, unsubscribe := s.printHub.subscribe(tenant)
	defer unsubscribe()
	log := s.log.With("gateway", gateway.String(), "tenant", tenant.String())

	var current uuid.UUID
	greeted := false
	lastSeen := time.Now()
	assign := func() error {
		if !greeted {
			return nil
		}
		if current != uuid.Nil {
			ok, err := printing.StillAssigned(ctx, s.pool, tenant, gateway, current)
			if err != nil {
				return err
			}
			if ok {
				return nil
			}
			// Die Verwaltung hat den Auftrag zurückgestellt oder beendet.
			var m serverMessage
			m.CancelJob = &struct {
				JobID string `json:"jobId"`
			}{current.String()}
			current = uuid.Nil
			if err := send(m); err != nil {
				return err
			}
		}
		next, err := printing.NextAssignment(ctx, s.pool, tenant, gateway)
		if err != nil || next == nil {
			return err
		}
		current = uuid.MustParse(next.JobID)
		return send(serverMessage{AssignJob: next})
	}

	// Das Token wird vor jedem Schritt erneut geprüft: Sperren oder neu Koppeln beendet auch eine
	// schon offene Verbindung (die Sperre weckt die Sitzung über den Hub).
	stillValid := func() error {
		t, g, err := printing.AuthenticateGateway(ctx, s.pool, token)
		if err == nil && (t != tenant || g != gateway) {
			err = printing.ErrGatewayAuth
		}
		return err
	}

	ticker := time.NewTicker(printing.HeartbeatSeconds * time.Second)
	defer ticker.Stop()
	for {
		var err error
		select {
		case <-readErr:
			return nil
		case <-ctx.Done():
			return nil
		case <-wake:
			if err = stillValid(); err == nil {
				err = assign()
			}
		case <-ticker.C:
			if time.Since(lastSeen) > 3*printing.HeartbeatSeconds*time.Second {
				return errHeartbeatMissing
			}
			if err = stillValid(); err == nil {
				err = assign()
			}
		case m := <-incoming:
			lastSeen = time.Now()
			if err = stillValid(); err != nil {
				break
			}
			switch {
			case m.Hello != nil:
				err = printing.HelloGateway(ctx, s.pool, tenant, gateway, m.Hello.Printers, m.Hello.Hostname, m.Hello.Version, m.Hello.ActiveJobIDs)
				if err == nil {
					greeted = true
					for _, raw := range m.Hello.ActiveJobIDs {
						if id, perr := uuid.Parse(raw); perr == nil {
							current = id
						}
					}
					var welcome serverMessage
					welcome.Welcome = &struct {
						GatewayID        string `json:"gatewayId"`
						TenantID         string `json:"tenantId"`
						HeartbeatSeconds int32  `json:"heartbeatSeconds"`
					}{gateway.String(), tenant.String(), printing.HeartbeatSeconds}
					if err = send(welcome); err == nil {
						err = assign()
					}
				}
			case m.Heartbeat != nil:
				if err = printing.ReportPrinters(ctx, s.pool, tenant, gateway, m.Heartbeat.Printers, "", ""); err == nil {
					err = assign()
				}
			case m.JobUpdate != nil:
				id, perr := uuid.Parse(m.JobUpdate.JobID)
				if perr != nil {
					err = send(errorMessage("invalid_job", "Unbekannter Auftrag."))
					break
				}
				uerr := printing.GatewayJobUpdate(ctx, s.pool, tenant, gateway, id, m.JobUpdate.State, m.JobUpdate.Message)
				switch {
				case errors.Is(uerr, customers.ErrNotFound):
					err = send(errorMessage("job_not_assigned", "Der Auftrag ist diesem Gateway nicht (mehr) zugewiesen."))
				case uerr != nil:
					err = uerr
				default:
					switch m.JobUpdate.State {
					case "JOB_STATE_PRINTED", "JOB_STATE_FAILED", "JOB_STATE_REJECTED":
						if id == current {
							current = uuid.Nil
						}
						err = assign()
					}
				}
			default:
				err = send(errorMessage("unknown_message", "Erwartet: hello, heartbeat oder jobUpdate."))
			}
		}
		if errors.Is(err, printing.ErrGatewayAuth) {
			return err
		}
		if err != nil {
			log.Warn("print gateway", "err", err)
			return err
		}
	}
}
