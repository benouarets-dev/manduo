package syncer

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"html"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
)

// cents wandelt einen Dezimaltext ohne Gleitkomma um und rundet kaufmännisch.
func cents(t sevdesk.Text) (int64, error) { return decimal(t, 2) }

func decimal(t sevdesk.Text, digits int) (int64, error) {
	s := strings.TrimSpace(string(t))
	if s == "" {
		return 0, nil
	}
	negative := strings.HasPrefix(s, "-")
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(s, "-"), ".")
	if len(whole) == 0 || len(whole) > 13 {
		return 0, errors.New("ungültiger Betrag")
	}
	fraction += "0000"
	for _, r := range whole + fraction {
		if r < '0' || r > '9' {
			return 0, errors.New("ungültiger Betrag")
		}
	}
	n, err := strconv.ParseInt(whole+fraction[:digits], 10, 64)
	if err != nil {
		return 0, errors.New("ungültiger Betrag")
	}
	if fraction[digits] >= '5' {
		n++
	}
	if negative {
		n = -n
	}
	return n, nil
}

var types = map[sevdesk.Text]string{
	"RE": "invoice",
	"AR": "advance",
	"TR": "partial",
	"ER": "final",
	"SR": "cancellation",
	"GS": "credit_note",
}

type invoice struct {
	document                              string
	externalID, contactID                 string
	number, kind, status, title, currency string
	date, due                             *time.Time
	net, tax, gross, paid                 int64
	hash                                  [32]byte
	items                                 []billing.Item
}

// convert überspringt Mahnungen und Vorlagen wiederkehrender Rechnungen.
func convert(in sevdesk.Invoice, cancelled map[string]bool) (out invoice, ok bool, err error) {
	kind, known := types[in.Type]
	if !known || in.Status == "50" {
		return out, false, nil
	}
	fail := func(what string) (invoice, bool, error) {
		return out, false, fmt.Errorf("Rechnung mit sevDesk-ID %s: %s", in.ID, what)
	}
	if in.Contact == nil {
		return fail("kein Kontakt")
	}
	out = invoice{document: "invoice", externalID: in.ID, contactID: in.Contact.ID, number: clean(in.Number, 100), kind: kind, title: clean(in.Header, 300), currency: string(in.Currency)}
	date, err := day(in.Date)
	if err != nil {
		return fail("ungültiges Datum")
	}
	out.date = &date
	if days, err := strconv.Atoi(string(in.TimeToPay)); err == nil && days >= 0 && days < 3650 && kind != "cancellation" {
		due := date.AddDate(0, 0, days)
		out.due = &due
	}
	net, tax, gross := in.Net, in.Tax, in.Gross
	if in.Currency != "EUR" {
		net, tax, gross = in.NetForeign, in.TaxForeign, in.GrossForeign
	}
	for _, f := range []struct {
		dst *int64
		src sevdesk.Text
	}{{&out.net, net}, {&out.tax, tax}, {&out.gross, gross}, {&out.paid, in.Paid}} {
		if *f.dst, err = cents(f.src); err != nil {
			return fail("ungültiger Betrag")
		}
	}
	switch {
	case cancelled[in.ID]:
		out.status = "cancelled"
	case in.Status == "100":
		out.status = "draft"
	case in.Status == "200" && out.paid > 0 && out.paid < out.gross, in.Status == "750":
		out.status = "partially_paid"
	case in.Status == "200":
		out.status = "open"
	case in.Status == "1000":
		out.status = "paid"
	default:
		return fail("unbekannter Status")
	}
	// Nur was auf dem Dokument steht: eine Zahlung allein erfordert keine neue Kopie.
	out.hash = sha256.Sum256(fmt.Appendf(nil, "%q", []sevdesk.Text{in.Number, in.Type, in.Date, in.TimeToPay, in.Header, in.Address, in.Currency, net, tax, gross, in.HeadText, in.FootText, in.DeliveryDate, in.DeliveryDateEnd}))
	return out, true, nil
}

var (
	cells  = regexp.MustCompile(`(?i)</t[dh]>\s*<t[dh][^>]*>`)
	bullet = regexp.MustCompile(`(?i)<li[^>]*>`)
	breaks = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|li|tr|table|ul|ol|h[1-6])>`)
	tags   = regexp.MustCompile(`<[^>]*>`)
	blank  = regexp.MustCompile(`[ \t\r]*\n(\s*\n)+`)
	// Absätze und Zeilen, zwischen denen im Quelltext nichts steht.
	before = regexp.MustCompile(`(?i)([^\n>])<(p|div|tr|table|ul|ol|h[1-6])[\s>]`)
)

// plain überträgt formatierte Positionstexte in Zeilen: Tabellenzellen werden mit Doppelpunkt
// getrennt, Aufzählungen mit Punkt.
func plain(t sevdesk.Text) string {
	s := cells.ReplaceAllString(string(t), ": ")
	s = bullet.ReplaceAllString(s, "• ")
	s = before.ReplaceAllString(s, "$1\n<$2>")
	s = tags.ReplaceAllString(breaks.ReplaceAllString(s, "\n"), "")
	s = strings.ReplaceAll(html.UnescapeString(s), "\u00a0", " ")
	return clean(sevdesk.Text(blank.ReplaceAllString(s, "\n")), 5000)
}

// positions ordnet Positionen ihren Rechnungen zu. Unlesbare Werte zählen als 0, maßgeblich
// bleiben die Summen der Rechnung.
func positions(list []sevdesk.Position, parent func(sevdesk.Position) *sevdesk.Ref) map[string][]billing.Item {
	slices.SortStableFunc(list, func(a, b sevdesk.Position) int {
		x, _ := strconv.Atoi(string(a.Number))
		y, _ := strconv.Atoi(string(b.Number))
		return x - y
	})
	out := map[string][]billing.Item{}
	for _, p := range list {
		owner := parent(p)
		if owner == nil {
			continue
		}
		item := billing.Item{Name: plain(p.Name), Text: plain(p.Text), Optional: p.Optional == "1"}
		if p.Unity != nil {
			item.Unit = clean(p.Unity.Name, 50)
		}
		item.QuantityMilli, _ = decimal(p.Quantity, 3)
		item.PriceCents, _ = cents(p.Price)
		item.TaxRate, _ = cents(p.TaxRate)
		item.NetCents, _ = cents(p.Net)
		out[owner.ID] = append(out[owner.ID], item)
	}
	return out
}

var orderStatus = map[sevdesk.Text]string{"100": "draft", "200": "open", "300": "declined", "500": "accepted", "750": "partially_invoiced", "1000": "invoiced"}

// convertOrderDocument übernimmt Auftragsbestätigungen (AB) und Lieferscheine (LI).
type externalDoc struct {
	docType, externalID, contactID  string
	number, status, title, currency string
	date                            time.Time
	net, tax, gross                 int64
	hash                            [32]byte
	items                           []billing.Item
}

func convertOrderDocument(in sevdesk.Order) (out externalDoc, ok bool, err error) {
	var docType string
	switch in.Type {
	case "AB":
		docType = "order_confirmation"
	case "LI":
		docType = "delivery_note"
	default:
		return out, false, nil
	}
	status, known := orderStatus[in.Status]
	date, err := day(in.Date)
	if !known || err != nil || in.Contact == nil {
		return out, false, fmt.Errorf("Beleg %s mit sevDesk-ID %s ist nicht lesbar", in.Type, in.ID)
	}
	out = externalDoc{
		docType: docType, externalID: in.ID, contactID: in.Contact.ID,
		number: clean(in.Number, 100), status: status, title: clean(in.Header, 300),
		currency: string(in.Currency), date: date,
	}
	if out.currency == "" {
		out.currency = "EUR"
	}
	net, tax, gross := in.Net, in.Tax, in.Gross
	if in.Currency != "" && in.Currency != "EUR" {
		net, tax, gross = in.NetForeign, in.TaxForeign, in.GrossForeign
	}
	if out.net, err = cents(net); err != nil {
		return out, false, err
	}
	if out.tax, err = cents(tax); err != nil {
		return out, false, err
	}
	if out.gross, err = cents(gross); err != nil {
		return out, false, err
	}
	out.hash = sha256.Sum256(fmt.Appendf(nil, "%q", []sevdesk.Text{in.Type, in.Number, in.Version, in.Date, in.Header, in.Address, in.Currency, net, tax, gross, in.HeadText, in.FootText}))
	return out, true, nil
}

// convertQuote überspringt Auftragsbestätigungen und Lieferscheine.
func convertQuote(in sevdesk.Order) (out invoice, ok bool, err error) {
	if in.Type != "AN" {
		return out, false, nil
	}
	status, known := orderStatus[in.Status]
	date, err := day(in.Date)
	if !known || err != nil || in.Contact == nil {
		return out, false, fmt.Errorf("Angebot mit sevDesk-ID %s ist nicht lesbar", in.ID)
	}
	out = invoice{document: "quote", externalID: in.ID, contactID: in.Contact.ID, number: clean(in.Number, 100), kind: "quote", status: status, title: clean(in.Header, 300), currency: string(in.Currency), date: &date}
	net, tax, gross := in.Net, in.Tax, in.Gross
	if in.Currency != "EUR" {
		net, tax, gross = in.NetForeign, in.TaxForeign, in.GrossForeign
	}
	if out.net, err = cents(net); err != nil {
		return out, false, err
	}
	if out.tax, err = cents(tax); err != nil {
		return out, false, err
	}
	if out.gross, err = cents(gross); err != nil {
		return out, false, err
	}
	out.hash = sha256.Sum256(fmt.Appendf(nil, "%q", []sevdesk.Text{in.Number, in.Version, in.Date, in.Header, in.Address, in.Currency, net, tax, gross, in.HeadText, in.FootText}))
	return out, true, nil
}

var berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return l
}()

func day(t sevdesk.Text) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339, string(t))
	if err != nil {
		return parsed, err
	}
	y, m, d := parsed.In(berlin).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), nil
}

// clean macht fremde Texte speicherbar.
func clean(t sevdesk.Text, limit int) string {
	s := strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(string(t), ""), "\x00", ""))
	if utf8.RuneCountInString(s) > limit {
		s = string([]rune(s)[:limit])
	}
	return s
}

func cleanEmail(t sevdesk.Text) string {
	s := clean(t, 200)
	if a, err := mail.ParseAddress(s); err != nil || a.Address != s {
		return ""
	}
	return s
}
