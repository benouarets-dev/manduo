package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/printing"
)

const (
	downloadLifetime = time.Minute
	downloadPurpose  = "manduo:document-download:v1"
	maxDownloadToken = 4096
)

var downloadUnavailable = fail(http.StatusNotFound, "download_unavailable")

// Der Link trägt den geprüften Zugriffskontext für eine Fassung oder ein Brand-Kit.
type downloadGrant struct {
	Principal       identity.Principal
	TenantID        uuid.UUID
	UserID          uuid.UUID
	CustomerID      uuid.UUID
	ContactID       uuid.UUID
	DocumentID      uuid.UUID
	BrandCustomerID uuid.UUID
	PrintJobID      uuid.UUID `json:",omitempty"`
	// PrintFile: Druckdatei mit Trennseite statt des hochgeladenen PDFs (nur Verwaltung).
	PrintFile bool `json:",omitempty"`
	// PrintJobIDs: Sammeldruck mehrerer Aufträge (nur Verwaltung).
	PrintJobIDs []uuid.UUID `json:",omitempty"`
	Version     int
	Download    bool
	ExpiresAt   int64
}

func (s *server) documentFileLink(c call) (result, error) {
	id, version, download, err := fileRequest(c)
	if err != nil {
		return result{}, err
	}
	version, err = collab.ResolveVersion(c.ctx, c.tx, c.actor, id, version)
	if err != nil {
		return result{}, err
	}
	return s.issueDownload(c, downloadGrant{DocumentID: id, Version: version, Download: download})
}

func (s *server) brandArchiveLink(c call) (result, error) {
	id, err := customerID(c)
	if err != nil {
		return result{}, err
	}
	if _, err := customers.Get(c.ctx, c.tx, c.actor, id); err != nil {
		return result{}, err
	}
	return s.issueDownload(c, downloadGrant{BrandCustomerID: id, Download: true})
}

func (s *server) issueDownload(c call, grant downloadGrant) (result, error) {
	expires := time.Now().Add(downloadLifetime).Truncate(time.Second)
	grant.Principal = c.principal
	grant.TenantID = c.actor.Home()
	grant.UserID = c.actor.UserID
	grant.CustomerID = c.actor.CustomerID
	grant.ContactID = c.actor.ContactID
	grant.ExpiresAt = expires.Unix()
	payload, err := json.Marshal(grant)
	if err != nil {
		return result{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(s.box.Seal(string(payload), downloadPurpose))
	if len(token) > maxDownloadToken {
		return result{}, errors.New("download grant exceeds size limit")
	}
	body := struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expiresAt"`
	}{token, expires}
	return result{status: http.StatusOK, body: body}, nil
}

func (s *server) openDownloadGrant(token string, now time.Time) (downloadGrant, error) {
	var grant downloadGrant
	if len(token) > maxDownloadToken {
		return grant, downloadUnavailable
	}
	sealed, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil {
		return grant, downloadUnavailable
	}
	payload, err := s.box.Open(sealed, downloadPurpose)
	if err != nil || json.Unmarshal([]byte(payload), &grant) != nil || grant.ExpiresAt <= now.Unix() {
		return grant, downloadUnavailable
	}
	document := grant.DocumentID != uuid.Nil && grant.Version > 0 && grant.BrandCustomerID == uuid.Nil && grant.PrintJobID == uuid.Nil
	archive := grant.BrandCustomerID != uuid.Nil && grant.DocumentID == uuid.Nil && grant.Version == 0 && grant.PrintJobID == uuid.Nil
	printJob := grant.PrintJobID != uuid.Nil && grant.DocumentID == uuid.Nil && grant.BrandCustomerID == uuid.Nil && grant.Version == 0 && len(grant.PrintJobIDs) == 0
	printBatch := len(grant.PrintJobIDs) > 0 && grant.PrintJobID == uuid.Nil && grant.DocumentID == uuid.Nil && grant.BrandCustomerID == uuid.Nil && grant.Version == 0
	if !document && !archive && !printJob && !printBatch {
		return grant, downloadUnavailable
	}
	return grant, nil
}

func (s *server) redeemDownload(w http.ResponseWriter, r *http.Request) (result, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxDownloadToken+64))
	if err != nil {
		return result{}, downloadUnavailable
	}
	var in struct {
		Token string `json:"token"`
	}
	if err := decode(call{body: body}, &in); err != nil {
		return result{}, downloadUnavailable
	}
	grant, err := s.openDownloadGrant(in.Token, time.Now())
	if err != nil {
		return result{}, err
	}

	var f collab.File
	load := func(tx pgx.Tx, actor database.Actor) error {
		if actor.UserID != grant.UserID || actor.ContactID != grant.ContactID {
			return downloadUnavailable
		}
		var err error
		if len(grant.PrintJobIDs) > 0 && grant.CustomerID == uuid.Nil {
			f, err = printing.BatchPrintFile(r.Context(), tx, actor, grant.PrintJobIDs)
		} else if grant.PrintJobID != uuid.Nil && grant.PrintFile && grant.CustomerID == uuid.Nil {
			f, err = printing.JobPrintFile(r.Context(), tx, actor, grant.PrintJobID)
		} else if grant.PrintJobID != uuid.Nil {
			f, err = printing.JobFile(r.Context(), tx, actor, grant.PrintJobID)
		} else if grant.BrandCustomerID != uuid.Nil {
			f, err = collab.Archive(r.Context(), tx, actor, grant.BrandCustomerID)
		} else {
			f, err = collab.Content(r.Context(), tx, actor, grant.DocumentID, grant.Version)
		}
		return err
	}
	if grant.CustomerID == uuid.Nil {
		err = database.WithTenant(r.Context(), s.pool, grant.Principal, grant.TenantID, load)
	} else {
		err = database.WithPortal(r.Context(), s.pool, grant.Principal, grant.TenantID, grant.CustomerID, load)
	}
	if err != nil {
		if errors.Is(err, database.ErrNoAccess) || errors.Is(err, database.ErrUnknownUser) ||
			errors.Is(err, customers.ErrNotFound) || errors.Is(err, pgx.ErrNoRows) {
			return result{}, downloadUnavailable
		}
		return result{}, err
	}
	return fileResult(f, grant.Download), nil
}

// printJobFileLink gibt das hochgeladene PDF eines Druckauftrags nur über die Download-Domain heraus.
func (s *server) printJobFileLink(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	if _, err := printing.JobFile(c.ctx, c.tx, c.actor, id); err != nil {
		return result{}, err
	}
	return s.issueDownload(c, downloadGrant{PrintJobID: id, Download: true})
}

// printJobPrintFileLink gibt die Druckdatei (Trennseite und Brief) über die Download-Domain heraus.
func (s *server) printJobPrintFileLink(c call) (result, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return result{}, err
	}
	if _, err := printing.JobFile(c.ctx, c.tx, c.actor, id); err != nil {
		return result{}, err
	}
	return s.issueDownload(c, downloadGrant{PrintJobID: id, PrintFile: true, Download: true})
}

// printBatchFileLink gibt den Sammeldruck (je Auftrag Trennseite und Brief) über die Download-Domain heraus.
func (s *server) printBatchFileLink(c call) (result, error) {
	ids, err := queryIDs(c, "id")
	if err != nil {
		return result{}, err
	}
	if len(ids) == 0 || len(ids) > printing.MaxBatch {
		return result{}, fail(http.StatusBadRequest, "invalid_id")
	}
	for _, id := range ids {
		if _, err := printing.JobFile(c.ctx, c.tx, c.actor, id); err != nil {
			return result{}, err
		}
	}
	return s.issueDownload(c, downloadGrant{PrintJobIDs: ids, Download: true})
}

func queryIDs(c call, name string) ([]uuid.UUID, error) {
	values := c.req.URL.Query()[name]
	out := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil {
			return nil, fail(http.StatusBadRequest, "invalid_id")
		}
		out = append(out, id)
	}
	return out, nil
}
