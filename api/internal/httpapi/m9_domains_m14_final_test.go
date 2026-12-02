package httpapi

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
	"github.com/benouarets-dev/manduo/api/internal/customers"
)

type fakeDNS struct {
	txt   map[string][]string
	cname map[string]string
}

func (f *fakeDNS) LookupTXT(_ context.Context, name string) ([]string, error) {
	v, ok := f.txt[name]
	if !ok {
		return nil, errors.New("nxdomain")
	}
	return v, nil
}

func (f *fakeDNS) LookupCNAME(_ context.Context, host string) (string, error) {
	v, ok := f.cname[host]
	if !ok {
		return "", errors.New("nxdomain")
	}
	return v, nil
}

func TestM14FinalInvoiceAdvanceSettlementAndConstructionWithholding(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv

	profile := `{"name":"HMA Bau GmbH","street":"Baustraße 10","postalCode":"10115","city":"Berlin",
		"vatId":"DE136695976","taxNumber":"12/345/67890","contact":"Bauleitung",
		"email":"rechnung@hma-bau.example","phone":"+49301234567","iban":"DE89 3704 0044 0532 0130 00"}`
	p.as(200, "PUT", "/billing-profile", profile)
	cust := p.as(200, "GET", "/customers/"+p.customer, "")
	p.as(200, "PUT", "/customers/"+p.customer,
		`{"kind":"organization","name":"Auftraggeber Projekt AG","email":"fibu@auftraggeber.example","street":"Projektweg 5","postalCode":"20095","city":"Hamburg","country":"DE","vatId":"DE123456789","leitwegId":"991-12345-67"}`,
		"If-Match", etag(int(cust["version"].(float64))))

	// 1. Zwei Abschlagsrechnungen über das Projekt ausstellen (10.000 € + 5.000 € netto, 19 % USt).
	project := e.project("fixed")
	draft1 := p.as(201, "POST", "/projects/"+project+"/installment-drafts",
		`{"kind":"advance","title":"1. Abschlag Rohbau","description":"Bodenplatte","netCents":1000000}`)
	draft2 := p.as(201, "POST", "/projects/"+project+"/installment-drafts",
		`{"kind":"advance","title":"2. Abschlag Dachstuhl","description":"Richtfest","netCents":500000}`)
	adv1 := p.as(201, "POST", "/invoice-installment-drafts/"+draft1["id"].(string)+"/issue",
		`{"date":"2026-10-15","advanceReceivedOn":"2026-10-14","taxRate":1900}`)
	adv2 := p.as(201, "POST", "/invoice-installment-drafts/"+draft2["id"].(string)+"/issue",
		`{"date":"2026-11-01","advanceReceivedOn":"2026-10-31","taxRate":1900}`)

	// 2. Schlussrechnung über 25.000 € netto (29.750 € brutto) mit Bauleistung OHNE Freistellungsbescheinigung.
	finalInv := p.as(201, "POST", "/invoices/final", fmt.Sprintf(`{
		"customerId":%q,"title":"Schlussrechnung Bauvorhaben Nord","date":"2026-11-25","dueDate":"2026-12-09","serviceDate":"2026-11-20",
		"taxRegime":"standard","constructionWork":true,
		"advanceInvoiceIds":[%q,%q],
		"items":[{"name":"Gesamtleistung Rohbau & Ausbau","unit":"Psch","quantityMilli":1000,"priceCents":2500000,"taxRate":1900}]
	}`, p.customer, adv1["id"], adv2["id"]))

	if finalInv["type"] != "final" || finalInv["grossCents"] != float64(2975000) || finalInv["withholdingTaxCents"] != float64(178500) {
		t.Fatalf("unexpected final invoice totals/withholding: %v", finalInv)
	}
	settlement := finalInv["finalSettlement"].(map[string]any)
	if settlement["deductedNetCents"] != float64(1500000) ||
		settlement["deductedTaxCents"] != float64(285000) ||
		settlement["deductedGrossCents"] != float64(1785000) ||
		settlement["remainingGrossCents"] != float64(1190000) ||
		settlement["netTransferCents"] != float64(1011500) ||
		settlement["exemptionApplied"] != false {
		t.Fatalf("unexpected final settlement breakdown: %v", settlement)
	}

	// 3. Doppelte Verrechnung derselben Abschlagsrechnung wird abgewiesen (409 advance_already_settled).
	dup := p.as(409, "POST", "/invoices/final", fmt.Sprintf(`{
		"customerId":%q,"title":"Doppelte Schlussrechnung","date":"2026-11-25","serviceDate":"2026-11-20",
		"taxRegime":"standard","advanceInvoiceIds":[%q],
		"items":[{"name":"Test","unit":"Psch","quantityMilli":1000,"priceCents":2500000,"taxRate":1900}]
	}`, p.customer, adv1["id"]))
	if dup["code"] != "advance_already_settled" {
		t.Fatalf("expected advance_already_settled, got %v", dup)
	}

	// 4. XRechnung-UBL und ZUGFeRD-PDF/A-3b der Schlussrechnung prüfen (BT-113 PrepaidAmount = 17850.00, BT-115 PayableAmount = 11900.00).
	finalID := finalInv["id"].(string)
	rx := e.raw("GET", "/v1/invoices/"+finalID+"/xrechnung", userA, tenantA, "", "", nil)
	if rx.Code != http.StatusOK || !strings.Contains(rx.Body.String(), `<cbc:PrepaidAmount currencyID="EUR">17850.00</cbc:PrepaidAmount>`) ||
		!strings.Contains(rx.Body.String(), `<cbc:PayableAmount currencyID="EUR">11900.00</cbc:PayableAmount>`) {
		t.Fatalf("unexpected final invoice UBL: %d %s", rx.Code, rx.Body.String())
	}
	rz := e.raw("GET", "/v1/invoices/"+finalID+"/zugferd", userA, tenantA, "", "", nil)
	if rz.Code != http.StatusOK {
		t.Fatalf("final invoice zugferd failed: %d", rz.Code)
	}
	verifyPDFXrefAndPDFA3(t, rz.Body.Bytes())
	ciiBytes, err := billing.ExtractFacturXXML(rz.Body.Bytes())
	if err != nil {
		t.Fatalf("extract final factur-x.xml: %v", err)
	}
	var parsed any
	if err := xml.Unmarshal(ciiBytes, &parsed); err != nil {
		t.Fatalf("invalid final CII XML: %v", err)
	}
	if !strings.Contains(string(ciiBytes), "<ram:TotalPrepaidAmount>17850.00</ram:TotalPrepaidAmount>") ||
		!strings.Contains(string(ciiBytes), "<ram:DuePayableAmount>11900.00</ram:DuePayableAmount>") {
		t.Fatalf("unexpected final invoice CII XML:\n%s", ciiBytes)
	}
	if dumpDir := os.Getenv("MANDUO_DUMP_FINAL_DIR"); dumpDir != "" {
		_ = os.WriteFile(filepath.Join(dumpDir, "final-380-ubl.xml"), rx.Body.Bytes(), 0o600)
		_ = os.WriteFile(filepath.Join(dumpDir, "final-380-facturx.xml"), ciiBytes, 0o600)
	}

	// 5. Storno der Schlussrechnung gibt Abschläge wieder frei; neue Schlussrechnung MIT § 48b Freistellungsbescheinigung -> 0 € Bauabzugsteuer!
	p.as(200, "POST", "/invoices/"+finalID+"/cancel", "")
	finalExempt := p.as(201, "POST", "/invoices/final", fmt.Sprintf(`{
		"customerId":%q,"title":"Schlussrechnung mit § 48b","date":"2026-11-25","dueDate":"2026-12-09","serviceDate":"2026-11-20",
		"taxRegime":"standard","constructionWork":true,
		"exemptionCertNumber":"FSB-2026-998877","exemptionValidUntil":"2027-12-31",
		"advanceInvoiceIds":[%q,%q],
		"items":[{"name":"Gesamtleistung Rohbau & Ausbau","unit":"Psch","quantityMilli":1000,"priceCents":2500000,"taxRate":1900}]
	}`, p.customer, adv1["id"], adv2["id"]))
	if finalExempt["withholdingTaxCents"] != nil && finalExempt["withholdingTaxCents"] != float64(0) {
		t.Fatalf("expected 0 withholding tax with valid § 48b certificate, got %v", finalExempt["withholdingTaxCents"])
	}
	exemptSettlement := finalExempt["finalSettlement"].(map[string]any)
	if exemptSettlement["exemptionApplied"] != true || exemptSettlement["netTransferCents"] != float64(1190000) {
		t.Fatalf("expected exemptionApplied=true and full netTransferCents: %v", exemptSettlement)
	}
}

func TestM9CustomDomainsTXTVerificationAndHostResolution(t *testing.T) {
	e := setup(t)
	dns := &fakeDNS{txt: map[string][]string{}, cname: map[string]string{}}
	prev := customers.DefaultDNSResolver
	customers.DefaultDNSResolver = dns
	t.Cleanup(func() { customers.DefaultDNSResolver = prev })

	// 1. Gesperrte Hosts werden abgelehnt.
	for _, forbidden := range []string{"localhost", "evil.manduo.app", "127.0.0.1", "intern.local"} {
		st, out := e.do("POST", "/v1/domains", userA, tenantA, fmt.Sprintf(`{"host":%q}`, forbidden))
		if st != http.StatusUnprocessableEntity || out["code"] != "domain_not_allowed" {
			t.Fatalf("host %q must be rejected with 422 domain_not_allowed, got %d %v", forbidden, st, out)
		}
	}

	// 2. Eigene Domain anlegen (pending_txt) + Mandant B darf denselben Host nicht beanspruchen.
	st, dom := e.do("POST", "/v1/domains", userA, tenantA, `{"host":"Portal.HMA-Bau.de."}`)
	e.expect(201, st, dom)
	domID := dom["id"].(string)
	token := dom["txtToken"].(string)
	if dom["host"] != "portal.hma-bau.de" || dom["status"] != "pending_txt" || dom["txtRecordName"] != "_manduo.portal.hma-bau.de" {
		t.Fatalf("unexpected domain created: %v", dom)
	}
	st, dup := e.do("POST", "/v1/domains", userB, tenantB, `{"host":"portal.hma-bau.de"}`)
	if st != http.StatusConflict || dup["code"] != "domain_already_exists" {
		t.Fatalf("cross-tenant domain takeover must fail with 409, got %d %v", st, dup)
	}

	// Unverifizierte Domain liefert öffentlich 404.
	rPub := e.raw("GET", "/v1/portals/by-host/portal.hma-bau.de", "", "", "", "", nil)
	if rPub.Code != http.StatusNotFound {
		t.Fatalf("unverified domain must not resolve publicly, got %d", rPub.Code)
	}

	// 3. Verifikation Schritt 1: nur TXT vorhanden -> pending_dns (weiterhin 404 öffentlich).
	dns.txt["_manduo.portal.hma-bau.de"] = []string{token}
	st, ver1 := e.do("POST", "/v1/domains/"+domID+"/verify", userA, tenantA, "")
	e.expect(200, st, ver1)
	if ver1["status"] != "pending_dns" {
		t.Fatalf("expected pending_dns after TXT only, got %v", ver1)
	}
	if r := e.raw("GET", "/v1/portals/by-host/portal.hma-bau.de", "", "", "", "", nil); r.Code != http.StatusNotFound {
		t.Fatalf("pending_dns domain must not resolve publicly, got %d", r.Code)
	}

	// 4. Verifikation Schritt 2: TXT + CNAME portals.manduo.app. -> active & öffentliche Host-Auflösung!
	dns.cname["portal.hma-bau.de"] = "portals.manduo.app."
	st, ver2 := e.do("POST", "/v1/domains/"+domID+"/verify", userA, tenantA, "")
	e.expect(200, st, ver2)
	if ver2["status"] != "active" {
		t.Fatalf("expected active after TXT+CNAME, got %v", ver2)
	}
	rActive := e.raw("GET", "/v1/portals/by-host/portal.hma-bau.de", "", "", "", "", nil)
	if rActive.Code != http.StatusOK || !bytes.Contains(rActive.Body.Bytes(), []byte(tenantA)) {
		t.Fatalf("active domain must resolve to tenantA: %d %s", rActive.Code, rActive.Body.String())
	}

	// 5. DNS fällt weg -> Nachprüfung setzt degraded & sperrt sofort die öffentliche Auflösung.
	delete(dns.cname, "portal.hma-bau.de")
	st, ver3 := e.do("POST", "/v1/domains/"+domID+"/verify", userA, tenantA, "")
	e.expect(200, st, ver3)
	if ver3["status"] != "degraded" {
		t.Fatalf("expected degraded when CNAME removed, got %v", ver3)
	}
	if r := e.raw("GET", "/v1/portals/by-host/portal.hma-bau.de", "", "", "", "", nil); r.Code != http.StatusNotFound {
		t.Fatalf("degraded domain must not resolve publicly, got %d", r.Code)
	}

	// 6. Mandant B sieht Domain nicht und darf nicht löschen; Mandant A löscht sofort.
	if st, _ := e.do("DELETE", "/v1/domains/"+domID, userB, tenantB, ""); st != http.StatusNotFound {
		t.Fatalf("tenantB must not delete tenantA domain, got %d", st)
	}
	st, _ = e.do("DELETE", "/v1/domains/"+domID, userA, tenantA, "")
	e.expect(200, st, nil)
	st, list := e.do("GET", "/v1/domains", userA, tenantA, "")
	e.expect(200, st, list)
	if len(list["items"].([]any)) != 0 {
		t.Fatalf("expected empty domain list after delete, got %v", list)
	}
}
