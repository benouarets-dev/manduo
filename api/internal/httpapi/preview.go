package httpapi

import (
	"errors"
	"net/http"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/collab"
	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/pdfstyle"
	"github.com/benouarets-dev/manduo/api/internal/sales"
)

// Vorschau beim Erstellen: Die Weboberfläche schickt dieselbe Anfrage wie beim Speichern mit
// „X-Manduo-Preview: pdf“. Der normale Handler läuft, das Ergebnis wird mit demselben Renderer
// wie der Export als PDF ausgegeben und die Transaktion anschließend zurückgerollt. So stimmt
// die Vorschau 1:1 mit dem gespeicherten Dokument überein, ohne etwas zu speichern oder eine
// Nummer zu verbrauchen.

const previewHeader = "X-Manduo-Preview"

func isPreview(r *http.Request) bool {
	return r.Method != http.MethodGet && r.Header.Get(previewHeader) == "pdf"
}

// rolledBack lässt die Transaktion zurückrollen und liefert die Antwort trotzdem aus.
type rolledBack struct{ res result }

func (*rolledBack) Error() string { return "preview rolled back" }

// previewResult wandelt einen Rollback nach einer Vorschau in die eigentliche Antwort um.
func previewResult(res result, err error) (result, error) {
	var rb *rolledBack
	if errors.As(err, &rb) {
		return rb.res, nil
	}
	return res, err
}

var errNoPreview = customers.ValidationError{"preview": "Für dieses Dokument gibt es keine Vorschau."}

// renderPreview rendert das gespeicherte (noch nicht bestätigte) Dokument wie beim Export.
func renderPreview(c call, body any) (result, error) {
	var (
		name    string
		content []byte
		err     error
	)
	switch v := body.(type) {
	case billing.Invoice:
		name, content, err = billing.RenderInvoicePDF(c.ctx, c.tx, c.actor, v.ID)
	case sales.Quote:
		o, oErr := sales.GetOffer(c.ctx, c.tx, c.actor, v.ID, nil)
		if oErr != nil {
			return result{}, oErr
		}
		content, err = renderOffer(c, o)
		name = "Angebot.pdf"
	case collab.CreateLettersResult:
		if len(v.Items) == 0 {
			return result{}, errNoPreview
		}
		f, fErr := collab.GetBusinessLetterPDF(c.ctx, c.tx, c.actor, v.Items[0].ID)
		name, content, err = f.Name, f.Content, fErr
	case collab.BusinessLetter:
		f, fErr := collab.GetBusinessLetterPDF(c.ctx, c.tx, c.actor, v.ID)
		name, content, err = f.Name, f.Content, fErr
	case collab.Document:
		f, fErr := collab.Content(c.ctx, c.tx, c.actor, v.ID, 0)
		name, content, err = f.Name, f.Content, fErr
	default:
		return result{}, errNoPreview
	}
	if err != nil {
		return result{}, err
	}
	res := pdfResult(c, name, content)
	res.header["Content-Disposition"] = "inline"
	res.header["Cache-Control"] = "no-store"
	return result{}, &rolledBack{res: res}
}

// renderOffer rendert ein Angebot mit dem Briefpapier des Mandanten.
func renderOffer(c call, o sales.Offer) ([]byte, error) {
	stationery := pdfstyle.LoadStationeryForActor(c.ctx, c.tx, c.actor.TenantID, c.actor.UserID)
	var rec *sales.QuoteRecipient
	if cust, err := customers.Get(c.ctx, c.tx, c.actor, o.CustomerID); err == nil {
		rec = &sales.QuoteRecipient{
			Number:      cust.Number,
			Name:        cust.DisplayName,
			ContactName: cust.PrimaryContact,
			Street:      cust.Street,
			PostalCode:  cust.PostalCode,
			City:        cust.City,
			Country:     cust.Country,
		}
	}
	return sales.QuotePDFWithStationery(stationery, rec, o, o.TaxRegime == "small_business")
}
