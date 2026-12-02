package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestM5B2CTwoStepWithdrawalAndPDFReceipt(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv

	portalFor := func(want int, method, path, user, customerID, body string) map[string]any {
		t.Helper()
		r := e.raw(method, "/v1/portal"+path, user, tenantA, customerID, "", []byte(body))
		var out map[string]any
		_ = json.Unmarshal(r.Body.Bytes(), &out)
		e.expect(want, r.Code, out)
		return out
	}

	// 1. B2B-Auftrag darf NICHT widerrufen werden (nur B2C / Privatkunden).
	qB2B := e.quote(10000, "")
	e.as(200, "muster", qB2B, "accept", choice)
	st, orderList := e.portal("GET", "/orders", "muster", "")
	e.expect(200, st, orderList)
	b2bOrder := orderList["items"].([]any)[0].(map[string]any)
	if b2bOrder["withdrawable"] != false {
		t.Fatalf("B2B order must not be withdrawable: %v", b2bOrder)
	}
	st, res := e.portal("POST", "/orders/"+b2bOrder["id"].(string)+"/withdrawal", "muster", `{"reason":"Test"}`)
	e.expect(409, st, res)
	if res["code"] != "withdrawal_not_applicable" {
		t.Fatalf("expected withdrawal_not_applicable for B2B, got %v", res)
	}

	// 2. Privatkunde (B2C) anlegen, einladen und Angebot annehmen.
	person := p.as(201, "POST", "/customers", `{"kind":"person","firstName":"Clara","lastName":"Privat","email":"clara@example.de"}`)
	personID := person["id"].(string)
	contacts := p.as(200, "GET", "/customers/"+personID+"/contacts", "")["items"].([]any)
	contactID := contacts[0].(map[string]any)["id"].(string)
	inv := p.as(201, "POST", "/customers/"+personID+"/contacts/"+contactID+"/invitation", "")
	status, accepted := p.do("POST", "/v1/invitations/accept", "clara", tenantA, fmt.Sprintf(`{"token":%q}`, inv["token"]))
	p.expect(200, status, accepted)

	qObj := p.as(201, "POST", "/quotes", quoteBody(personID, 15000, ""))
	qB2C := qObj["id"].(string)
	e.post(200, qB2C, "send")
	portalFor(200, "POST", "/quotes/"+qB2C+"/accept", "clara", personID, choice)

	personOrders := portalFor(200, "GET", "/orders", "clara", personID, "")
	order := personOrders["items"].([]any)[0].(map[string]any)
	orderID := order["id"].(string)
	if order["withdrawable"] != true || order["customerKind"] != "person" {
		t.Fatalf("B2C order must be withdrawable: %v", order)
	}

	// 3. Stufe 2 ohne Stufe 1 wird abgewiesen.
	out := portalFor(409, "POST", "/orders/"+orderID+"/withdrawal/confirm", "clara", personID,
		`{"withdrawalId":"00000000-0000-7000-8000-000000000099"}`)
	if out["code"] != "withdrawal_step_required" {
		t.Fatalf("expected withdrawal_step_required, got %v", out)
	}

	// 4. Zweistufiger elektronischer Widerruf (§ 356a BGB).
	step1 := portalFor(201, "POST", "/orders/"+orderID+"/withdrawal", "clara", personID, `{"reason":"Umentschieden"}`)
	if step1["status"] != "pending" || step1["customerName"] != "Clara Privat" {
		t.Fatalf("unexpected withdrawal step 1: %v", step1)
	}

	// Fremder Kunde darf Schritt 2 nicht auslösen.
	st, _ = e.portal("POST", "/orders/"+orderID+"/withdrawal/confirm", "muster",
		fmt.Sprintf(`{"withdrawalId":%q}`, step1["withdrawalId"]))
	if st != http.StatusConflict && st != http.StatusNotFound {
		t.Fatalf("other customer must not confirm withdrawal, got %d", st)
	}

	receipt := portalFor(200, "POST", "/orders/"+orderID+"/withdrawal/confirm", "clara", personID,
		fmt.Sprintf(`{"withdrawalId":%q}`, step1["withdrawalId"]))
	receiptCode, _ := receipt["receiptCode"].(string)
	if receipt["status"] != "confirmed" || !strings.HasPrefix(receiptCode, "WD-") || receipt["receiptHash"] == "" {
		t.Fatalf("unexpected withdrawal receipt: %v", receipt)
	}

	// Erneuter Widerruf wird abgewiesen.
	out = portalFor(409, "POST", "/orders/"+orderID+"/withdrawal", "clara", personID, `{}`)
	if out["code"] != "already_withdrawn" {
		t.Fatalf("expected already_withdrawn, got %v", out)
	}

	// Eingangsbestätigung als PDF im Portal und in der Verwaltung abrufbar, Mandant B bekommt 404.
	rPortal := e.raw("GET", "/v1/portal/orders/"+orderID+"/withdrawal/receipt", "clara", tenantA, personID, "", nil)
	if rPortal.Code != http.StatusOK || !bytes.HasPrefix(rPortal.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("portal withdrawal receipt PDF failed: %d", rPortal.Code)
	}
	rStaff := e.raw("GET", "/v1/orders/"+orderID+"/withdrawal/receipt", userA, tenantA, "", "", nil)
	if rStaff.Code != http.StatusOK || !bytes.HasPrefix(rStaff.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("staff withdrawal receipt PDF failed: %d", rStaff.Code)
	}
	if rOther := e.raw("GET", "/v1/orders/"+orderID+"/withdrawal/receipt", userB, tenantB, "", "", nil); rOther.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant withdrawal receipt must be 404, got %d", rOther.Code)
	}

	// 5. Abgelaufene 14-Tage-Frist wird serverseitig abgewiesen.
	qOldObj := p.as(201, "POST", "/quotes", quoteBody(personID, 8000, ""))
	qOld := qOldObj["id"].(string)
	e.post(200, qOld, "send")
	portalFor(200, "POST", "/quotes/"+qOld+"/accept", "clara", personID, choice)
	personOrders = portalFor(200, "GET", "/orders", "clara", personID, "")
	oldOrderID := personOrders["items"].([]any)[0].(map[string]any)["id"].(string)
	if _, err := e.owner.Exec(context.Background(), `UPDATE orders SET accepted_at = now() - interval '15 days' WHERE id = $1`, oldOrderID); err != nil {
		t.Fatal(err)
	}
	out = portalFor(409, "POST", "/orders/"+oldOrderID+"/withdrawal", "clara", personID, `{}`)
	if out["code"] != "withdrawal_expired" {
		t.Fatalf("expected withdrawal_expired, got %v", out)
	}
}

func TestM4DelegationsMultiStepApprovalsAndBudgets(t *testing.T) {
	e := setupSales(t)
	p := e.portalEnv

	// Dritten Kontakt (Lisa, Buchhaltung, ohne Freigaberecht) und vierten Kontakt (Karl, Freigeber) einladen.
	inviteContact := func(first, last, email, role string, approver bool, sub string) string {
		c := p.as(201, "POST", "/customers/"+p.customer+"/contacts", fmt.Sprintf(
			`{"firstName":%q,"lastName":%q,"email":%q,"role":%q,"approver":%t}`, first, last, email, role, approver))
		cid := c["id"].(string)
		inv := p.as(201, "POST", "/customers/"+p.customer+"/contacts/"+cid+"/invitation", "")
		st, body := p.do("POST", "/v1/invitations/accept", sub, tenantA, fmt.Sprintf(`{"token":%q}`, inv["token"]))
		p.expect(200, st, body)
		return cid
	}
	lisaID := inviteContact("Lisa", "Vertretung", "lisa@example.de", "accounting", false, "lisa")
	inviteContact("Karl", "Zweitfreigeber", "karl@example.de", "employee", true, "karl")

	// 1. Regel mit 2-stufiger Freigabe (Stufe 1: 250 €, Stufe 2: 1.000 €) und Monatsbudget 800 € konfigurieren.
	e.rule(`{"enabled":true,"thresholdCents":25000,"secondThresholdCents":100000,"basis":"net","windowDays":0,"allowSelf":false,"budgetCents":80000,"budgetPeriod":"monthly"}`)

	// 2. Zweistufige Freigabe bei 1.200 € netto + Vertretung mit Zeitraum testen.
	qHigh := e.quote(120000, "")
	st, offer := e.portal("GET", "/quotes/"+qHigh, "otto", "")
	e.expect(200, st, offer)
	if offer["required"] != true || offer["requiredSteps"] != float64(2) || offer["canAccept"] != false {
		t.Fatalf("expected 2-step approval for 1200 EUR quote: %v", offer)
	}
	e.as(200, "otto", qHigh, "approval", choice)

	// Lisa ohne Vertretung darf NICHT freigeben.
	e.as(403, "lisa", qHigh, "decision", approve)

	// Zukünftige Vertretung (morgen..übermorgen) berechtigt heute noch NICHT.
	tomorrow := time.Now().AddDate(0, 0, 1).Format(time.DateOnly)
	afterTomorrow := time.Now().AddDate(0, 0, 2).Format(time.DateOnly)
	st, futureDel := e.portal("POST", "/approval-delegations", "muster", fmt.Sprintf(
		`{"approverId":%q,"delegateId":%q,"startsOn":%q,"endsOn":%q,"note":"Geplant"}`, e.muster, lisaID, tomorrow, afterTomorrow))
	e.expect(201, st, futureDel)
	e.as(403, "lisa", qHigh, "decision", approve)

	// Aktive Vertretung (heute..+3 Tage) berechtigt Lisa zur Freigabe!
	today := time.Now().Format(time.DateOnly)
	inThreeDays := time.Now().AddDate(0, 0, 3).Format(time.DateOnly)
	st, activeDel := e.portal("POST", "/approval-delegations", "muster", fmt.Sprintf(
		`{"approverId":%q,"delegateId":%q,"startsOn":%q,"endsOn":%q,"note":"Urlaub"}`, e.muster, lisaID, today, inThreeDays))
	e.expect(201, st, activeDel)
	if activeDel["active"] != true {
		t.Fatalf("expected active delegation: %v", activeDel)
	}

	// Stufe 1 durch Lisa (als aktive Vertretung): Angebot bleibt pending (completedSteps=1, canAccept=false).
	afterStep1 := e.as(200, "lisa", qHigh, "decision", `{"revision":1,"selection":[],"approve":true,"comment":"Stufe 1 OK"}`)
	if afterStep1["state"] != "pending" || afterStep1["completedSteps"] != float64(1) || afterStep1["canAccept"] != false {
		t.Fatalf("expected pending after step 1: %v", afterStep1)
	}
	// Lisa darf Stufe 2 nicht zusätzlich selbst freigeben (Vier-/Sechs-Augen-Prinzip).
	e.as(403, "lisa", qHigh, "decision", `{"revision":1,"selection":[],"approve":true,"comment":"Stufe 2 selbst"}`)
	// Otto darf vor Stufe 2 nicht annehmen.
	e.as(409, "otto", qHigh, "accept", choice)

	// Stufe 2 durch Karl (zweiter unabhängiger Freigeber) -> approved, completedSteps=2, canAccept=true.
	afterStep2 := e.as(200, "karl", qHigh, "decision", `{"revision":1,"selection":[],"approve":true,"comment":"Stufe 2 OK"}`)
	if afterStep2["state"] != "approved" || afterStep2["completedSteps"] != float64(2) {
		t.Fatalf("expected approved after step 2: %v", afterStep2)
	}
	// Vertretung widerrufen -> Lisa verliert Freigaberecht sofort wieder.
	st, revoked := e.portal("DELETE", "/approval-delegations/"+activeDel["id"].(string), "muster", "")
	e.expect(200, st, revoked)

	// 3. Budgetprüfung: Schwelle hochsetzen (5.000 €), Monatsbudget 200 € (20.000 Cent).
	e.rule(`{"enabled":true,"thresholdCents":500000,"basis":"net","windowDays":0,"allowSelf":false,"budgetCents":20000,"budgetPeriod":"monthly"}`)

	// Auftrag 1 über 150 € liegt unter Schwelle UND im Budget -> direkt annehmbar.
	qUnder := e.quote(15000, "")
	st, oUnder := e.portal("GET", "/quotes/"+qUnder, "otto", "")
	e.expect(200, st, oUnder)
	if oUnder["required"] != false || oUnder["budgetExceeded"] != false || oUnder["canAccept"] != true {
		t.Fatalf("quote within budget must not require approval: %v", oUnder)
	}
	e.as(200, "otto", qUnder, "accept", choice)

	// Auftrag 2 über 100 € liegt weit unter 5.000 €, sprengt aber das Monatsbudget (150 + 100 = 250 > 200 €)!
	qOverBudget := e.quote(10000, "")
	st, oOver := e.portal("GET", "/quotes/"+qOverBudget, "otto", "")
	e.expect(200, st, oOver)
	if oOver["required"] != true || oOver["budgetExceeded"] != true || oOver["budgetUsedCents"] != float64(15000) || oOver["canAccept"] != false {
		t.Fatalf("quote exceeding monthly budget must require approval: %v", oOver)
	}
	e.as(409, "otto", qOverBudget, "accept", choice)
	// Nach Widerruf der Vertretung darf Lisa auch hier nicht freigeben.
	e.as(200, "otto", qOverBudget, "approval", choice)
	e.as(403, "lisa", qOverBudget, "decision", approve)
	// Muster gibt frei -> Annahme gelingt.
	e.as(200, "muster", qOverBudget, "decision", approve)
	e.as(200, "otto", qOverBudget, "accept", choice)
}
