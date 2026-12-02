package billing

import (
	"encoding/json"
	"testing"
)

func TestMistralReceiptToleratesLooseTypes(t *testing.T) {
	raw := `{"vendor":"Deutsche Post AG","title":null,"invoiceNumber":84025919,"invoiceDate":"27.11.2026",
		"dueDate":null,"netAmount":"0,95 €","taxRatePercent":"0 %","taxAmount":0,"grossAmount":"0,95",
		"currency":"EUR","iban":null,"category":"Porto"}`
	var r mistralReceipt
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatal(err)
	}
	if deref(r.Vendor) != "Deutsche Post AG" || deref(r.InvoiceNumber) != "84025919" || deref(r.Title) != "" {
		t.Fatalf("texts: %+v", r)
	}
	if cents(r.NetAmount) != 95 || cents(r.GrossAmount) != 95 || cents(r.TaxAmount) != 0 || r.TaxRatePercent.v == nil || *r.TaxRatePercent.v != 0 {
		t.Fatalf("amounts: net %d gross %d tax %d", cents(r.NetAmount), cents(r.GrossAmount), cents(r.TaxAmount))
	}
	if r.DueDate != "" || r.IBAN != "" {
		t.Fatalf("nulls: %+v", r)
	}
}
