package stalwart

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrMailboxExportUnavailable = errors.New("Stalwart mailbox export unavailable")

const mailCapability = "urn:ietf:params:jmap:mail"

type MailboxExport struct {
	Email       string
	client      *apiClient
	account     string
	downloadURL string
	folders     []json.RawMessage
	first       exportPage
}

type exportMessage struct {
	ID         string          `json:"id"`
	BlobID     string          `json:"blobId"`
	MailboxIDs map[string]bool `json:"mailboxIds"`
	Keywords   map[string]bool `json:"keywords"`
	ReceivedAt time.Time       `json:"receivedAt"`
}

type exportPage struct {
	state    string
	messages []exportMessage
}

func PrepareMailboxExport(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, id uuid.UUID) (*MailboxExport, error) {
	if !a.IsPortal() || a.ContactRole != identity.ContactAdmin {
		return nil, database.ErrNoAccess
	}
	m := Mailbox{Status: "suspended"}
	err := tx.QueryRow(ctx, `
SELECT email,principal_name FROM customer_stalwart_mailboxes
WHERE tenant_id=$1 AND customer_id=$2 AND id=$3 AND license_suspended AND status='suspended'
AND license_export_customer_id=customer_id AND license_export_principal=principal_name
AND license_export_until>clock_timestamp()
FOR SHARE`, a.TenantID, a.CustomerID, id).Scan(&m.Email, &m.PrincipalName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, customers.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	client, err := loadClient(ctx, tx, a, box)
	if err != nil || client == nil {
		return nil, ErrMailboxExportUnavailable
	}
	account, err := client.mailboxAccount(ctx, m)
	if err != nil {
		return nil, ErrMailboxExportUnavailable
	}
	if enabled := account.enabled(); enabled != nil && *enabled {
		return nil, ErrMailboxExportUnavailable
	}
	status, raw, err := client.do(ctx, http.MethodGet, "/jmap/session", nil)
	if err != nil || status != http.StatusOK {
		return nil, ErrMailboxExportUnavailable
	}
	var session struct {
		DownloadURL string `json:"downloadUrl"`
	}
	if json.Unmarshal(raw, &session) != nil ||
		!strings.Contains(session.DownloadURL, "{accountId}") ||
		!strings.Contains(session.DownloadURL, "{blobId}") {
		return nil, ErrMailboxExportUnavailable
	}
	export := &MailboxExport{Email: m.Email, client: client, account: account.ID, downloadURL: session.DownloadURL}
	if _, err := export.blobURL("test"); err != nil {
		return nil, err
	}
	export.first, err = export.page(ctx, 0, true)
	if err != nil {
		return nil, err
	}
	if err := database.Audit(ctx, tx, a, "stalwart.mailbox_export_started", "stalwart_mailbox", id); err != nil {
		return nil, err
	}
	return export, nil
}

func (e *MailboxExport) page(ctx context.Context, position int, withFolders bool) (exportPage, error) {
	const queryMethod, getMethod = "Email/query", "Email/get"
	calls := [][]any{
		{queryMethod, map[string]any{"accountId": e.account, "position": position, "limit": 100}, "query"},
		{getMethod, map[string]any{
			"accountId":  e.account,
			"#ids":       map[string]any{"resultOf": "query", "name": queryMethod, "path": "/ids"},
			"properties": []string{"id", "blobId", "mailboxIds", "keywords", "receivedAt"},
		}, "get"},
	}
	if withFolders {
		calls = append(calls, []any{"Mailbox/get", map[string]any{
			"accountId": e.account, "properties": []string{"id", "name", "parentId", "role", "sortOrder"},
		}, "folders"})
	}
	res, _, err := e.client.callJMAP(ctx, calls, mailCapability)
	if err != nil {
		return exportPage{}, ErrMailboxExportUnavailable
	}
	var query struct {
		AccountID  string
		QueryState string
		Position   int
		IDs        []string
	}
	var mail struct {
		AccountID string
		List      []exportMessage
	}
	if decodeJMAPResult(res, "query", queryMethod, &query) != nil ||
		query.AccountID != e.account || query.QueryState == "" || query.IDs == nil ||
		(len(query.IDs) > 0 && query.Position != position) ||
		decodeJMAPResult(res, "get", getMethod, &mail) != nil ||
		mail.AccountID != e.account || len(mail.List) != len(query.IDs) {
		return exportPage{}, ErrMailboxExportUnavailable
	}
	wanted := make(map[string]bool, len(query.IDs))
	for _, id := range query.IDs {
		wanted[id] = true
	}
	for _, msg := range mail.List {
		if !wanted[msg.ID] || msg.BlobID == "" {
			return exportPage{}, ErrMailboxExportUnavailable
		}
		delete(wanted, msg.ID)
	}
	if withFolders {
		var folders struct {
			AccountID string
			List      []json.RawMessage
		}
		if decodeJMAPResult(res, "folders", "Mailbox/get", &folders) != nil ||
			folders.AccountID != e.account || folders.List == nil {
			return exportPage{}, ErrMailboxExportUnavailable
		}
		e.folders = folders.List
	}
	return exportPage{state: query.QueryState, messages: mail.List}, nil
}

// blobURL only sends credentials to the configured Stalwart origin.
func (e *MailboxExport) blobURL(id string) (*url.URL, error) {
	base, err := url.Parse(e.client.baseURL)
	if err != nil {
		return nil, ErrMailboxExportUnavailable
	}
	raw := strings.NewReplacer(
		"{accountId}", url.PathEscape(e.account),
		"{blobId}", url.PathEscape(id),
		"{name}", "nachricht.eml",
		"{type}", "message%2Frfc822",
	).Replace(e.downloadURL)
	u, err := base.Parse(raw)
	if err != nil || u.Scheme != base.Scheme || u.Host != base.Host || u.User != nil || u.Fragment != "" ||
		strings.ContainsAny(raw, "{}") {
		return nil, ErrMailboxExportUnavailable
	}
	return u, nil
}

func zipJSON(archive *zip.Writer, name string, value any) error {
	entry, err := archive.Create(name)
	if err != nil {
		return err
	}
	return json.NewEncoder(entry).Encode(value)
}

func (e *MailboxExport) WriteZIP(ctx context.Context, out io.Writer) error {
	archive := zip.NewWriter(out)
	if err := zipJSON(archive, "postfach.json", struct {
		Email   string            `json:"email"`
		Folders []json.RawMessage `json:"folders"`
	}{e.Email, e.folders}); err != nil {
		return err
	}
	position, page := 0, e.first
	for len(page.messages) > 0 {
		for _, message := range page.messages {
			position++
			stem := fmt.Sprintf("nachrichten/%09d", position)
			if err := e.writeMessage(ctx, archive, stem+".eml", message.BlobID); err != nil {
				return err
			}
			if err := zipJSON(archive, stem+".json", message); err != nil {
				return err
			}
		}
		var err error
		page, err = e.page(ctx, position, false)
		if err != nil || page.state != e.first.state {
			return ErrMailboxExportUnavailable
		}
	}
	return archive.Close()
}

func (e *MailboxExport) writeMessage(ctx context.Context, archive *zip.Writer, name, blobID string) error {
	link, err := e.blobURL(blobID)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link.String(), nil)
	if err != nil {
		return ErrMailboxExportUnavailable
	}
	req.Header.Set("Accept", "message/rfc822")
	e.client.authorize(req)
	client := *e.client.http
	client.Timeout = 90 * time.Second
	response, err := client.Do(req)
	if err != nil {
		return ErrMailboxExportUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ErrMailboxExportUnavailable
	}
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, response.Body)
	return err
}
