// Package sevdesk liest Kontakte und Rechnungen aus sevDesk, legt Kontakte an setzt den Status von
// Angeboten und legt Rechnungsentwürfe an. Versendet oder festgeschrieben wird nichts.
package sevdesk

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	BaseURL  = "https://my.sevdesk.de/api/v1"
	pageSize = 500
	maxPages = 400
	maxBody  = 64 << 20
)

var (
	ErrUnauthorized = errors.New("sevDesk lehnt den API-Token ab")
	// ErrRejected: die Anfrage selbst ist ungültig, es wurde nichts geschrieben.
	ErrRejected = errors.New("sevDesk lehnt die Daten ab")
	ErrChanged  = errors.New("die Daten in sevDesk haben sich während des Abrufs geändert")
)

type Client struct {
	base, token string
	http        *http.Client
	// Wartezeit vor der ersten Wiederholung.
	retry time.Duration
}

func New(base, token string) *Client {
	return &Client{base, token, &http.Client{
		Timeout: time.Minute,
		// Der Token darf keiner Weiterleitung folgen.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, 2 * time.Second}
}

// WithRetry ändert die Wartezeit, für Tests.
func (c *Client) WithRetry(d time.Duration) *Client {
	c.retry = d
	return c
}

type Ref struct {
	ID         string `json:"id"`
	ObjectName string `json:"objectName"`
}

// Text ist ein Feld, das sevDesk als Text, Zahl, Wahrheitswert oder null liefert.
type Text string

func (t *Text) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*t = Text(s)
		return nil
	}
	var b01 bool
	if json.Unmarshal(b, &b01) == nil {
		*t = "0"
		if b01 {
			*t = "1"
		}
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*t = Text(n)
	return nil
}

type Contact struct {
	ID               string `json:"id"`
	SevClient        Ref    `json:"sevClient"`
	Description      Text   `json:"description"`
	CustomerNumber   Text   `json:"customerNumber"`
	Name             Text   `json:"name"`
	Surename         Text   `json:"surename"`
	Familyname       Text   `json:"familyname"`
	Parent           *Ref   `json:"parent"`
	Category         *Ref   `json:"category"`
	VATNumber        Text   `json:"vatNumber"`
	BuyerReference   Text   `json:"buyerReference"`
	GovernmentAgency Text   `json:"governmentAgency"`
}

type Address struct {
	Contact *Ref `json:"contact"`
	Street  Text `json:"street"`
	Zip     Text `json:"zip"`
	City    Text `json:"city"`
	Country *struct {
		Code Text `json:"code"`
	} `json:"country"`
}

type CommunicationWay struct {
	Contact *Ref `json:"contact"`
	Type    Text `json:"type"`
	Value   Text `json:"value"`
	Main    Text `json:"main"`
}

type Invoice struct {
	ID              string `json:"id"`
	SevClient       Ref    `json:"sevClient"`
	Number          Text   `json:"invoiceNumber"`
	Type            Text   `json:"invoiceType"`
	Status          Text   `json:"status"`
	Contact         *Ref   `json:"contact"`
	Origin          *Ref   `json:"origin"`
	Date            Text   `json:"invoiceDate"`
	TimeToPay       Text   `json:"timeToPay"`
	Header          Text   `json:"header"`
	Address         Text   `json:"address"`
	Currency        Text   `json:"currency"`
	Net             Text   `json:"sumNet"`
	Tax             Text   `json:"sumTax"`
	Gross           Text   `json:"sumGross"`
	NetForeign      Text   `json:"sumNetForeignCurrency"`
	TaxForeign      Text   `json:"sumTaxForeignCurrency"`
	GrossForeign    Text   `json:"sumGrossForeignCurrency"`
	Paid            Text   `json:"paidAmount"`
	HeadText        Text   `json:"headText"`
	FootText        Text   `json:"footText"`
	DeliveryDate    Text   `json:"deliveryDate"`
	DeliveryDateEnd Text   `json:"deliveryDateUntil"`
	InternalNote    Text   `json:"customerInternalNote"`
	TaxText         Text   `json:"taxText"`
	TaxRule         *Ref   `json:"taxRule"`
	ContactPerson   *Ref   `json:"contactPerson"`
}

func (c *Client) Contacts(ctx context.Context) ([]Contact, error) {
	// Ohne depth=1 fehlen Personen.
	return list(ctx, c, "/Contact", url.Values{"depth": {"1"}}, func(x Contact) string { return x.ID })
}

func (c *Client) Addresses(ctx context.Context) ([]Address, error) {
	return list[Address](ctx, c, "/ContactAddress", url.Values{"embed": {"country"}}, nil)
}

func (c *Client) CommunicationWays(ctx context.Context) ([]CommunicationWay, error) {
	return list[CommunicationWay](ctx, c, "/CommunicationWay", url.Values{}, nil)
}

// Position ist eine Rechnungsposition; Rabatte stecken bereits in Net.
type Position struct {
	ID       string `json:"id"`
	Invoice  *Ref   `json:"invoice"`
	Order    *Ref   `json:"order"`
	Optional Text   `json:"optional"`
	Number   Text   `json:"positionNumber"`
	Name     Text   `json:"name"`
	Text     Text   `json:"text"`
	Quantity Text   `json:"quantity"`
	Price    Text   `json:"priceNet"`
	TaxRate  Text   `json:"taxRate"`
	Net      Text   `json:"sumNet"`
	NetOther Text   `json:"sumNetForeignCurrency"`
	Unity    *struct {
		Name Text `json:"name"`
	} `json:"unity"`
}

func (c *Client) Positions(ctx context.Context) ([]Position, error) {
	return list(ctx, c, "/InvoicePos", url.Values{"embed": {"unity"}}, func(x Position) string { return x.ID })
}

func (c *Client) Invoices(ctx context.Context) ([]Invoice, error) {
	return list(ctx, c, "/Invoice", url.Values{}, func(x Invoice) string { return x.ID })
}

// Order ist ein Angebot (AN), eine Auftragsbestätigung (AB) oder ein Lieferschein (LI).
type Order struct {
	ID           string `json:"id"`
	SevClient    Ref    `json:"sevClient"`
	Number       Text   `json:"orderNumber"`
	Type         Text   `json:"orderType"`
	Status       Text   `json:"status"`
	Contact      *Ref   `json:"contact"`
	Date         Text   `json:"orderDate"`
	Header       Text   `json:"header"`
	HeadText     Text   `json:"headText"`
	FootText     Text   `json:"footText"`
	Address      Text   `json:"address"`
	Version      Text   `json:"version"`
	Currency     Text   `json:"currency"`
	Net          Text   `json:"sumNet"`
	Tax          Text   `json:"sumTax"`
	Gross        Text   `json:"sumGross"`
	NetForeign   Text   `json:"sumNetForeignCurrency"`
	TaxForeign   Text   `json:"sumTaxForeignCurrency"`
	GrossForeign Text   `json:"sumGrossForeignCurrency"`
}

func (c *Client) Orders(ctx context.Context) ([]Order, error) {
	return list(ctx, c, "/Order", url.Values{}, func(x Order) string { return x.ID })
}

func (c *Client) OrderPositions(ctx context.Context) ([]Position, error) {
	return list(ctx, c, "/OrderPos", url.Values{"embed": {"unity"}}, func(x Position) string { return x.ID })
}

func (c *Client) InvoicePDF(ctx context.Context, id string) ([]byte, error) {
	return c.pdf(ctx, "/Invoice/", id)
}

// InvoiceXML ruft eine in sevDesk verfügbare E-Rechnung (XML) ab. Liefert (nil, nil), falls
// sevDesk für diesen Beleg kein XML bereitstellt.
func (c *Client) InvoiceXML(ctx context.Context, id string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/Invoice/"+url.PathEscape(id)+"/getXml", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", c.token)
	req.Header.Set("Accept", "application/xml, application/json")
	req.Header.Set("User-Agent", "Manduo")
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("sevDesk ist nicht erreichbar")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, ErrUnauthorized
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusUnprocessableEntity:
		return nil, nil
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("sevDesk antwortet mit Status %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(raw)
	if bytes.HasPrefix(trimmed, []byte("<")) {
		return trimmed, nil
	}
	var out struct {
		Objects struct {
			Content string `json:"content"`
		} `json:"objects"`
	}
	if err := json.Unmarshal(trimmed, &out); err != nil || out.Objects.Content == "" {
		return nil, nil
	}
	decoded, err := base64.StdEncoding.DecodeString(out.Objects.Content)
	if err != nil {
		return nil, nil
	}
	decoded = bytes.TrimSpace(decoded)
	if !bytes.HasPrefix(decoded, []byte("<")) {
		return nil, nil
	}
	return decoded, nil
}

// CancelInvoice erstellt in sevDesk eine Stornorechnung zu einer bestehenden Rechnung.
// Wiederholt nie automatisch, da ein Abbruch bereits geschrieben haben kann.
func (c *Client) CancelInvoice(ctx context.Context, id string) (string, error) {
	var out struct {
		Objects struct {
			ID Text `json:"id"`
		} `json:"objects"`
	}
	if _, err := c.try(ctx, http.MethodPost, "/Invoice/"+url.PathEscape(id)+"/cancelInvoice", []byte(`{}`), &out); err != nil {
		return "", err
	}
	return string(out.Objects.ID), nil
}

// BookInvoicePayment meldet eine in Manduo erfasste Zahlung auf das Verrechnungskonto in sevDesk.
func (c *Client) BookInvoicePayment(ctx context.Context, invoiceID, checkAccountID string, amountEUR float64, paidDate string) error {
	payload := map[string]any{
		"amount":       amountEUR,
		"date":         paidDate,
		"type":         "N",
		"checkAccount": NewRef{ID: checkAccountID, ObjectName: "CheckAccount"},
		"createFeed":   true,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var out json.RawMessage
	_, err = c.try(ctx, http.MethodPut, "/Invoice/"+url.PathEscape(invoiceID)+"/bookAmount", body, &out)
	return err
}

func (c *Client) OrderPDF(ctx context.Context, id string) ([]byte, error) {
	return c.pdf(ctx, "/Order/", id)
}

// pdf verhindert mit preventSendBy, dass sevDesk den Beleg als versendet markiert.
func (c *Client) pdf(ctx context.Context, path, id string) ([]byte, error) {
	var out struct {
		Objects struct {
			Content string `json:"content"`
		} `json:"objects"`
	}
	if err := c.get(ctx, path+url.PathEscape(id)+"/getPdf", url.Values{"preventSendBy": {"true"}}, &out); err != nil {
		return nil, err
	}
	pdf, err := base64.StdEncoding.DecodeString(out.Objects.Content)
	if err != nil || !strings.HasPrefix(string(pdf), "%PDF-") {
		return nil, errors.New("sevDesk lieferte keine PDF-Datei")
	}
	return pdf, nil
}

// list liest alle Seiten. Doppelte oder fehlende Einträge deuten auf Änderungen während des Abrufs.
func list[T any](ctx context.Context, c *Client, path string, query url.Values, id func(T) string) ([]T, error) {
	var all []T
	seen := map[string]bool{}
	query.Set("limit", strconv.Itoa(pageSize))
	query.Set("countAll", "true")
	query.Set("orderBy[0][field]", "id")
	query.Set("orderBy[0][arrangement]", "asc")
	for range maxPages {
		query.Set("offset", strconv.Itoa(len(all)))
		var out struct {
			Total   *json.Number `json:"total"`
			Objects []T          `json:"objects"`
		}
		if err := c.get(ctx, path, query, &out); err != nil {
			return nil, err
		}
		for _, o := range out.Objects {
			if id != nil {
				if key := id(o); key == "" || seen[key] {
					return nil, ErrChanged
				} else {
					seen[key] = true
				}
			}
			all = append(all, o)
		}
		if out.Total == nil {
			return nil, errors.New("sevDesk lieferte keine Gesamtzahl")
		}
		total, err := strconv.Atoi(out.Total.String())
		if err != nil {
			return nil, errors.New("sevDesk lieferte eine ungültige Gesamtzahl")
		}
		if len(all) >= total {
			if len(all) != total {
				return nil, ErrChanged
			}
			return all, nil
		}
		if len(out.Objects) == 0 {
			return nil, ErrChanged
		}
	}
	return nil, errors.New("zu viele Datensätze in sevDesk")
}

// get wiederholt bei Überlast und Serverfehlern. Fehler enthalten nie Token oder Antworttexte.
func (c *Client) get(ctx context.Context, path string, query url.Values, dst any) error {
	var last error
	for attempt := range 4 {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.retry << (attempt - 1)):
			}
		}
		retryable, err := c.try(ctx, http.MethodGet, path+"?"+query.Encode(), nil, dst)
		if err == nil || !retryable {
			return err
		}
		last = err
	}
	return last
}

func (c *Client) try(ctx context.Context, method, path string, body []byte, dst any) (retryable bool, err error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Manduo")
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return true, errors.New("sevDesk ist nicht erreichbar")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return false, ErrUnauthorized
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return true, fmt.Errorf("sevDesk antwortet mit Status %d", res.StatusCode)
	case res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusUnprocessableEntity:
		return false, ErrRejected
	case res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated:
		return false, fmt.Errorf("sevDesk antwortet mit Status %d", res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(dst); err != nil {
		return true, errors.New("sevDesk lieferte eine unlesbare Antwort")
	}
	return false, nil
}

type NewRef struct {
	ID         string `json:"id"`
	ObjectName string `json:"objectName"`
}

type NewContact struct {
	Name             string  `json:"name,omitempty"`
	FirstName        string  `json:"surename,omitempty"`
	LastName         string  `json:"familyname,omitempty"`
	CustomerNumber   string  `json:"customerNumber,omitempty"`
	Category         NewRef  `json:"category"`
	Parent           *NewRef `json:"parent,omitempty"`
	Status           int     `json:"status"`
	Description      string  `json:"description"`
	VATNumber        string  `json:"vatNumber,omitempty"`
	BuyerReference   string  `json:"buyerReference,omitempty"`
	GovernmentAgency bool    `json:"governmentAgency,omitempty"`
}

// post wiederholt nie: nach einem Abbruch ist offen, ob sevDesk geschrieben hat.
func (c *Client) post(ctx context.Context, path string, in any) (string, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return "", err
	}
	var out struct {
		Objects struct {
			ID Text `json:"id"`
		} `json:"objects"`
	}
	if _, err := c.try(ctx, http.MethodPost, path, body, &out); err != nil {
		return "", err
	}
	if out.Objects.ID == "" {
		return "", errors.New("sevDesk lieferte keine ID")
	}
	return string(out.Objects.ID), nil
}

func (c *Client) CreateContact(ctx context.Context, in NewContact) (string, error) {
	return c.post(ctx, "/Contact", in)
}

func (c *Client) CreateAddress(ctx context.Context, contact, street, zip, city, country, category string) error {
	_, err := c.post(ctx, "/ContactAddress", map[string]any{
		"contact": NewRef{contact, "Contact"}, "street": street, "zip": zip, "city": city,
		"country": NewRef{country, "StaticCountry"}, "category": NewRef{category, "Category"},
	})
	return err
}

func (c *Client) CreateCommunicationWay(ctx context.Context, contact, kind, value, key string) error {
	_, err := c.post(ctx, "/CommunicationWay", map[string]any{
		"contact": NewRef{contact, "Contact"}, "type": kind, "value": value, "key": NewRef{key, "CommunicationWayKey"}, "main": true,
	})
	return err
}

func (c *Client) NextCustomerNumber(ctx context.Context) (string, error) {
	var out struct {
		Objects Text `json:"objects"`
	}
	if err := c.get(ctx, "/Contact/Factory/getNextCustomerNumber", url.Values{}, &out); err != nil {
		return "", err
	}
	if out.Objects == "" {
		return "", errors.New("sevDesk lieferte keine Kundennummer")
	}
	return string(out.Objects), nil
}

// Country sucht die sevDesk-ID zu einem zweistelligen Ländercode.
func (c *Client) Country(ctx context.Context, code string) (string, error) {
	var out struct {
		Objects []struct {
			ID   string `json:"id"`
			Code Text   `json:"code"`
		} `json:"objects"`
	}
	if err := c.get(ctx, "/StaticCountry", url.Values{"code": {strings.ToLower(code)}, "limit": {"10"}}, &out); err != nil {
		return "", err
	}
	for _, o := range out.Objects {
		if strings.EqualFold(string(o.Code), code) {
			return o.ID, nil
		}
	}
	return "", errors.New("sevDesk kennt das Land nicht")
}

type OrderStatus int

const (
	OrderDeclined OrderStatus = 300
	OrderAccepted OrderStatus = 500
)

func (s OrderStatus) Text() Text { return Text(strconv.Itoa(int(s))) }

// SetOrderStatus sendet nur den Status. Wiederholungen sind unschädlich.
func (c *Client) SetOrderStatus(ctx context.Context, id string, status OrderStatus) error {
	body, err := json.Marshal(map[string]int{"status": int(status)})
	if err != nil {
		return err
	}
	var out json.RawMessage
	_, err = c.try(ctx, http.MethodPut, "/Order/"+url.PathEscape(id), body, &out)
	return err
}

type NewInvoice struct {
	ObjectName        string  `json:"objectName"`
	MapAll            bool    `json:"mapAll"`
	Contact           NewRef  `json:"contact"`
	ContactPerson     NewRef  `json:"contactPerson"`
	InvoiceDate       string  `json:"invoiceDate"`
	DeliveryDate      string  `json:"deliveryDate,omitempty"`
	DeliveryDateUntil int64   `json:"deliveryDateUntil,omitempty"`
	Header            string  `json:"header"`
	Status            string  `json:"status"`
	Address           string  `json:"address"`
	AddressCountry    NewRef  `json:"addressCountry"`
	TaxRate           float64 `json:"taxRate"`
	TaxRule           NewRef  `json:"taxRule"`
	TaxText           string  `json:"taxText"`
	TaxType           string  `json:"taxType"`
	InvoiceType       string  `json:"invoiceType"`
	Currency          string  `json:"currency"`
	Discount          int     `json:"discount"`
	InternalNote      string  `json:"customerInternalNote"`
}

type NewPosition struct {
	ObjectName string  `json:"objectName"`
	MapAll     bool    `json:"mapAll"`
	Unity      NewRef  `json:"unity"`
	TaxRate    float64 `json:"taxRate"`
	Quantity   float64 `json:"quantity"`
	Price      float64 `json:"price"`
	Name       string  `json:"name"`
	Text       string  `json:"text"`
}

// CreateInvoice legt einen Entwurf an. Wie bei jedem POST wird nie wiederholt; ob er entstand,
// zeigt erst ein erneutes Lesen.
func (c *Client) CreateInvoice(ctx context.Context, in NewInvoice, positions []NewPosition) error {
	return c.send(ctx, "/Invoice/Factory/saveInvoice", map[string]any{"invoice": in, "invoicePosSave": positions, "invoicePosDelete": nil, "discountSave": nil, "discountDelete": nil})
}

// CreateInvoiceFromOrder rechnet ein Angebot vollständig ab.
func (c *Client) CreateInvoiceFromOrder(ctx context.Context, order string) error {
	return c.send(ctx, "/Invoice/Factory/createInvoiceFromOrder", map[string]any{"order": NewRef{order, "Order"}, "type": "percentage", "amount": 100, "partialType": "RE"})
}

func (c *Client) send(ctx context.Context, path string, in any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	var out json.RawMessage
	_, err = c.try(ctx, http.MethodPost, path, body, &out)
	return err
}

// HourUnity sucht die Einheit Stunde.
func (c *Client) HourUnity(ctx context.Context) (string, error) {
	var out struct {
		Objects []struct {
			ID   string `json:"id"`
			Name Text   `json:"name"`
			Code Text   `json:"translationCode"`
		} `json:"objects"`
	}
	if err := c.get(ctx, "/Unity", url.Values{"limit": {"200"}}, &out); err != nil {
		return "", err
	}
	for _, u := range out.Objects {
		if u.Code == "UNITY_HOUR" || strings.EqualFold(string(u.Name), "Std") {
			return u.ID, nil
		}
	}
	return "", errors.New("sevDesk kennt die Einheit Stunde nicht")
}

// Part ist ein Produkt oder eine Dienstleistung aus dem Artikelstamm.
type Part struct {
	ID        Text `json:"id"`
	Number    Text `json:"partNumber"`
	Name      Text `json:"name"`
	Text      Text `json:"text"`
	PriceNet  Text `json:"priceNet"`
	Price     Text `json:"price"`
	TaxRate   Text `json:"taxRate"`
	Status    Text `json:"status"`
	SevClient struct {
		ID Text `json:"id"`
	} `json:"sevClient"`
	Unity *struct {
		Name Text `json:"name"`
	} `json:"unity"`
}

func (c *Client) Parts(ctx context.Context) ([]Part, error) {
	return list(ctx, c, "/Part", url.Values{"embed": {"unity"}}, func(p Part) string { return string(p.ID) })
}

// ValidToken prüft das Format, bevor ein API-Token verwendet oder gespeichert wird.
func ValidToken(token string) bool {
	return len(token) >= 16 && len(token) <= 200 && !strings.ContainsFunc(token, func(r rune) bool {
		return r < '!' || r > '~'
	})
}
