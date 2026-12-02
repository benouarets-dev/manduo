// Package msgraph spricht Microsoft Graph mit delegierten Berechtigungen an.
//
// Ein Microsoft-Konto meldet sich einmal per Autorisierungscode (mit PKCE) an; Manduo hält
// dessen Refresh-Token (offline_access) und greift danach in dessen Namen auf Postfächer zu
// (/users/{id}/...), etwa das eigene oder eine Shared Mailbox mit Zugriffsrechten.
package msgraph

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultLoginURL = "https://login.microsoftonline.com"
	DefaultGraphURL = "https://graph.microsoft.com/v1.0"
	scope           = "https://graph.microsoft.com/.default"
	graphTimeFormat = "2006-01-02T15:04:05.0000000"
)

// ErrNotFound meldet ein fehlendes Postfach oder einen gelöschten Termin.
var ErrNotFound = errors.New("msgraph: not found")

// Credentials liefern das Zugriffstoken für einen Aufruf. Token wird bei jedem Aufruf gefragt
// und erneuert abgelaufene Tokens selbst.
type Credentials struct {
	Token func(ctx context.Context) (string, error)
}

// App ist eine App-Registrierung in Entra ID.
type App struct {
	ClientID     string
	ClientSecret string
}

// TokenSet ist die Antwort des Anmeldedienstes. TenantID stammt aus dem ID-Token.
type TokenSet struct {
	AccessToken  string
	RefreshToken string
	Expires      time.Time
	TenantID     string
}

// ErrReauthenticate meldet einen ungültigen Refresh-Token; das Konto muss sich neu anmelden.
var ErrReauthenticate = errors.New("msgraph: sign-in expired")

// Error ist eine Fehlerantwort von Graph oder vom Anmeldedienst.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("msgraph: HTTP %d", e.Status)
	}
	return fmt.Sprintf("msgraph: %s (HTTP %d): %s", e.Code, e.Status, e.Message)
}

// Client spricht den Anmeldedienst und Graph an.
type Client struct {
	LoginURL string
	GraphURL string
	HTTP     *http.Client
}

func New() *Client {
	return &Client{
		LoginURL: DefaultLoginURL,
		GraphURL: DefaultGraphURL,
		HTTP:     &http.Client{Timeout: 15 * time.Second},
	}
}

// PKCE liefert einen zufälligen Prüfwert und dessen Hash für die Anmeldung.
func PKCE(random []byte) (verifier, challenge string) {
	verifier = base64.RawURLEncoding.EncodeToString(random)
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

// AuthorizeURL ist die Anmeldeseite bei Microsoft. „organizations“ lässt Konten aus jedem
// Arbeits- oder Schulverzeichnis zu.
func (c *Client) AuthorizeURL(app App, redirectURI, state, challenge string, scopes []string) string {
	q := url.Values{
		"client_id":             {app.ClientID},
		"response_type":         {"code"},
		"redirect_uri":          {redirectURI},
		"response_mode":         {"query"},
		"scope":                 {strings.Join(scopes, " ")},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"prompt":                {"select_account"},
	}
	return strings.TrimRight(c.LoginURL, "/") + "/organizations/oauth2/v2.0/authorize?" + q.Encode()
}

// ExchangeCode löst den Autorisierungscode nach der Anmeldung gegen Tokens ein.
func (c *Client) ExchangeCode(ctx context.Context, app App, code, redirectURI, verifier string, scopes []string) (TokenSet, error) {
	return c.tokenRequest(ctx, "organizations", url.Values{
		"client_id":     {app.ClientID},
		"client_secret": {app.ClientSecret},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
		"scope":         {strings.Join(scopes, " ")},
	})
}

// Refresh erneuert das Zugriffstoken. Microsoft liefert dabei meist einen neuen Refresh-Token.
func (c *Client) Refresh(ctx context.Context, app App, tenant, refreshToken string, scopes []string) (TokenSet, error) {
	set, err := c.tokenRequest(ctx, tenant, url.Values{
		"client_id":     {app.ClientID},
		"client_secret": {app.ClientSecret},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"scope":         {strings.Join(scopes, " ")},
	})
	if set.RefreshToken == "" {
		set.RefreshToken = refreshToken
	}
	if set.TenantID == "" {
		set.TenantID = tenant
	}
	return set, err
}

func (c *Client) tokenRequest(ctx context.Context, tenant string, form url.Values) (TokenSet, error) {
	endpoint := strings.TrimRight(c.LoginURL, "/") + "/" + url.PathEscape(tenant) + "/oauth2/v2.0/token"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return TokenSet{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return TokenSet{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		var body struct {
			Error       string `json:"error"`
			Description string `json:"error_description"`
		}
		_ = json.Unmarshal(raw, &body)
		gErr := &Error{Status: resp.StatusCode, Code: body.Error, Message: firstLine(body.Description)}
		if body.Error == "invalid_grant" || body.Error == "interaction_required" {
			return TokenSet{}, fmt.Errorf("%w: %w", ErrReauthenticate, gErr)
		}
		return TokenSet{}, gErr
	}
	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		IDToken      string `json:"id_token"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.AccessToken == "" {
		return TokenSet{}, &Error{Status: resp.StatusCode, Code: "invalid_token_response"}
	}
	ttl := time.Duration(body.ExpiresIn)*time.Second - time.Minute
	if ttl < 0 {
		ttl = 0
	}
	return TokenSet{
		AccessToken:  body.AccessToken,
		RefreshToken: body.RefreshToken,
		Expires:      time.Now().Add(ttl),
		TenantID:     idTokenTenant(body.IDToken),
	}, nil
}

// idTokenTenant liest das Verzeichnis aus dem ID-Token. Die Signatur wird nicht geprüft: Das
// Token kommt direkt vom Anmeldedienst über TLS und dient nur der Zuordnung des Verzeichnisses.
func idTokenTenant(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		TID string `json:"tid"`
	}
	_ = json.Unmarshal(raw, &claims)
	return claims.TID
}

// Account ist das angemeldete Konto.
type Account struct {
	ID                string `json:"id"`
	DisplayName       string `json:"displayName"`
	Mail              string `json:"mail"`
	UserPrincipalName string `json:"userPrincipalName"`
}

// Me liest das angemeldete Konto.
func (c *Client) Me(ctx context.Context, cred Credentials) (Account, error) {
	var out Account
	err := c.do(ctx, cred, http.MethodGet, "/me?$select=id,displayName,mail,userPrincipalName", nil, &out)
	if out.Mail == "" {
		out.Mail = out.UserPrincipalName
	}
	return out, err
}

// StaticToken nutzt ein bereits vorliegendes Zugriffstoken, etwa direkt nach der Anmeldung.
func StaticToken(token string) Credentials {
	return Credentials{Token: func(context.Context) (string, error) { return token, nil }}
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(s)
}

// do führt einen Graph-Aufruf aus; target ist ein Pfad unter GraphURL oder eine absolute nextLink-Adresse.
func (c *Client) do(ctx context.Context, cred Credentials, method, target string, in, out any) error {
	if in == nil {
		return c.send(ctx, cred, method, target, "", nil, out)
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return c.send(ctx, cred, method, target, "application/json", raw, out)
}

func (c *Client) send(ctx context.Context, cred Credentials, method, target, contentType string, payload []byte, out any) error {
	if cred.Token == nil {
		return errors.New("msgraph: missing credentials")
	}
	tok, err := cred.Token(ctx)
	if err != nil {
		return err
	}
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	if !strings.HasPrefix(target, "https://") && !strings.HasPrefix(target, "http://") {
		target = strings.TrimRight(c.GraphURL, "/") + target
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Prefer", `outlook.timezone="UTC"`)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		return &Error{Status: resp.StatusCode, Code: e.Error.Code, Message: firstLine(e.Error.Message)}
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// Mailbox ist ein Postfach im Verzeichnis, etwa eine Shared Mailbox.
type Mailbox struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Mail        string `json:"mail"`
}

// Mailboxes sucht Postfächer nach Anfang von Name oder Adresse (delegiert: User.ReadBasic.All).
func (c *Client) Mailboxes(ctx context.Context, cred Credentials, query string) ([]Mailbox, error) {
	q := url.Values{"$select": {"id,displayName,mail"}, "$top": {"50"}}
	if query != "" {
		esc := strings.ReplaceAll(query, "'", "''")
		q.Set("$filter", "startswith(displayName,'"+esc+"') or startswith(mail,'"+esc+"')")
	} else {
		q.Set("$orderby", "displayName")
	}
	var body struct {
		Value []Mailbox `json:"value"`
	}
	if err := c.do(ctx, cred, http.MethodGet, "/users?"+q.Encode(), nil, &body); err != nil {
		return nil, err
	}
	out := make([]Mailbox, 0, len(body.Value))
	for _, m := range body.Value {
		if m.Mail != "" {
			out = append(out, m)
		}
	}
	return out, nil
}

func mailboxPath(mailbox string) string {
	return "/users/" + url.PathEscape(strings.TrimSpace(mailbox))
}

type dateTimeTimeZone struct {
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone"`
}

func graphTime(t time.Time) dateTimeTimeZone {
	return dateTimeTimeZone{DateTime: t.UTC().Format(graphTimeFormat), TimeZone: "UTC"}
}

func (d dateTimeTimeZone) parse() (time.Time, error) {
	loc := time.UTC
	if d.TimeZone != "" && !strings.EqualFold(d.TimeZone, "UTC") {
		if l, err := time.LoadLocation(d.TimeZone); err == nil {
			loc = l
		}
	}
	for _, layout := range []string{graphTimeFormat, "2006-01-02T15:04:05", time.RFC3339Nano} {
		if t, err := time.ParseInLocation(layout, d.DateTime, loc); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("msgraph: invalid dateTime %q", d.DateTime)
}

// BusyEvent ist ein Termin, der die Verfügbarkeit blockiert.
type BusyEvent struct {
	ID     string
	Start  time.Time
	End    time.Time
	ShowAs string
}

// blocking: free und workingElsewhere lassen das Postfach buchbar.
func blocking(showAs string) bool {
	switch strings.ToLower(showAs) {
	case "free", "workingelsewhere":
		return false
	}
	return true
}

// BusyTimes liest alle belegten Termine eines Postfachs im Zeitraum [from, to) aus der Kalenderansicht.
func (c *Client) BusyTimes(ctx context.Context, cred Credentials, mailbox string, from, to time.Time) ([]BusyEvent, error) {
	q := url.Values{
		"startDateTime": {from.UTC().Format(time.RFC3339)},
		"endDateTime":   {to.UTC().Format(time.RFC3339)},
		"$select":       {"id,showAs,start,end,isCancelled"},
		"$top":          {"200"},
	}
	target := mailboxPath(mailbox) + "/calendar/calendarView?" + q.Encode()
	out := []BusyEvent{}
	for pages := 0; target != "" && pages < 20; pages++ {
		var page struct {
			Value []struct {
				ID          string           `json:"id"`
				ShowAs      string           `json:"showAs"`
				IsCancelled bool             `json:"isCancelled"`
				Start       dateTimeTimeZone `json:"start"`
				End         dateTimeTimeZone `json:"end"`
			} `json:"value"`
			Next string `json:"@odata.nextLink"`
		}
		if err := c.do(ctx, cred, http.MethodGet, target, nil, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Value {
			if item.IsCancelled || !blocking(item.ShowAs) {
				continue
			}
			start, err := item.Start.parse()
			if err != nil {
				return nil, err
			}
			end, err := item.End.parse()
			if err != nil {
				return nil, err
			}
			out = append(out, BusyEvent{ID: item.ID, Start: start, End: end, ShowAs: item.ShowAs})
		}
		target = page.Next
	}
	return out, nil
}

// Attendee ist ein Teilnehmer, der die Einladung von Exchange erhält.
type Attendee struct {
	Name  string
	Email string
}

// EventInput beschreibt einen Termin im Kalender des Postfachs.
type EventInput struct {
	// TransactionID macht das Anlegen idempotent; Graph legt denselben Termin nicht doppelt an.
	TransactionID string
	Subject       string
	Body          string
	Start         time.Time
	End           time.Time
	Location      string
	Attendees     []Attendee
	TeamsMeeting  bool
}

// Event ist ein angelegter Termin; JoinURL ist bei Teams-Besprechungen gesetzt.
type Event struct {
	ID      string
	JoinURL string
	WebLink string
}

type eventBody struct {
	ContentType string `json:"contentType"`
	Content     string `json:"content"`
}

type emailAddress struct {
	Address string `json:"address"`
	Name    string `json:"name,omitempty"`
}

type attendee struct {
	EmailAddress emailAddress `json:"emailAddress"`
	Type         string       `json:"type"`
}

type location struct {
	DisplayName string `json:"displayName"`
}

type eventPayload struct {
	TransactionID         string           `json:"transactionId,omitempty"`
	Subject               string           `json:"subject,omitempty"`
	Body                  *eventBody       `json:"body,omitempty"`
	Start                 dateTimeTimeZone `json:"start"`
	End                   dateTimeTimeZone `json:"end"`
	Location              *location        `json:"location,omitempty"`
	Attendees             []attendee       `json:"attendees,omitempty"`
	IsOnlineMeeting       bool             `json:"isOnlineMeeting,omitempty"`
	OnlineMeetingProvider string           `json:"onlineMeetingProvider,omitempty"`
	AllowNewTimeProposals *bool            `json:"allowNewTimeProposals,omitempty"`
}

type eventResponse struct {
	ID            string `json:"id"`
	WebLink       string `json:"webLink"`
	OnlineMeeting *struct {
		JoinURL string `json:"joinUrl"`
	} `json:"onlineMeeting"`
}

func (r eventResponse) event() Event {
	e := Event{ID: r.ID, WebLink: r.WebLink}
	if r.OnlineMeeting != nil {
		e.JoinURL = r.OnlineMeeting.JoinURL
	}
	return e
}

// CreateEvent legt einen Termin an; Exchange verschickt die Einladung an die Teilnehmer.
func (c *Client) CreateEvent(ctx context.Context, cred Credentials, mailbox string, in EventInput) (Event, error) {
	p := eventPayload{
		TransactionID: in.TransactionID,
		Subject:       in.Subject,
		Body:          &eventBody{ContentType: "text", Content: in.Body},
		Start:         graphTime(in.Start),
		End:           graphTime(in.End),
	}
	if in.Location != "" && !in.TeamsMeeting {
		p.Location = &location{DisplayName: in.Location}
	}
	for _, a := range in.Attendees {
		p.Attendees = append(p.Attendees, attendee{
			EmailAddress: emailAddress{Address: a.Email, Name: a.Name},
			Type:         "required",
		})
	}
	if in.TeamsMeeting {
		p.IsOnlineMeeting = true
		p.OnlineMeetingProvider = "teamsForBusiness"
	}
	no := false
	p.AllowNewTimeProposals = &no
	var out eventResponse
	if err := c.do(ctx, cred, http.MethodPost, mailboxPath(mailbox)+"/calendar/events", p, &out); err != nil {
		return Event{}, err
	}
	return out.event(), nil
}

// RescheduleEvent verschiebt einen Termin; die Teams-Besprechung bleibt erhalten.
func (c *Client) RescheduleEvent(ctx context.Context, cred Credentials, mailbox, eventID string, start, end time.Time) (Event, error) {
	p := map[string]any{"start": graphTime(start), "end": graphTime(end)}
	var out eventResponse
	if err := c.do(ctx, cred, http.MethodPatch, mailboxPath(mailbox)+"/events/"+url.PathEscape(eventID), p, &out); err != nil {
		return Event{}, err
	}
	return out.event(), nil
}

// CancelEvent sagt einen Termin als Organisator ab; Teilnehmer erhalten eine Absage.
// Ein bereits gelöschter Termin gilt als abgesagt.
func (c *Client) CancelEvent(ctx context.Context, cred Credentials, mailbox, eventID, comment string) error {
	err := c.do(ctx, cred, http.MethodPost, mailboxPath(mailbox)+"/events/"+url.PathEscape(eventID)+"/cancel",
		map[string]string{"comment": comment}, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	var gErr *Error
	if errors.As(err, &gErr) && gErr.Status == http.StatusBadRequest {
		// Ohne Teilnehmer lässt sich ein Termin nur löschen, nicht absagen.
		err = c.do(ctx, cred, http.MethodDelete, mailboxPath(mailbox)+"/events/"+url.PathEscape(eventID), nil, nil)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
	}
	return err
}

// Recipient ist ein Empfänger einer E-Mail.
type Recipient struct {
	Name  string
	Email string
}

// Attachment ist ein Dateianhang; Graph nimmt in einer Nachricht zusammen bis etwa 3 MB an.
type Attachment struct {
	Name        string
	ContentType string
	Content     []byte
}

// Message ist eine E-Mail, die über ein Postfach versendet wird.
type Message struct {
	Subject     string
	HTML        string
	To, Cc, Bcc []Recipient
	ReplyTo     []Recipient
	Attachments []Attachment
}

type mailRecipient struct {
	EmailAddress emailAddress `json:"emailAddress"`
}

type mailAttachment struct {
	Type         string `json:"@odata.type"`
	Name         string `json:"name"`
	ContentType  string `json:"contentType"`
	ContentBytes []byte `json:"contentBytes"`
}

type mailPayload struct {
	Message struct {
		Subject     string           `json:"subject"`
		Body        eventBody        `json:"body"`
		To          []mailRecipient  `json:"toRecipients"`
		Cc          []mailRecipient  `json:"ccRecipients,omitempty"`
		Bcc         []mailRecipient  `json:"bccRecipients,omitempty"`
		ReplyTo     []mailRecipient  `json:"replyTo,omitempty"`
		Attachments []mailAttachment `json:"attachments,omitempty"`
	} `json:"message"`
	SaveToSentItems bool `json:"saveToSentItems"`
}

func mailRecipients(in []Recipient) []mailRecipient {
	out := make([]mailRecipient, 0, len(in))
	for _, r := range in {
		out = append(out, mailRecipient{EmailAddress: emailAddress{Address: r.Email, Name: r.Name}})
	}
	return out
}

// SendMail versendet eine Nachricht aus dem Postfach und legt sie unter „Gesendete Elemente“ ab.
// Mit leerem mailbox sendet das angemeldete Konto selbst (Mail.Send), sonst im Namen des
// Postfachs (Mail.Send.Shared, in Exchange „Senden als“ oder „Senden im Auftrag von“).
func (c *Client) SendMail(ctx context.Context, cred Credentials, mailbox string, m Message) error {
	var p mailPayload
	p.SaveToSentItems = true
	p.Message.Subject = m.Subject
	p.Message.Body = eventBody{ContentType: "HTML", Content: m.HTML}
	p.Message.To = mailRecipients(m.To)
	p.Message.Cc = mailRecipients(m.Cc)
	p.Message.Bcc = mailRecipients(m.Bcc)
	p.Message.ReplyTo = mailRecipients(m.ReplyTo)
	for _, a := range m.Attachments {
		p.Message.Attachments = append(p.Message.Attachments, mailAttachment{
			Type: "#microsoft.graph.fileAttachment", Name: a.Name, ContentType: a.ContentType, ContentBytes: a.Content,
		})
	}
	path := "/me/sendMail"
	if strings.TrimSpace(mailbox) != "" {
		path = mailboxPath(mailbox) + "/sendMail"
	}
	return c.do(ctx, cred, http.MethodPost, path, p, nil)
}

// SendMIME versendet eine fertige MIME-Nachricht (RFC 5322). So bestimmt Manduo Message-ID,
// In-Reply-To und References selbst und kann Antworten später zuordnen.
func (c *Client) SendMIME(ctx context.Context, cred Credentials, mailbox string, mime []byte) error {
	path := "/me/sendMail"
	if strings.TrimSpace(mailbox) != "" {
		path = mailboxPath(mailbox) + "/sendMail"
	}
	encoded := make([]byte, base64.StdEncoding.EncodedLen(len(mime)))
	base64.StdEncoding.Encode(encoded, mime)
	return c.send(ctx, cred, http.MethodPost, path, "text/plain", encoded, nil)
}

// InboxMessage ist eine empfangene E-Mail aus dem Posteingang.
type InboxMessage struct {
	ID                string `json:"id"`
	Subject           string `json:"subject"`
	BodyPreview       string `json:"bodyPreview"`
	InternetMessageID string `json:"internetMessageId"`
	ConversationID    string `json:"conversationId"`
	ReceivedDateTime  string `json:"receivedDateTime"`
	Body              struct {
		ContentType string `json:"contentType"`
		Content     string `json:"content"`
	} `json:"body"`
	From struct {
		EmailAddress emailAddress `json:"emailAddress"`
	} `json:"from"`
	ToRecipients   []mailRecipient `json:"toRecipients"`
	CcRecipients   []mailRecipient `json:"ccRecipients"`
	HasAttachments bool            `json:"hasAttachments"`
	// Removed kennzeichnet in der Delta-Antwort gelöschte Nachrichten.
	Removed *struct{} `json:"@removed,omitempty"`
}

// Addresses liefert die Adressen einer Empfängerliste.
func Addresses(in []mailRecipient) []string {
	out := make([]string, 0, len(in))
	for _, r := range in {
		out = append(out, r.EmailAddress.Address)
	}
	return out
}

// FromAddress liefert Adresse und Namen des Absenders.
func (m InboxMessage) FromAddress() (string, string) {
	return m.From.EmailAddress.Address, m.From.EmailAddress.Name
}

// InboxDelta liest neue Nachrichten im Posteingang seit dem letzten Abruf. Ohne deltaLink beginnt
// der Abgleich bei den Nachrichten seit since. Zurück kommt der deltaLink für den nächsten Abruf.
func (c *Client) InboxDelta(ctx context.Context, cred Credentials, mailbox, deltaLink string, since time.Time) ([]InboxMessage, string, error) {
	target := deltaLink
	if target == "" {
		q := url.Values{
			"$select": {"id,subject,bodyPreview,body,from,toRecipients,ccRecipients,internetMessageId,conversationId,receivedDateTime,hasAttachments"},
			"$filter": {"receivedDateTime ge " + since.UTC().Format(time.RFC3339)},
		}
		target = mailboxPath(mailbox) + "/mailFolders/inbox/messages/delta?" + q.Encode()
	}
	var out []InboxMessage
	for pages := 0; target != "" && pages < 20; pages++ {
		var page struct {
			Value     []InboxMessage `json:"value"`
			NextLink  string         `json:"@odata.nextLink"`
			DeltaLink string         `json:"@odata.deltaLink"`
		}
		if err := c.do(ctx, cred, http.MethodGet, target, nil, &page); err != nil {
			return nil, "", err
		}
		for _, m := range page.Value {
			if m.Removed == nil {
				out = append(out, m)
			}
		}
		if page.DeltaLink != "" {
			return out, page.DeltaLink, nil
		}
		target = page.NextLink
	}
	return out, "", errors.New("msgraph: delta without deltaLink")
}

// MessageHeaders liest die Kopfzeilen einer Nachricht, etwa In-Reply-To und References.
func (c *Client) MessageHeaders(ctx context.Context, cred Credentials, mailbox, id string) (map[string]string, error) {
	var body struct {
		Headers []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"internetMessageHeaders"`
	}
	if err := c.do(ctx, cred, http.MethodGet, mailboxPath(mailbox)+"/messages/"+url.PathEscape(id)+"?$select=internetMessageHeaders", nil, &body); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, h := range body.Headers {
		out[strings.ToLower(h.Name)] = h.Value
	}
	return out, nil
}
