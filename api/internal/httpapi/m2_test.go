package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestM2VATAddressesBrandingAndNotifications(t *testing.T) {
	e := setup(t)

	// USt-IdNr.-Prüfung lehnt ungültige Formate ab und bestätigt gültige EU-Nummern.
	st, check := e.do("GET", "/v1/vat/validate?vatId=DE123", userA, tenantA, "")
	if st != http.StatusOK || check["valid"].(bool) {
		t.Fatalf("expected invalid VAT for DE123, got %d %v", st, check)
	}
	st, check = e.do("GET", "/v1/vat/validate?vatId=DE%20123456789", userA, tenantA, "")
	if st != http.StatusOK || !check["valid"].(bool) || check["normalized"] != "DE123456789" {
		t.Fatalf("expected valid VAT for DE123456789, got %d %v", st, check)
	}

	// Kunde mit gültiger USt-IdNr. anlegen.
	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Good VAT GmbH","vatId":"DE123456789"}`)
	if st != http.StatusCreated {
		t.Fatalf("expected 201 for valid VAT, got %d %v", st, cust)
	}
	custID := cust["id"].(string)

	// Zusätzliche Adresse anlegen, auflisten und löschen.
	st, addr := e.do("POST", "/v1/customers/"+custID+"/addresses", userA, tenantA, `{"label":"Lager Süd","kind":"shipping","street":"Industriestr. 5","postalCode":"50667","city":"Köln","country":"DE"}`)
	if st != http.StatusCreated {
		t.Fatalf("create address: %d %v", st, addr)
	}
	addrID := addr["id"].(string)
	st, addrs := e.do("GET", "/v1/customers/"+custID+"/addresses", userA, tenantA, "")
	if st != http.StatusOK || len(addrs["items"].([]any)) != 1 {
		t.Fatalf("list addresses: %d %v", st, addrs)
	}
	st, _ = e.do("DELETE", "/v1/customers/"+custID+"/addresses/"+addrID, userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("delete address: %d", st)
	}

	// White-Label Branding speichern und lesen.
	st, br := e.do("PUT", "/v1/branding", userA, tenantA, `{"accent":"#1D4ED8","logoUrl":"https://cdn.example.com/logo.svg"}`)
	if st != http.StatusOK || br["accent"] != "#1D4ED8" {
		t.Fatalf("update branding: %d %v", st, br)
	}
	st, br = e.do("GET", "/v1/branding", userA, tenantA, "")
	if st != http.StatusOK || br["logoUrl"] != "https://cdn.example.com/logo.svg" {
		t.Fatalf("get branding: %d %v", st, br)
	}

	// Benachrichtigungen lesen und als gelesen markieren.
	st, notifs := e.do("GET", "/v1/notifications", userA, tenantA, "")
	if st != http.StatusOK || notifs["unread"].(float64) != 0 {
		t.Fatalf("list notifications: %d %v", st, notifs)
	}
	st, _ = e.do("POST", "/v1/notifications/read-all", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("read-all notifications: %d", st)
	}

	// Einzeln und gesammelt löschen, nur die eigenen.
	var nA, nB uuid.UUID
	for _, n := range []*uuid.UUID{&nA, &nB} {
		if err := e.owner.QueryRow(context.Background(), `INSERT INTO notifications (tenant_id, user_id, kind, title, body, href)
SELECT $1, user_id, 'test', 'Test', '', '' FROM identities WHERE issuer = 'dev' AND subject = $2 RETURNING id`, tenantA, userA).Scan(n); err != nil {
			t.Fatal(err)
		}
	}
	if st, _ = e.do("DELETE", "/v1/notifications/"+nA.String(), userB, tenantB, ""); st != http.StatusNotFound {
		t.Fatalf("delete foreign notification: %d", st)
	}
	if st, _ = e.do("DELETE", "/v1/notifications/"+nA.String(), userA, tenantA, ""); st != http.StatusNoContent {
		t.Fatalf("delete notification: %d", st)
	}
	if st, _ = e.do("DELETE", "/v1/notifications", userA, tenantA, ""); st != http.StatusNoContent {
		t.Fatalf("delete all notifications: %d", st)
	}
	if _, notifs = e.do("GET", "/v1/notifications", userA, tenantA, ""); len(notifs["items"].([]any)) != 0 {
		t.Fatalf("notifications after delete: %v", notifs)
	}

	// Bei aktiver sevDesk-Integration dürfen Kundenadressen in Manduo nicht bearbeitet werden.
	if _, err := e.owner.Exec(context.Background(), `UPDATE tenants SET master = 'sevdesk' WHERE id = $1`, tenantA); err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(), `UPDATE customers SET source = 'sevdesk' WHERE id = $1`, custID); err != nil {
		t.Fatal(err)
	}
	st, managedErr := e.do("POST", "/v1/customers/"+custID+"/addresses", userA, tenantA, `{"label":"Gesperrt","kind":"shipping","street":"Test 1","postalCode":"50667","city":"Köln","country":"DE"}`)
	if st != http.StatusConflict || managedErr["code"] != "managed_by_sevdesk" {
		t.Fatalf("expected 409 managed_by_sevdesk for sevDesk customer address, got %d %v", st, managedErr)
	}
}

func TestM2TenantLinkCSVImportAndOnboarding(t *testing.T) {
	e := setup(t)

	// 1. Onboarding-Assistent startet leer und zählt echte Einrichtungsschritte live hoch.
	st, ob := e.do("GET", "/v1/onboarding", userA, tenantA, "")
	e.expect(200, st, ob)
	if ob["dismissed"].(bool) || ob["completedCount"].(float64) != 0 || ob["totalCount"].(float64) != 5 {
		t.Fatalf("unexpected initial onboarding: %+v", ob)
	}

	// Branding + Kunde anlegen -> 2 Schritte erledigt.
	st, _ = e.do("PUT", "/v1/branding", userA, tenantA, `{"accent":"#2563EB","logoUrl":""}`)
	e.expect(200, st, nil)
	st, org := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","number":"K-100","name":"HMA Bau GmbH","email":"info@hma.example","postalCode":"10115","city":"Berlin","vatId":"DE123456789"}`)
	e.expect(201, st, org)
	orgID := org["id"].(string)

	st, person := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"person","firstName":"Eva","lastName":"Privat","email":"eva@privat.example"}`)
	e.expect(201, st, person)
	personID := person["id"].(string)

	st, ob = e.do("GET", "/v1/onboarding", userA, tenantA, "")
	e.expect(200, st, ob)
	if ob["completedCount"].(float64) != 2 || ob["percent"].(float64) != 40 {
		t.Fatalf("expected 2/5 onboarding steps done, got %+v", ob)
	}
	// Ausblenden und wieder einblenden.
	st, ob = e.do("POST", "/v1/onboarding/dismiss", userA, tenantA, `{"dismiss":true}`)
	e.expect(200, st, ob)
	if !ob["dismissed"].(bool) {
		t.Fatalf("expected onboarding dismissed=true: %+v", ob)
	}
	st, ob = e.do("POST", "/v1/onboarding/dismiss", userA, tenantA, `{"dismiss":false}`)
	e.expect(200, st, ob)
	if ob["dismissed"].(bool) {
		t.Fatalf("expected onboarding dismissed=false: %+v", ob)
	}

	// 2. Endkunde ↔ eigener Mandant Verknüpfung (beidseitig bestätigt, kein Datenzugriff).
	if st, errBody := e.do("POST", "/v1/customers/"+orgID+"/tenant-link", userA, tenantA, `{"targetSlug":"benouarets"}`); st != http.StatusConflict || errBody["code"] != "self_tenant_link" {
		t.Fatalf("expected 409 self_tenant_link, got %d %v", st, errBody)
	}
	if st, _ := e.do("POST", "/v1/customers/"+personID+"/tenant-link", userA, tenantA, `{"targetSlug":"hma-bau"}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for person tenant link, got %d", st)
	}
	st, link := e.do("POST", "/v1/customers/"+orgID+"/tenant-link", userA, tenantA, `{"targetSlug":"hma-bau"}`)
	e.expect(201, st, link)
	if link["status"] != "pending" || link["linkedTenantSlug"] != "hma-bau" {
		t.Fatalf("unexpected pending link: %+v", link)
	}
	linkID := link["id"].(string)
	// Doppelte Anfrage auf denselben Kunden wird abgewiesen.
	if st, errBody := e.do("POST", "/v1/customers/"+orgID+"/tenant-link", userA, tenantA, `{"targetSlug":"hma-bau"}`); st != http.StatusConflict || errBody["code"] != "tenant_link_exists" {
		t.Fatalf("expected 409 tenant_link_exists, got %d %v", st, errBody)
	}
	// Ziel-Mandant (hma-bau) sieht die eingehende Anfrage und bestätigt sie.
	st, incoming := e.do("GET", "/v1/tenant-links/incoming", userB, tenantB, "")
	e.expect(200, st, incoming)
	items := incoming["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != linkID {
		t.Fatalf("expected 1 incoming link for tenantB, got %+v", incoming)
	}
	st, confirmed := e.do("POST", "/v1/tenant-links/"+linkID+"/confirm", userB, tenantB, "")
	e.expect(200, st, confirmed)
	if confirmed["status"] != "confirmed" || confirmed["confirmedAt"] == nil {
		t.Fatalf("expected confirmed link: %+v", confirmed)
	}
	// Trotz bestätigter Verknüpfung darf tenantB keinerlei Kundendaten von tenantA lesen!
	if st, _ := e.do("GET", "/v1/customers/"+orgID, userB, tenantB, ""); st != http.StatusNotFound {
		t.Fatalf("linked tenant must never gain access to provider customer data, got %d", st)
	}
	// Anbieter kann Verknüpfung widerrufen.
	st, revoked := e.do("DELETE", "/v1/customers/"+orgID+"/tenant-link", userA, tenantA, "")
	e.expect(200, st, revoked)
	if revoked["status"] != "revoked" {
		t.Fatalf("expected revoked link: %+v", revoked)
	}

	// 3. CSV-Import mit Dublettenprüfung (deutsches Semikolon-CSV mit BOM, Dry-Run, Atomarität, Skip-Duplicates).
	csvWithError := "\ufeffArt;Kundennummer;Firma;Vorname;Nachname;E-Mail;PLZ;Ort;USt-IdNr.\n" +
		"Firma;K-200;HMA Duplikat GmbH;;;dup@hma.example;10115;Berlin;DE123456789\n" +
		"Firma;K-201;Nordwerk GmbH;;;kontakt@nordwerk.example;20095;Hamburg;DE987654321\n" +
		"Firma;K-202;Nordwerk Kopie;;;kontakt@nordwerk.example;20095;Hamburg;\n" +
		"Firma;K-203;Kaputt GmbH;;;bad@example.com;50667;Köln;DE123\n" +
		"Privatkunde;; ;Max;Mustermann;max@privat.example;80331;München;\n"

	st, dry := e.do("POST", "/v1/customers/import", userA, tenantA, `{"csv":`+jsonQuote(csvWithError)+`,"dryRun":true}`)
	e.expect(200, st, dry)
	if dry["totalRows"].(float64) != 5 || dry["validRows"].(float64) != 2 || dry["duplicateRows"].(float64) != 2 || dry["errorRows"].(float64) != 1 || dry["importedCount"].(float64) != 0 {
		t.Fatalf("unexpected dry-run result: %+v", dry)
	}

	csvClean := "Art;Kundennummer;Firma;Vorname;Nachname;E-Mail;PLZ;Ort;USt-IdNr.\n" +
		"Firma;K-100;HMA Bau GmbH;;;info@hma.example;10115;Berlin;DE123456789\n" +
		"Firma;K-201;Nordwerk GmbH;;;kontakt@nordwerk.example;20095;Hamburg;DE987654321\n" +
		"Privatkunde;;;Max;Mustermann;max@privat.example;80331;München;\n"

	// Ohne skipDuplicates lehnt der Import bei Dubletten atomar ab (422).
	st, blocked := e.do("POST", "/v1/customers/import", userA, tenantA, `{"csv":`+jsonQuote(csvClean)+`,"dryRun":false,"skipDuplicates":false}`)
	e.expect(422, st, blocked)
	if blocked["importedCount"].(float64) != 0 {
		t.Fatalf("expected 0 imported on 422: %+v", blocked)
	}
	// Mit skipDuplicates werden die 2 neuen Kunden importiert und die Dublette übersprungen.
	st, imp := e.do("POST", "/v1/customers/import", userA, tenantA, `{"csv":`+jsonQuote(csvClean)+`,"dryRun":false,"skipDuplicates":true}`)
	e.expect(201, st, imp)
	if imp["importedCount"].(float64) != 2 || imp["duplicateRows"].(float64) != 1 {
		t.Fatalf("unexpected import result: %+v", imp)
	}
	// Erneuter Import derselben Datei erkennt jetzt alle 3 Zeilen als Dubletten.
	st, second := e.do("POST", "/v1/customers/import", userA, tenantA, `{"csv":`+jsonQuote(csvClean)+`,"dryRun":true}`)
	e.expect(200, st, second)
	if second["duplicateRows"].(float64) != 3 || second["validRows"].(float64) != 0 {
		t.Fatalf("expected all 3 rows as duplicates on re-import: %+v", second)
	}
}

func jsonQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
