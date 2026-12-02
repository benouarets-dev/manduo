package httpapi

import (
	"fmt"
	"net/http"
	"testing"
)

func TestInstallmentInvoiceWithOptionalSignedAgreement(t *testing.T) {
	e := setupSales(t)
	project := e.project("fixed")

	st, unlinked := e.do("POST", "/v1/invoices", userA, tenantA, fmt.Sprintf(`{
		"customerId": %q,
		"type": "installment",
		"title": "Rate 1/3",
		"draft": true,
		"items": [{"name":"Rate 1","unit":"pauschal","quantityMilli":1000,"priceCents":50000,"taxRate":1900}]
	}`, e.customer))
	e.expect(http.StatusCreated, st, unlinked)
	unlinkedID := unlinked["id"].(string)
	st, sent := e.do("POST", "/v1/invoices/"+unlinkedID+"/send", userA, tenantA, "")
	e.expect(http.StatusOK, st, sent)
	if sent["type"] != "installment" || sent["status"] != "open" || sent["installmentAgreementId"] != nil {
		t.Fatalf("unexpected installment invoice without agreement: %v", sent)
	}

	// Signaturanfrage für eine Ratenvereinbarung anlegen (noch pending -> weiterhin 422).
	st, sigReq := e.do("POST", "/v1/signatures", userA, tenantA, fmt.Sprintf(`{
		"customerId": %q,
		"scopeType": "project",
		"scopeId": %q,
		"title": "Ratenvereinbarung 2026-01",
		"description": "3 Raten à 500 EUR"
	}`, e.customer, project))
	e.expect(http.StatusCreated, st, sigReq)
	sigID := sigReq["id"].(string)

	st, pendingErr := e.do("POST", "/v1/invoices", userA, tenantA, fmt.Sprintf(`{
		"customerId": %q,
		"type": "installment",
		"installmentAgreementId": %q,
		"draft": true,
		"items": [{"name":"Rate 1","unit":"pauschal","quantityMilli":1000,"priceCents":50000,"taxRate":1900}]
	}`, e.customer, sigID))
	e.expect(http.StatusUnprocessableEntity, st, pendingErr)

	// Nach der Unterschrift kann die Vereinbarung verknüpft werden.
	st, signed := e.do("POST", "/v1/signatures/"+sigID+"/sign", userA, tenantA, `{"signerName":"Otto Kunde","accept":true}`)
	e.expect(http.StatusOK, st, signed)

	st, agreements := e.do("GET", "/v1/signed-agreements?customerId="+e.customer, userA, tenantA, "")
	e.expect(http.StatusOK, st, agreements)
	agList := agreements["items"].([]any)
	if len(agList) != 1 || agList[0].(map[string]any)["id"] != sigID {
		t.Fatalf("unexpected signed agreements: %v", agreements)
	}

	// Eine unterschriebene Ratenvereinbarung kann auch ohne Lieferdatum verknüpft werden.
	st, inv := e.do("POST", "/v1/invoices", userA, tenantA, fmt.Sprintf(`{
		"customerId": %q,
		"type": "installment",
		"installmentAgreementId": %q,
		"draft": true,
		"items": [{"name":"Rate 1","unit":"pauschal","quantityMilli":1000,"priceCents":50000,"taxRate":1900}]
	}`, e.customer, sigID))
	e.expect(http.StatusCreated, st, inv)
	if inv["type"] != "installment" || inv["installmentAgreementId"] != sigID || inv["installmentAgreementTitle"] != "Ratenvereinbarung 2026-01" || inv["serviceDate"] != nil {
		t.Fatalf("unexpected installment invoice: %v", inv)
	}
	st, updated := e.do("PUT", "/v1/invoices/"+inv["id"].(string), userA, tenantA, fmt.Sprintf(`{
		"customerId": %q,
		"type": "installment",
		"installmentAgreementId": "00000000-0000-0000-0000-000000000000",
		"items": [{"name":"Rate 1","unit":"pauschal","quantityMilli":1000,"priceCents":50000,"taxRate":1900}]
	}`, e.customer))
	e.expect(http.StatusOK, st, updated)
	if updated["installmentAgreementId"] != nil || updated["installmentAgreementTitle"] != nil {
		t.Fatalf("expected agreement to be unlinked: %v", updated)
	}

	// Ein anderer Kunde darf diese Vereinbarung nicht verwenden.
	st, otherCust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Fremdkunde GmbH"}`)
	e.expect(http.StatusCreated, st, otherCust)
	st, wrongCust := e.do("POST", "/v1/invoices", userA, tenantA, fmt.Sprintf(`{
		"customerId": %q,
		"type": "installment",
		"installmentAgreementId": %q,
		"draft": true,
		"items": [{"name":"Rate 1","unit":"pauschal","quantityMilli":1000,"priceCents":50000,"taxRate":1900}]
	}`, otherCust["id"].(string), sigID))
	e.expect(http.StatusUnprocessableEntity, st, wrongCust)
}

func TestInventoryWarehousesAndMovements(t *testing.T) {
	e := setupSales(t)

	// Artikel anlegen.
	st, art := e.do("POST", "/v1/articles", userA, tenantA, `{
		"number": "HW-100",
		"name": "WLAN Access Point",
		"description": "Wi-Fi 7 Deckenmontage",
		"unit": "Stk",
		"priceCents": 18900,
		"purchasePriceCents": 11500,
		"taxRate": 1900
	}`)
	e.expect(http.StatusCreated, st, art)
	artID := art["id"].(string)

	// Zwei Lager-Standorte anlegen.
	st, mainWh := e.do("POST", "/v1/warehouses", userA, tenantA, `{
		"name": "Hauptlager",
		"code": "HL-01",
		"location": "Berlin, Halle A",
		"description": "Zentrallager",
		"isDefault": true
	}`)
	e.expect(http.StatusCreated, st, mainWh)
	mainID := mainWh["id"].(string)

	st, vanWh := e.do("POST", "/v1/warehouses", userA, tenantA, `{
		"name": "Servicefahrzeug 1",
		"code": "KFZ-01",
		"location": "Mobil",
		"isDefault": false
	}`)
	e.expect(http.StatusCreated, st, vanWh)
	vanID := vanWh["id"].(string)

	// Wareneingang: +10 Stk (10000 milli) ins Hauptlager.
	st, inMove := e.do("POST", "/v1/inventory/movements", userA, tenantA, fmt.Sprintf(`{
		"articleId": %q,
		"warehouseId": %q,
		"kind": "in",
		"quantityMilli": 10000,
		"reference": "LS-2026-001",
		"note": "Lieferung Distributor"
	}`, artID, mainID))
	e.expect(http.StatusCreated, st, inMove)
	if inMove["kind"] != "in" || inMove["quantityMilli"] != float64(10000) {
		t.Fatalf("unexpected goods receipt: %v", inMove)
	}

	// Umlagerung: 3 Stk von Hauptlager -> Servicefahrzeug 1.
	st, trMove := e.do("POST", "/v1/inventory/movements", userA, tenantA, fmt.Sprintf(`{
		"articleId": %q,
		"warehouseId": %q,
		"targetWarehouseId": %q,
		"kind": "transfer",
		"quantityMilli": 3000,
		"reference": "UML-01"
	}`, artID, mainID, vanID))
	e.expect(http.StatusCreated, st, trMove)

	// Warenausgang: 2 Stk aus Servicefahrzeug 1.
	st, outMove := e.do("POST", "/v1/inventory/movements", userA, tenantA, fmt.Sprintf(`{
		"articleId": %q,
		"warehouseId": %q,
		"kind": "out",
		"quantityMilli": 2000,
		"reference": "PR-001",
		"note": "Beim Kunden verbaut"
	}`, artID, vanID))
	e.expect(http.StatusCreated, st, outMove)

	// Warenausgang über Bestand (5 Stk aus Fahrzeug, wo nur 1 Stk liegt) -> 422.
	st, overOut := e.do("POST", "/v1/inventory/movements", userA, tenantA, fmt.Sprintf(`{
		"articleId": %q,
		"warehouseId": %q,
		"kind": "out",
		"quantityMilli": 5000
	}`, artID, vanID))
	e.expect(http.StatusUnprocessableEntity, st, overOut)

	// Bestand prüfen: Hauptlager 7 Stk, Fahrzeug 1 Stk -> Gesamt 8 Stk (8000 milli).
	st, stockRes := e.do("GET", "/v1/inventory/stock?articleId="+artID, userA, tenantA, "")
	e.expect(http.StatusOK, st, stockRes)
	stockItems := stockRes["items"].([]any)
	if len(stockItems) != 2 {
		t.Fatalf("want 2 warehouse stock entries, got %v", stockItems)
	}

	st, matchingStock := e.do("GET", "/v1/inventory/stock?articleId="+artID+"&search=halle+a", userA, tenantA, "")
	e.expect(http.StatusOK, st, matchingStock)
	if found := matchingStock["items"].([]any); len(found) != 1 || found[0].(map[string]any)["warehouseId"] != mainID {
		t.Fatalf("expected only the stock matching the location: %v", found)
	}
	st, matchingMovement := e.do("GET", "/v1/inventory/movements?search=lieferung+distributor&limit=1", userA, tenantA, "")
	e.expect(http.StatusOK, st, matchingMovement)
	if found := matchingMovement["items"].([]any); len(found) != 1 || found[0].(map[string]any)["id"] != inMove["id"] {
		t.Fatalf("expected search before the movement limit: %v", found)
	}

	st, arts := e.do("GET", "/v1/articles?search=HW-100", userA, tenantA, "")
	e.expect(http.StatusOK, st, arts)
	artRow := arts["items"].([]any)[0].(map[string]any)
	if artRow["totalStockMilli"] != float64(8000) {
		t.Fatalf("want totalStockMilli=8000, got %v", artRow["totalStockMilli"])
	}

	// Lager mit Bestand/Bewegungen kann nicht gelöscht werden (409 in_use).
	st, delErr := e.do("DELETE", "/v1/warehouses/"+mainID, userA, tenantA, "")
	e.expect(http.StatusConflict, st, delErr)

	// Mandantentrennung (RLS): anderer Mandant sieht keine Lager oder Bewegungen.
	st, otherWhs := e.do("GET", "/v1/warehouses", userB, tenantB, "")
	e.expect(http.StatusOK, st, otherWhs)
	if len(otherWhs["items"].([]any)) != 0 {
		t.Fatalf("tenant B saw tenant A warehouses: %v", otherWhs)
	}
}
