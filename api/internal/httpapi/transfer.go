package httpapi

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/transfer"
)

// maxTransferArchive begrenzt hochgeladene Umzugsarchive; Belege und PDFs liegen darin.
const maxTransferArchive = 2 << 30

// transferRoutes ziehen einen Mandanten über die Einstellungen um: Archiv herunterladen und in
// einer anderen Instanz in den noch leeren Mandanten übernehmen. Beides braucht die
// Eigentümerrolle der Datenbank (MANDUO_OWNER_DATABASE_URL) und ist Inhabern vorbehalten.
func (s *server) transferRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/tenant/transfer", s.public(s.exportTransfer))
	mux.HandleFunc("POST /v1/tenant/transfer", s.public(s.importTransfer))
}

type transferSummary struct {
	Tenant string `json:"tenant"`
	Tables int    `json:"tables"`
	Rows   int64  `json:"rows"`
}

// transferOwner prüft, dass der Inhaber im echten Mandanten anfragt, und protokolliert action.
func (s *server) transferOwner(r *http.Request, action string) (database.Actor, error) {
	principal, err := s.auth.Authenticate(r)
	if err != nil {
		return database.Actor{}, err
	}
	if r.Header.Get("X-Manduo-Sandbox") == "1" {
		return database.Actor{}, fail(http.StatusForbidden, "sandbox_unavailable")
	}
	tenant, err := s.requestTenant(r, principal)
	if err != nil {
		return database.Actor{}, err
	}
	var actor database.Actor
	err = database.WithTenant(r.Context(), s.pool, principal, tenant, func(tx pgx.Tx, a database.Actor) error {
		if a.Role != identity.Owner {
			return fail(http.StatusForbidden, "forbidden")
		}
		actor = a
		if action == "" {
			return nil
		}
		return database.Audit(r.Context(), tx, a, action, "tenant", a.TenantID)
	})
	return actor, err
}

func transferConn(ctx context.Context) (*pgx.Conn, error) {
	dsn := os.Getenv("MANDUO_OWNER_DATABASE_URL")
	if dsn == "" {
		return nil, fail(http.StatusServiceUnavailable, "transfer_unavailable")
	}
	return pgx.Connect(ctx, dsn)
}

func (s *server) exportTransfer(w http.ResponseWriter, r *http.Request) (result, error) {
	// Das Archiv entsteht vollständig, bevor die Antwort beginnt; das dauert bei vielen Belegen.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	a, err := s.transferOwner(r, "tenant.transfer_exported")
	if err != nil {
		return result{}, err
	}
	conn, err := transferConn(r.Context())
	if err != nil {
		return result{}, err
	}
	defer conn.Close(context.WithoutCancel(r.Context()))
	var slug string
	if err := conn.QueryRow(r.Context(), `SELECT slug FROM tenants WHERE id = $1`, a.TenantID).Scan(&slug); err != nil {
		return result{}, err
	}
	// Erst in eine Datei: Ein Fehler kommt so als Problem an und nicht als halbes Archiv.
	f, err := os.CreateTemp("", "manduo-transfer-*.tar.gz")
	if err != nil {
		return result{}, err
	}
	cleanup := func() { f.Close(); os.Remove(f.Name()) }
	if _, err := transfer.Export(r.Context(), conn, slug, f); err != nil {
		cleanup()
		return result{}, mapTransferError(err)
	}
	size, err := f.Seek(0, io.SeekCurrent)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		cleanup()
		return result{}, err
	}
	name := "manduo-" + slug + "-" + time.Now().Format(time.DateOnly) + ".tar.gz"
	return result{
		status: http.StatusOK,
		header: map[string]string{
			"Content-Type":           "application/gzip",
			"Content-Length":         strconv.FormatInt(size, 10),
			"Content-Disposition":    mime.FormatMediaType("attachment", map[string]string{"filename": name}),
			"X-Content-Type-Options": "nosniff",
		},
		stream: func(w http.ResponseWriter) error {
			defer cleanup()
			_, err := io.Copy(w, f)
			return err
		},
	}, nil
}

func (s *server) importTransfer(w http.ResponseWriter, r *http.Request) (result, error) {
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(time.Now().Add(time.Hour))
	_ = controller.SetWriteDeadline(time.Time{})
	a, err := s.transferOwner(r, "")
	if err != nil {
		return result{}, err
	}
	conn, err := transferConn(r.Context())
	if err != nil {
		return result{}, err
	}
	defer conn.Close(context.WithoutCancel(r.Context()))
	// Erst vollständig empfangen, damit ein langsamer Upload keine Transaktion offen hält.
	f, err := os.CreateTemp("", "manduo-transfer-*.tar.gz")
	if err != nil {
		return result{}, err
	}
	defer func() { f.Close(); os.Remove(f.Name()) }()
	if _, err := io.Copy(f, http.MaxBytesReader(w, r.Body, maxTransferArchive)); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return result{}, fail(http.StatusRequestEntityTooLarge, "body_too_large")
		}
		return result{}, fail(http.StatusBadRequest, "body_unreadable")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return result{}, err
	}
	m, err := transfer.Replace(r.Context(), conn, a.TenantID, a.UserID, f)
	if err != nil {
		return result{}, mapTransferError(err)
	}
	out := transferSummary{Tenant: m.Tenants[0].Name, Tables: len(m.Tables)}
	for _, t := range m.Tables {
		out.Rows += t.Rows
	}
	s.log.Info("tenant transfer imported", "tenant", m.Tenants[0].ID, "replaced", a.TenantID, "rows", out.Rows)
	return result{status: http.StatusOK, body: out}, nil
}

func mapTransferError(err error) error {
	switch {
	case errors.Is(err, transfer.ErrNotEmpty):
		return fail(http.StatusConflict, "tenant_not_empty")
	case errors.Is(err, transfer.ErrSchemaNewer):
		return fail(http.StatusConflict, "transfer_schema_newer")
	case errors.Is(err, transfer.ErrTenantExists):
		return fail(http.StatusConflict, "tenant_exists")
	case errors.Is(err, transfer.ErrSandbox):
		return fail(http.StatusConflict, "sandbox_unavailable")
	case errors.Is(err, transfer.ErrFormat), errors.Is(err, transfer.ErrChecksum), errors.Is(err, transfer.ErrUnknownColumn):
		return fail(http.StatusUnprocessableEntity, "transfer_invalid")
	}
	return err
}
