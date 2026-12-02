package httpapi

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/billing"
)

func verifyPDFXrefAndPDFA3(t *testing.T, pdf []byte) {
	t.Helper()
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.7")) {
		t.Fatalf("expected %%PDF-1.7 header, got %q", pdf[:min(16, len(pdf))])
	}
	for _, marker := range []string{
		"/OutputIntents [",
		"/S /GTS_PDFA1",
		"/AF [",
		"/AFRelationship /Alternative",
		"/Subtype /text#2Fxml",
		"/F (factur-x.xml)",
		"/UF (factur-x.xml)",
		"<pdfaid:part>3</pdfaid:part>",
		"<pdfaid:conformance>B</pdfaid:conformance>",
		"<fx:DocumentType>INVOICE</fx:DocumentType>",
		"<fx:DocumentFileName>factur-x.xml</fx:DocumentFileName>",
		"<fx:Version>1.0</fx:Version>",
		"<fx:ConformanceLevel>EN 16931</fx:ConformanceLevel>",
		"/ID [<",
	} {
		if !bytes.Contains(pdf, []byte(marker)) {
			t.Fatalf("ZUGFeRD PDF/A-3b missing required marker %q", marker)
		}
	}
	// Exakte Prüfung der xref-Tabelle und aller Objekt-Offsets.
	startIdx := bytes.LastIndex(pdf, []byte("startxref\n"))
	if startIdx < 0 {
		t.Fatal("PDF missing startxref")
	}
	lines := strings.Split(strings.TrimSpace(string(pdf[startIdx:])), "\n")
	if len(lines) < 3 || lines[2] != "%%EOF" {
		t.Fatalf("malformed PDF trailer: %v", lines)
	}
	xrefOffset, err := strconv.Atoi(strings.TrimSpace(lines[1]))
	if err != nil || xrefOffset <= 0 || xrefOffset >= len(pdf) {
		t.Fatalf("invalid xref offset %q: %v", lines[1], err)
	}
	xrefLines := strings.Split(string(pdf[xrefOffset:startIdx]), "\n")
	if len(xrefLines) < 3 || xrefLines[0] != "xref" {
		t.Fatalf("expected xref at offset %d, got %q", xrefOffset, xrefLines[0])
	}
	countParts := strings.Fields(xrefLines[1])
	totalObjs, err := strconv.Atoi(countParts[1])
	if err != nil || totalObjs < 5 {
		t.Fatalf("invalid xref count line: %q", xrefLines[1])
	}
	for objNum := 1; objNum < totalObjs; objNum++ {
		entry := xrefLines[2+objNum]
		if strings.HasSuffix(strings.TrimSpace(entry), "f") {
			continue
		}
		off, err := strconv.Atoi(entry[:10])
		if err != nil || off <= 0 || off >= len(pdf) {
			t.Fatalf("invalid xref entry for obj %d: %q", objNum, entry)
		}
		wantHeader := fmt.Sprintf("%d 0 obj", objNum)
		if !bytes.HasPrefix(pdf[off:], []byte(wantHeader)) {
			t.Fatalf("xref offset %d for obj %d does not point to %q (got %q)",
				off, objNum, wantHeader, pdf[off:min(len(pdf), off+24)])
		}
	}
}

func TestZUGFeRDPDFA3CreditNotesStornosAndGoBDExport(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv

	// 1. Ausstellerprofil und vollständige Kundendaten setzen.
	profile := `{"name":"Manduo Muster GmbH","street":"Beispielstraße 42","postalCode":"10115","city":"Berlin",
		"vatId":"DE136695976","taxNumber":"12/345/67890","contact":"Buchhaltung",
		"email":"rechnung@example.org","phone":"+49301234567","iban":"DE89 3704 0044 0532 0130 00"}`
	p.as(200, "PUT", "/billing-profile", profile)
	cust := p.as(200, "GET", "/customers/"+p.customer, "")
	p.as(200, "PUT", "/customers/"+p.customer,
		`{"kind":"organization","name":"HMA Testbau GmbH","email":"fibu@example.com","street":"Werkstraße 9","postalCode":"20095","city":"Hamburg","country":"DE","vatId":"DE123456789","leitwegId":"991-12345-67"}`,
		"If-Match", etag(int(cust["version"].(float64))))

	// 2. Standardrechnung, Gutschrift mit Rechnungsbezug und Stornorechnung erzeugen.
	inv := p.as(201, "POST", "/invoices", fmt.Sprintf(`{
		"customerId":%q,"title":"Beratung November","date":"2026-11-10","dueDate":"2026-11-24","serviceDate":"2026-11-05",
		"items":[{"name":"Systemarchitektur","text":"Konzept & Review","unit":"Std","quantityMilli":2000,"priceCents":15000,"taxRate":1900}]
	}`, p.customer))
	if inv["hasDocument"] != true {
		t.Fatalf("native invoice must archive ZUGFeRD PDF immediately: %v", inv)
	}
	invID := inv["id"].(string)
	invNum := inv["number"].(string)

	credit := p.as(201, "POST", "/credit-notes", fmt.Sprintf(`{
		"customerId":%q,"invoiceId":%q,"title":"Kulanzgutschrift","date":"2026-11-12","taxRegime":"standard",
		"items":[{"name":"Nachlass Beratung","unit":"Psch","quantityMilli":1000,"priceCents":5000,"taxRate":1900}]
	}`, p.customer, invID))
	if credit["hasDocument"] != true {
		t.Fatalf("credit note must archive ZUGFeRD PDF immediately: %v", credit)
	}
	creditID := credit["id"].(string)

	storno := p.as(200, "POST", "/invoices/"+invID+"/cancel", "")
	if storno["hasDocument"] != true {
		t.Fatalf("cancellation must archive ZUGFeRD PDF immediately: %v", storno)
	}
	stornoID := storno["id"].(string)

	smallInv := p.as(201, "POST", "/invoices", fmt.Sprintf(`{
		"customerId":%q,"title":"Kleinunternehmerleistung","date":"2026-11-13","serviceDate":"2026-11-13",
		"taxRegime":"small_business",
		"items":[{"name":"Einrichtung","unit":"Psch","quantityMilli":1000,"priceCents":40000,"taxRate":0}]
	}`, p.customer))
	smallID := smallInv["id"].(string)

	rcInv := p.as(201, "POST", "/invoices", fmt.Sprintf(`{
		"customerId":%q,"title":"Bauleistung § 13b","date":"2026-11-14","serviceDate":"2026-11-14",
		"taxRegime":"reverse_charge",
		"items":[{"name":"Montage","unit":"Psch","quantityMilli":1000,"priceCents":80000,"taxRate":0}]
	}`, p.customer))
	rcID := rcInv["id"].(string)

	// 3. Stammdaten nachträglich ändern -> bestehende Belege müssen eingefroren bleiben!
	p.as(200, "PUT", "/billing-profile", strings.Replace(profile, "Manduo Muster GmbH", "Geänderter Name GmbH", 1))
	cust = p.as(200, "GET", "/customers/"+p.customer, "")
	p.as(200, "PUT", "/customers/"+p.customer,
		`{"kind":"organization","name":"Geänderter Kunde AG","email":"neu@example.com","street":"Neuweg 1","postalCode":"80331","city":"München","country":"DE"}`,
		"If-Match", etag(int(cust["version"].(float64))))

	// 4. ZUGFeRD-PDF/A-3b und XRechnung-UBL für Rechnung, Gutschrift und Storno prüfen.
	cases := []struct {
		id       string
		tag      string
		typeCode string
		credit   bool
		refNum   string
	}{
		{invID, "380-standard", "380", false, ""},
		{creditID, "381-creditnote", "381", true, invNum},
		{stornoID, "381-storno", "381", true, invNum},
		{smallID, "380-small-business", "380", false, ""},
		{rcID, "380-reverse-charge", "380", false, ""},
	}
	for _, tc := range cases {
		// ZUGFeRD-Endpunkt + Standard-PDF-Endpunkt + Portal-ZUGFeRD-Endpunkt
		rz := e.raw("GET", "/v1/invoices/"+tc.id+"/zugferd", userA, tenantA, "", "", nil)
		if rz.Code != http.StatusOK || rz.Header().Get("Content-Type") != "application/pdf" {
			t.Fatalf("zugferd %s failed: %d %s", tc.id, rz.Code, rz.Body.String())
		}
		pdfBytes := rz.Body.Bytes()
		verifyPDFXrefAndPDFA3(t, pdfBytes)

		rp := e.raw("GET", "/v1/invoices/"+tc.id+"/pdf", userA, tenantA, "", "", nil)
		if rp.Code != http.StatusOK || !bytes.Equal(rp.Body.Bytes(), pdfBytes) {
			t.Fatalf("/pdf must serve identical archived ZUGFeRD PDF for %s (status %d)", tc.id, rp.Code)
		}
		rPortal := e.raw("GET", "/v1/portal/invoices/"+tc.id+"/zugferd", "muster", tenantA, p.customer, "", nil)
		if rPortal.Code != http.StatusOK || !bytes.Equal(rPortal.Body.Bytes(), pdfBytes) {
			t.Fatalf("portal zugferd failed for %s: %d", tc.id, rPortal.Code)
		}
		// Eingebettete factur-x.xml extrahieren und prüfen.
		ciiBytes, err := billing.ExtractFacturXXML(pdfBytes)
		if err != nil {
			t.Fatalf("extract factur-x.xml for %s: %v", tc.id, err)
		}
		var parsedCII any
		if err := xml.Unmarshal(ciiBytes, &parsedCII); err != nil {
			t.Fatalf("invalid embedded CII XML for %s: %v\n%s", tc.id, err, ciiBytes)
		}
		ciiStr := string(ciiBytes)
		for _, want := range []string{
			"urn:cen.eu:en16931:2017",
			"<ram:TypeCode>" + tc.typeCode + "</ram:TypeCode>",
			"Manduo Muster GmbH",
			"HMA Testbau GmbH",
			"991-12345-67",
			"DE89370400440532013000",
		} {
			if !strings.Contains(ciiStr, want) {
				t.Fatalf("embedded CII XML for %s missing %q:\n%s", tc.id, want, ciiStr)
			}
		}
		if tc.refNum != "" && !strings.Contains(ciiStr, "<ram:IssuerAssignedID>"+tc.refNum+"</ram:IssuerAssignedID>") {
			t.Fatalf("embedded CII XML for %s missing reference to %s:\n%s", tc.id, tc.refNum, ciiStr)
		}
		if strings.Contains(ciiStr, "Geänderter Name GmbH") || strings.Contains(ciiStr, "Geänderter Kunde AG") {
			t.Fatalf("embedded CII XML for %s was mutated by later master data change", tc.id)
		}
		// EN 16931 BR-27: Artikelpreis (ChargeAmount) darf nie negativ sein!
		if strings.Contains(ciiStr, "<ram:ChargeAmount>-") {
			t.Fatalf("EN 16931 BR-27 violation (negative ChargeAmount) in %s:\n%s", tc.id, ciiStr)
		}

		// XRechnung-UBL prüfen (Invoice vs CreditNote).
		rx := e.raw("GET", "/v1/invoices/"+tc.id+"/xrechnung", userA, tenantA, "", "", nil)
		if rx.Code != http.StatusOK {
			t.Fatalf("xrechnung %s failed: %d", tc.id, rx.Code)
		}
		ublStr := rx.Body.String()
		if tc.id == smallID {
			const note = "Umsatzsteuer nicht erhoben gemäß §19UStG."
			if !strings.Contains(ciiStr, "<ram:ExemptionReason>"+note+"</ram:ExemptionReason>") ||
				!strings.Contains(ublStr, "<cbc:TaxExemptionReason>"+note+"</cbc:TaxExemptionReason>") {
				t.Fatal("the small-business tax note must be present in both XML formats")
			}
		}

		var parsedUBL any
		if err := xml.Unmarshal(rx.Body.Bytes(), &parsedUBL); err != nil {
			t.Fatalf("invalid UBL XML for %s: %v", tc.id, err)
		}
		if tc.credit {
			if !strings.Contains(ublStr, "<cn:CreditNote") || !strings.Contains(ublStr, "<cbc:CreditNoteTypeCode>381</cbc:CreditNoteTypeCode>") ||
				!strings.Contains(ublStr, "<cbc:CreditedQuantity") || !strings.Contains(ublStr, "<cbc:ID>"+tc.refNum+"</cbc:ID>") {
				t.Fatalf("invalid UBL CreditNote for %s:\n%s", tc.id, ublStr)
			}
		} else if !strings.Contains(ublStr, "<ubl:Invoice") || !strings.Contains(ublStr, "<cbc:InvoiceTypeCode>380</cbc:InvoiceTypeCode>") {
			t.Fatalf("invalid UBL Invoice for %s:\n%s", tc.id, ublStr)
		}
		if strings.Contains(ublStr, "<cbc:PriceAmount currencyID=\"EUR\">-") {
			t.Fatalf("EN 16931 BR-27 violation (negative PriceAmount) in UBL %s:\n%s", tc.id, ublStr)
		}
		if strings.Contains(ublStr, "Geänderter Name GmbH") || strings.Contains(ublStr, "Geänderter Kunde AG") {
			t.Fatalf("UBL XML for %s was mutated by later master data change", tc.id)
		}
		if dumpDir := os.Getenv("MANDUO_DUMP_EINV_DIR"); dumpDir != "" {
			_ = os.WriteFile(filepath.Join(dumpDir, tc.tag+"-ubl.xml"), rx.Body.Bytes(), 0o600)
			_ = os.WriteFile(filepath.Join(dumpDir, tc.tag+"-facturx.xml"), ciiBytes, 0o600)
			_ = os.WriteFile(filepath.Join(dumpDir, tc.tag+"-zugferd.pdf"), pdfBytes, 0o600)
		}
	}

	// Mandanten- und Portalisolation für ZUGFeRD prüfen.
	if r := e.raw("GET", "/v1/invoices/"+invID+"/zugferd", userB, tenantB, "", "", nil); r.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant zugferd must be 404, got %d", r.Code)
	}
	if r := e.raw("GET", "/v1/portal/invoices/"+invID+"/zugferd", "otto", tenantA, p.customer, "", nil); r.Code != http.StatusForbidden {
		t.Fatalf("portal employee must not access zugferd, got %d", r.Code)
	}

	// 5. GoBD-Prüferexport prüfen (Berechtigung, Zeitraumfilter, ZIP-Inhalt, Prüfsummen, Audit-Kette, Mandantentrennung).
	if r := e.raw("GET", "/v1/gobd/export?from=2026-12-01&to=2026-11-01", userA, tenantA, "", "", nil); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid gobd date range must be 422, got %d", r.Code)
	}
	if r := e.raw("GET", "/v1/gobd/export", "otto", tenantA, "", "", nil); r.Code != http.StatusForbidden {
		t.Fatalf("non-staff user must not access gobd export, got %d", r.Code)
	}

	rExport := e.raw("GET", "/v1/gobd/export?from=2026-01-01&to=2026-12-31", userA, tenantA, "", "", nil)
	if rExport.Code != http.StatusOK || rExport.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("gobd export failed: %d %s", rExport.Code, rExport.Body.String())
	}
	zr, err := zip.NewReader(bytes.NewReader(rExport.Body.Bytes()), int64(rExport.Body.Len()))
	if err != nil {
		t.Fatalf("open gobd zip: %v", err)
	}
	entries := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read zip entry %s: %v", f.Name, err)
		}
		entries[f.Name] = b
	}
	for _, required := range []string{
		"index.xml", "invoices.csv", "invoice_items.csv", "payments.csv",
		"customers.csv", "audit_events.csv", "document_hashes.csv", "manifest.json",
	} {
		if _, ok := entries[required]; !ok {
			t.Fatalf("gobd export missing %s", required)
		}
	}
	var parsedIndex any
	if err := xml.Unmarshal(entries["index.xml"], &parsedIndex); err != nil {
		t.Fatalf("invalid GDPdU index.xml: %v", err)
	}

	// Manifest und SHA-256 jeder Datei im ZIP verifizieren.
	var manifest struct {
		Standard   string `json:"standard"`
		AuditChain struct {
			Valid    bool   `json:"valid"`
			Count    int    `json:"count"`
			HeadHash string `json:"headHash"`
		} `json:"auditChain"`
		Counts struct {
			Invoices          int `json:"invoices"`
			ArchivedDocuments int `json:"archivedDocuments"`
		} `json:"counts"`
		Files []struct {
			Path   string `json:"path"`
			Bytes  int    `json:"bytes"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal(entries["manifest.json"], &manifest); err != nil {
		t.Fatalf("parse manifest.json: %v", err)
	}
	if manifest.Standard != "GoBD/GDPdU" || !manifest.AuditChain.Valid || manifest.AuditChain.Count == 0 || manifest.AuditChain.HeadHash == "" {
		t.Fatalf("unexpected manifest audit/header: %+v", manifest)
	}
	if manifest.Counts.Invoices != 5 || manifest.Counts.ArchivedDocuments < 10 {
		t.Fatalf("expected 5 invoices and >=10 archived docs (zugferd+xrechnung each), got %+v", manifest.Counts)
	}
	for _, f := range manifest.Files {
		raw, ok := entries[f.Path]
		if !ok {
			t.Fatalf("manifest lists missing file %s", f.Path)
		}
		sum := sha256.Sum256(raw)
		if len(raw) != f.Bytes || hex.EncodeToString(sum[:]) != f.SHA256 {
			t.Fatalf("checksum mismatch for %s", f.Path)
		}
	}

	// CSV-Inhalt (Semikolon-getrennt, Aufbewahrungsfrist 2034-12-31, gobd.exported im Audit-Log) prüfen.
	invCSV := csv.NewReader(bytes.NewReader(entries["invoices.csv"]))
	invCSV.Comma = ';'
	invRows, err := invCSV.ReadAll()
	if err != nil || len(invRows) != 6 {
		t.Fatalf("expected header + 5 invoice rows in invoices.csv, got %d (err=%v)", len(invRows), err)
	}
	if !strings.Contains(string(entries["invoices.csv"]), "2034-12-31") {
		t.Fatalf("expected 8-year GoBD retention_until 2034-12-31 in invoices.csv:\n%s", entries["invoices.csv"])
	}
	if !strings.Contains(string(entries["audit_events.csv"]), ";gobd.exported;") {
		t.Fatalf("expected gobd.exported audit event in audit_events.csv")
	}

	// Mandant B darf im eigenen GoBD-Export keine Daten von Mandant A sehen.
	rExportB := e.raw("GET", "/v1/gobd/export", userB, tenantB, "", "", nil)
	if rExportB.Code != http.StatusOK {
		t.Fatalf("tenantB gobd export failed: %d", rExportB.Code)
	}
	zrB, err := zip.NewReader(bytes.NewReader(rExportB.Body.Bytes()), int64(rExportB.Body.Len()))
	if err != nil {
		t.Fatalf("open tenantB gobd zip: %v", err)
	}
	for _, f := range zrB.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if bytes.Contains(b, []byte(invNum)) || bytes.Contains(b, []byte("HMA Testbau GmbH")) {
			t.Fatalf("tenant isolation breach: tenantB export file %s contains tenantA data", f.Name)
		}
	}
}
