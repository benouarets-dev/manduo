package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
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
type gatewayHello struct {
	Version         string                    `json:"version"`
	Hostname        string                    `json:"hostname"`
	Printers        []printing.GatewayPrinter `json:"printers"`
	ActiveJobIDs    []string                  `json:"activeJobIds"`
	MaxParallelJobs int32                     `json:"maxParallelJobs"`
	Capabilities    []string                  `json:"capabilities"`
}

type gatewayMessage struct {
	Hello     *gatewayHello `json:"hello,omitempty"`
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
	DashboardAccess *dashboardAccess `json:"dashboardAccess,omitempty"`
}

// dashboardAccess ersetzt beim Gateway die Liste der Dashboard-Zugänge (leer = alle entzogen).
type dashboardAccess struct {
	Keys []printing.TotpKey `json:"keys"`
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
	// Dashboard-Zugang (TOTP): Das Geheimnis gibt es nur in der Antwort auf das Erzeugen.
	mux.HandleFunc("GET /v1/print/gateways/{id}/dashboard-keys", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		items, err := printing.ListDashboardKeys(c.ctx, c.tx, c.actor, id)
		return result{status: http.StatusOK, body: map[string]any{"items": items}}, err
	}))
	mux.HandleFunc("POST /v1/print/gateways/{id}/dashboard-keys", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in struct {
			Label string `json:"label"`
		}
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := printing.CreateDashboardKey(c.ctx, c.tx, c.actor, s.box, id, in.Label)
		tenant := c.actor.TenantID
		return result{status: http.StatusCreated, body: out, header: map[string]string{"Cache-Control": "no-store"},
			afterCommit: func() { s.printHub.notify(tenant) }}, err
	}))
	mux.HandleFunc("DELETE /v1/print/gateways/{id}/dashboard-keys/{keyId}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		key, err := pathID(c, "keyId")
		if err != nil {
			return result{}, err
		}
		tenant := c.actor.TenantID
		return result{status: http.StatusNoContent, afterCommit: func() { s.printHub.notify(tenant) }},
			printing.DeleteDashboardKey(c.ctx, c.tx, c.actor, id, key)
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
// Hello → Welcome, dann Aufträge zuweisen (mehrere parallel, höchstens einer je Drucker),
// Rückmeldungen verarbeiten, zurückgezogene oder umgebuchte Aufträge abbrechen und die
// Dashboard-Zugänge aktuell halten. Sie endet mit dem Lesefehler des Transports oder einem Serverfehler.
func (s *server) runGatewaySession(ctx context.Context, token string, tenant, gateway uuid.UUID, incoming <-chan gatewayMessage, readErr <-chan error, send func(serverMessage) error) error {
	wake, unsubscribe := s.printHub.subscribe(tenant)
	defer unsubscribe()
	log := s.log.With("gateway", gateway.String(), "tenant", tenant.String())

	current := map[uuid.UUID]struct{}{}
	greeted := false
	// Dashboard-Zugänge nur an Gateways, die sie kennen; access ist die Kennung der gesendeten Liste.
	totp, accessSent := false, false
	access := ""
	lastSeen := time.Now()
	syncAccess := func() error {
		if !totp || s.box == nil {
			return nil
		}
		last := access
		if !accessSent {
			last = "\x00"
		}
		keys, version, changed, err := printing.DashboardAccessFor(ctx, s.pool, s.box, tenant, gateway, last)
		if err != nil || !changed {
			return err
		}
		if err := send(serverMessage{DashboardAccess: &dashboardAccess{Keys: keys}}); err != nil {
			return err
		}
		access, accessSent = version, true
		return nil
	}
	assign := func() error {
		if !greeted {
			return nil
		}
		if err := syncAccess(); err != nil {
			return err
		}
		if len(current) > 0 {
			ids := make([]uuid.UUID, 0, len(current))
			for id := range current {
				ids = append(ids, id)
			}
			still, err := printing.StillAssigned(ctx, s.pool, tenant, gateway, ids)
			if err != nil {
				return err
			}
			for _, id := range ids {
				if still[id] {
					continue
				}
				// Die Verwaltung hat den Auftrag zurückgestellt oder beendet, oder er wurde umgebucht.
				delete(current, id)
				var m serverMessage
				m.CancelJob = &struct {
					JobID string `json:"jobId"`
				}{id.String()}
				if err := send(m); err != nil {
					return err
				}
			}
		}
		next, err := printing.NextAssignments(ctx, s.pool, tenant, gateway)
		if err != nil {
			return err
		}
		for i := range next {
			current[uuid.MustParse(next[i].JobID)] = struct{}{}
			if err := send(serverMessage{AssignJob: &next[i]}); err != nil {
				return err
			}
		}
		return nil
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
				// Aufträge ausgefallener Gateways desselben Mandanten übernehmen.
				if _, err = printing.RebookTenant(ctx, s.pool, tenant); err == nil {
					err = assign()
				}
			}
		case m := <-incoming:
			lastSeen = time.Now()
			if err = stillValid(); err != nil {
				break
			}
			switch {
			case m.Hello != nil:
				h := m.Hello
				var kept []uuid.UUID
				kept, err = printing.HelloGateway(ctx, s.pool, tenant, gateway, printing.Hello{
					Hostname: h.Hostname, Version: h.Version, Printers: h.Printers, ActiveJobIDs: h.ActiveJobIDs,
					MaxParallelJobs: h.MaxParallelJobs, Capabilities: h.Capabilities,
				})
				if err == nil {
					greeted = true
					current = map[uuid.UUID]struct{}{}
					for _, id := range kept {
						current[id] = struct{}{}
					}
					// Aufträge, die das Gateway nennt, die aber nicht mehr bei ihm liegen: abbrechen.
					for _, raw := range h.ActiveJobIDs {
						if id, perr := uuid.Parse(raw); perr == nil {
							if _, ok := current[id]; !ok {
								current[id] = struct{}{}
							}
						}
					}
					totp = slices.Contains(h.Capabilities, printing.CapabilityDashboardTOTP)
					accessSent = false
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
					delete(current, id)
					err = send(errorMessage("job_not_assigned", "Der Auftrag ist diesem Gateway nicht (mehr) zugewiesen."))
				case uerr != nil:
					err = uerr
				default:
					switch m.JobUpdate.State {
					case "JOB_STATE_PRINTED", "JOB_STATE_FAILED", "JOB_STATE_REJECTED":
						delete(current, id)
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
