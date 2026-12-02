package httpapi

import (
	"net/http"
	"testing"
)

func TestTransfersPrivateCashAndScore(t *testing.T) {
	e := setup(t)
	_, accounts := e.do("GET", "/v1/payment-accounts", userA, tenantA, "")
	var bank, cash string
	for _, raw := range accounts["items"].([]any) {
		acc := raw.(map[string]any)
		switch acc["accountType"] {
		case "bank":
			if bank == "" {
				bank = acc["id"].(string)
			}
		case "cash":
			cash = acc["id"].(string)
		}
	}
	if bank == "" || cash == "" {
		t.Fatalf("accounts: %v", accounts)
	}
	balance := func(id string) float64 {
		t.Helper()
		_, list := e.do("GET", "/v1/payment-accounts", userA, tenantA, "")
		for _, raw := range list["items"].([]any) {
			if acc := raw.(map[string]any); acc["id"] == id {
				return acc["balanceCents"].(float64)
			}
		}
		t.Fatalf("account %s missing", id)
		return 0
	}
	bankBefore, cashBefore := balance(bank), balance(cash)

	// Abhebung: Geschäftskonto → Kasse.
	st, body := e.do("POST", "/v1/bank-transactions/transfer", userA, tenantA, `{"fromAccountId":"`+bank+`","toAccountId":"`+cash+`","amountCents":20000,"purpose":"Bargeldabhebung"}`)
	if st != http.StatusCreated || len(body["items"].([]any)) != 2 {
		t.Fatalf("transfer: %d %v", st, body)
	}
	for _, raw := range body["items"].([]any) {
		leg := raw.(map[string]any)
		if leg["kind"] != "transfer" || leg["matched"] != true || leg["transferAccountName"] == "" {
			t.Fatalf("leg: %v", leg)
		}
	}
	if balance(bank) != bankBefore-20000 || balance(cash) != cashBefore+20000 {
		t.Fatalf("balances: bank %v→%v cash %v→%v", bankBefore, balance(bank), cashBefore, balance(cash))
	}
	if st, _ := e.do("POST", "/v1/bank-transactions/transfer", userA, tenantA, `{"fromAccountId":"`+bank+`","toAccountId":"`+bank+`","amountCents":100}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("same account: %d", st)
	}

	// Privatentnahme und Privateinlage ohne Beleg, Vorzeichen werden geprüft.
	if st, _ := e.do("POST", "/v1/bank-transactions", userA, tenantA, `{"paymentAccountId":"`+bank+`","counterparty":"Privat","amountCents":5000,"kind":"private_withdrawal"}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("withdrawal sign: %d", st)
	}
	st, withdrawal := e.do("POST", "/v1/bank-transactions", userA, tenantA, `{"paymentAccountId":"`+bank+`","counterparty":"Privat","amountCents":-5000,"kind":"private_withdrawal"}`)
	if st != http.StatusCreated || withdrawal["matched"] != true {
		t.Fatalf("withdrawal: %d %v", st, withdrawal)
	}
	if st, body := e.do("POST", "/v1/bank-transactions/"+withdrawal["id"].(string)+"/match", userA, tenantA, `{"expenseId":"00000000-0000-7000-8000-000000000099"}`); st != http.StatusUnprocessableEntity {
		t.Fatalf("match private: %d %v", st, body)
	}
	st, _ = e.do("POST", "/v1/bank-transactions", userA, tenantA, `{"paymentAccountId":"`+bank+`","counterparty":"Privat","amountCents":3000,"kind":"private_deposit"}`)
	if st != http.StatusCreated {
		t.Fatalf("deposit: %d", st)
	}
	// Nichts davon taucht als „ohne Beleg“ auf.
	_, open := e.do("GET", "/v1/bank-transactions?unmatched=1", userA, tenantA, "")
	if n := len(open["items"].([]any)); n != 0 {
		t.Fatalf("unmatched: %d %v", n, open)
	}

	// Löschen einer Umbuchung entfernt beide Teile.
	_, all := e.do("GET", "/v1/bank-transactions", userA, tenantA, "")
	var leg string
	for _, raw := range all["items"].([]any) {
		if tx := raw.(map[string]any); tx["kind"] == "transfer" {
			leg = tx["id"].(string)
		}
	}
	if st, _ := e.do("DELETE", "/v1/bank-transactions/"+leg, userA, tenantA, ""); st != http.StatusOK && st != http.StatusNoContent {
		t.Fatalf("delete: %d", st)
	}
	if balance(cash) != cashBefore {
		t.Fatal("transfer leg left behind")
	}

	// Ausgabe aus privatem Bargeld: bezahlt, ohne betriebliches Konto.
	st, exp := e.do("POST", "/v1/expenses", userA, tenantA, `{"voucherType":"expense","title":"Briefmarken","vendor":"Deutsche Post","category":"Porto",
		"expenseDate":"2026-11-27","status":"open","paidPrivately":true,"paymentAccountId":"`+cash+`",
		"items":[{"description":"Briefmarken","netCents":95,"taxRate":0}]}`)
	if st != http.StatusCreated || exp["paidPrivately"] != true || exp["paymentAccountId"] != nil || exp["status"] != "paid" {
		t.Fatalf("private expense: %d %v", st, exp)
	}
}
