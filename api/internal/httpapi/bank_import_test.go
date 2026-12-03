package httpapi

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// camt.053.001.08 mit Sammelbuchung, Vormerkposten und Lastschrift, so wie Banken ihn ausgeben.
const camtStatement = `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.08">
 <BkToCstmrStmt>
  <Stmt>
   <Acct><Id><IBAN>DE02120300000000202051</IBAN></Id></Acct>
   <Ntry>
    <Amt Ccy="EUR">803.25</Amt><CdtDbtInd>CRDT</CdtDbtInd><Sts><Cd>BOOK</Cd></Sts>
    <BookgDt><Dt>2026-11-20</Dt></BookgDt><AcctSvcrRef>REF-1</AcctSvcrRef>
    <NtryDtls><TxDtls>
     <RltdPties><Dbtr><Pty><Nm>HMA Bau GmbH</Nm></Pty></Dbtr></RltdPties>
     <RmtInf><Ustrd>Rechnung NUMMER danke</Ustrd></RmtInf>
    </TxDtls></NtryDtls>
   </Ntry>
   <Ntry>
    <Amt Ccy="EUR">150.00</Amt><CdtDbtInd>CRDT</CdtDbtInd><Sts><Cd>BOOK</Cd></Sts>
    <BookgDt><Dt>2026-11-21</Dt></BookgDt><AcctSvcrRef>REF-2</AcctSvcrRef>
    <NtryDtls>
     <TxDtls><Amt Ccy="EUR">100.00</Amt><RltdPties><Dbtr><Nm>Fremd AG</Nm></Dbtr></RltdPties><RmtInf><Ustrd>Spende</Ustrd></RmtInf></TxDtls>
     <TxDtls><Amt Ccy="EUR">50.00</Amt><RltdPties><Dbtr><Nm>Noch Jemand</Nm></Dbtr></RltdPties><RmtInf><Ustrd>Sonstiges</Ustrd></RmtInf></TxDtls>
    </NtryDtls>
   </Ntry>
   <Ntry>
    <Amt Ccy="EUR">9.99</Amt><CdtDbtInd>DBIT</CdtDbtInd><Sts><Cd>PDNG</Cd></Sts>
    <BookgDt><Dt>2026-11-22</Dt></BookgDt>
   </Ntry>
   <Ntry>
    <Amt Ccy="EUR">49.90</Amt><CdtDbtInd>DBIT</CdtDbtInd><Sts>BOOK</Sts>
    <BookgDt><Dt>2026-11-22</Dt></BookgDt><AcctSvcrRef>REF-3</AcctSvcrRef>
    <NtryDtls><TxDtls>
     <RltdPties><Cdtr><Nm>Telekom Deutschland</Nm></Cdtr></RltdPties>
     <RmtInf><Ustrd>Mobilfunk November</Ustrd></RmtInf>
    </TxDtls></NtryDtls>
   </Ntry>
  </Stmt>
 </BkToCstmrStmt>
</Document>`

func TestBankStatementImportAndAutoMatch(t *testing.T) {
	e := setupSales(t)
	st, accList := e.do("GET", "/v1/payment-accounts", userA, tenantA, "")
	e.expect(http.StatusOK, st, accList)
	accID := accList["items"].([]any)[0].(map[string]any)["id"].(string)

	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"HMA Bau GmbH","email":"bau@hma.test","street":"Bauweg 5","postalCode":"80331","city":"München","country":"DE"}`)
	e.expect(http.StatusCreated, st, cust)
	st, inv := e.do("POST", "/v1/invoices", userA, tenantA, `{"customerId":"`+cust["id"].(string)+`","type":"invoice","title":"Website","date":"2026-11-10","dueDate":"2026-11-24",
		"items":[{"name":"Website","unit":"Stk","quantityMilli":1000,"priceCents":67500,"taxRate":1900}]}`)
	e.expect(http.StatusCreated, st, inv)
	number := inv["number"].(string)
	st, exp := e.do("POST", "/v1/expenses", userA, tenantA, `{"voucherType":"expense","title":"Mobilfunk","vendor":"Telekom Deutschland GmbH","category":"Telefon","expenseDate":"2026-11-15",
		"items":[{"category":"Telefon","accountCode":"6805","description":"Mobilfunk","netCents":4193,"taxRate":1900}],"status":"open"}`)
	e.expect(http.StatusCreated, st, exp)

	upload := func(data, filename string, content []byte) (int, map[string]any) {
		w := e.raw("POST", "/v1/bank-transactions/import?data="+url.QueryEscape(data), userA, tenantA, "", filename, content)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	camt := []byte(strings.Replace(camtStatement, "NUMMER", number, 1))

	// Ohne Kontoauswahl: Die IBAN aus der Datei ist neu, also legt der Import ein Bankkonto an.
	st, res := upload(`{}`, "auszug.xml", camt)
	e.expect(http.StatusOK, st, res)
	// Rechnung, zwei Einzelbeträge der Sammelbuchung und Lastschrift; der Vormerkposten fehlt.
	if res["format"] != "camt" || res["imported"] != float64(4) || res["skipped"] != float64(1) || res["matched"] != float64(2) {
		t.Fatalf("import: %v", res)
	}
	accounts := res["accounts"].([]any)
	created := accounts[0].(map[string]any)
	if len(accounts) != 1 || created["created"] != true || created["iban"] != "DE02120300000000202051" || created["imported"] != float64(4) {
		t.Fatalf("accounts: %v", accounts)
	}
	st, got := e.do("GET", "/v1/invoices/"+inv["id"].(string), userA, tenantA, "")
	e.expect(http.StatusOK, st, got)
	if got["status"] != "paid" {
		t.Fatalf("invoice not paid after import: %v", got["status"])
	}

	// Derselbe Auszug noch einmal, diesmal mit anderem gewähltem Konto: Die IBAN entscheidet,
	// alles sind Duplikate auf dem schon angelegten Konto.
	st, res = upload(`{"paymentAccountId":"`+accID+`"}`, "auszug.xml", camt)
	e.expect(http.StatusOK, st, res)
	if res["imported"] != float64(0) || res["duplicates"] != float64(4) || res["accounts"].([]any)[0].(map[string]any)["created"] != false {
		t.Fatalf("reimport: %v", res)
	}

	// Derselbe Zeitraum als CSV (andere Referenzen, anderer Text): nichts doppelt, nichts
	// überschrieben, die bezahlte Rechnung bleibt zugeordnet.
	sameAsCSV := "Auftragskonto;Buchungstag;Verwendungszweck;Beguenstigter/Zahlungspflichtiger;Betrag\n" +
		"DE02120300000000202051;20.11.2026;RE anderer Text;HMA Bau;803,25\n" +
		"DE02120300000000202051;21.11.2026;Spende;Fremd AG;100,00\n" +
		"DE02120300000000202051;21.11.2026;Sonstiges;Noch Jemand;50,00\n" +
		"DE02120300000000202051;22.11.2026;Mobilfunk;Telekom;-49,90\n"
	st, res = upload(`{}`, "gleich.csv", []byte(sameAsCSV))
	e.expect(http.StatusOK, st, res)
	if res["imported"] != float64(0) || res["duplicates"] != float64(4) {
		t.Fatalf("same statement as csv: %v", res)
	}
	st, got = e.do("GET", "/v1/invoices/"+inv["id"].(string), userA, tenantA, "")
	e.expect(http.StatusOK, st, got)
	if got["status"] != "paid" || got["paidCents"] != float64(80325) {
		t.Fatalf("invoice changed by reimport: %v %v", got["status"], got["paidCents"])
	}
	camtAccount := created["id"].(string)
	count := func(account string) int {
		st, list := e.do("GET", "/v1/bank-transactions?limit=200&accountId="+account, userA, tenantA, "")
		e.expect(http.StatusOK, st, list)
		return len(list["items"].([]any))
	}
	if n := count(camtAccount); n != 4 {
		t.Fatalf("transactions on account after reimports: %d", n)
	}

	// Von Hand erfasste Buchung und zwei echte gleiche Umsätze am selben Tag.
	st, manual := e.do("POST", "/v1/bank-transactions", userA, tenantA, `{"paymentAccountId":"`+camtAccount+`","bookingDate":"2026-11-25","counterparty":"Bäcker","purpose":"bar","amountCents":-450}`)
	e.expect(http.StatusCreated, st, manual)
	twice := "Auftragskonto;Buchungstag;Verwendungszweck;Beguenstigter/Zahlungspflichtiger;Betrag\n" +
		"DE02120300000000202051;25.11.2026;Kaffee;Bäckerei Müller;-4,50\n" +
		"DE02120300000000202051;25.11.2026;Kaffee;Bäckerei Müller;-4,50\n"
	st, res = upload(`{}`, "zweimal.csv", []byte(twice))
	e.expect(http.StatusOK, st, res)
	if res["imported"] != float64(1) || res["duplicates"] != float64(1) {
		t.Fatalf("manual entry plus two identical rows: %v", res)
	}
	st, res = upload(`{}`, "zweimal.csv", []byte(twice))
	e.expect(http.StatusOK, st, res)
	if res["imported"] != float64(0) || count(camtAccount) != 6 {
		t.Fatalf("second import of identical rows: %v, %d", res, count(camtAccount))
	}

	// Sparkasse-CSV (Windows-1252, Auftragskonto je Zeile), mit vorgemerktem Umsatz.
	sparkasse := "\"Auftragskonto\";\"Buchungstag\";\"Valutadatum\";\"Buchungstext\";\"Verwendungszweck\";\"Beguenstigter/Zahlungspflichtiger\";\"Kontonummer/IBAN\";\"Betrag\";\"Waehrung\";\"Info\"\r\n" +
		"\"DE89370400440532013000\";\"24.11.26\";\"24.11.26\";\"GUTSCHRIFT\";\"Miete November\";\"M\xfcller GmbH\";\"DE111\";\"1.250,00\";\"EUR\";\"Umsatz gebucht\"\r\n" +
		"\"DE89370400440532013000\";\"25.11.26\";\"25.11.26\";\"LASTSCHRIFT\";\"Strom\";\"Stadtwerke\";\"DE222\";\"-80,50\";\"EUR\";\"Umsatz gebucht\"\r\n" +
		"\"DE89370400440532013000\";\"26.11.26\";\"26.11.26\";\"LASTSCHRIFT\";\"Offen\";\"Irgendwer\";\"DE333\";\"-5,00\";\"EUR\";\"Umsatz vorgemerkt\"\r\n"
	st, res = upload(`{}`, "umsaetze.csv", []byte(sparkasse))
	e.expect(http.StatusOK, st, res)
	if res["format"] != "csv" || res["imported"] != float64(2) || res["skipped"] != float64(1) || res["accounts"].([]any)[0].(map[string]any)["created"] != true {
		t.Fatalf("sparkasse csv: %v", res)
	}
	st, list := e.do("GET", "/v1/bank-transactions?limit=200", userA, tenantA, "")
	e.expect(http.StatusOK, st, list)
	found := false
	for _, it := range list["items"].([]any) {
		it := it.(map[string]any)
		if it["counterparty"] == "Müller GmbH" && it["amountCents"] == float64(125000) && it["bookingDate"] == "2026-11-24" {
			found = true
		}
	}
	if !found {
		t.Fatalf("sparkasse row missing: %v", list["items"])
	}
	if st, res = upload(`{}`, "umsaetze.csv", []byte(sparkasse)); res["duplicates"] != float64(2) || res["imported"] != float64(0) {
		t.Fatalf("csv reimport: %d %v", st, res)
	}

	// DKB-CSV: IBAN in den Vorzeilen, Zahlungspflichtige*r und Zahlungsempfänger*in getrennt.
	dkb := "\"Konto\";\"Girokonto DE89 3704 0044 0532 0130 00\"\n\"\"\n" +
		"\"Buchungsdatum\";\"Wertstellung\";\"Status\";\"Zahlungspflichtige*r\";\"Zahlungsempfänger*in\";\"Verwendungszweck\";\"Umsatztyp\";\"IBAN\";\"Betrag (€)\"\n" +
		"\"27.11.26\";\"27.11.26\";\"Gebucht\";\"Ich\";\"Hetzner Online GmbH\";\"Server\";\"Ausgang\";\"DE444\";\"-11,90 €\"\n"
	st, res = upload(`{}`, "dkb.csv", []byte(dkb))
	e.expect(http.StatusOK, st, res)
	if res["imported"] != float64(1) || res["accounts"].([]any)[0].(map[string]any)["created"] != false {
		t.Fatalf("dkb csv must reuse account by iban: %v", res)
	}

	// Finom: Datum mit Uhrzeit, Punkt als Dezimalzeichen, Komma als Trenner, keine IBAN.
	finom := "Buchungsdatum,Auftraggeber/Empfänger,Verwendungszweck,Betrag\n" +
		"01.12.2026 20:53:32,Kunde AG,Rechnung 4711,28.80\n" +
		"30.11.2026 09:10:00,Hosting GmbH,Server,\"-1,234.50\"\n" +
		"kaputt,X,Y,1.00\n"
	st, res = upload(`{"paymentAccountId":"`+accID+`"}`, "finom.csv", []byte(finom))
	e.expect(http.StatusOK, st, res)
	if res["imported"] != float64(2) || res["invalid"] != float64(1) || res["skipped"] != float64(0) {
		t.Fatalf("finom csv: %v", res)
	}
	st, list = e.do("GET", "/v1/bank-transactions?limit=200", userA, tenantA, "")
	e.expect(http.StatusOK, st, list)
	found = false
	for _, it := range list["items"].([]any) {
		if it := it.(map[string]any); it["counterparty"] == "Hosting GmbH" && it["amountCents"] == float64(-123450) && it["bookingDate"] == "2026-11-30" {
			found = true
		}
	}
	if !found {
		t.Fatal("finom row with thousands separator missing")
	}
	if st, res = upload(`{"paymentAccountId":"`+accID+`"}`, "kaputt.csv", []byte("Datum;Betrag\nirgendwann;viel\n")); st != http.StatusUnprocessableEntity {
		t.Fatalf("unreadable file must fail: %d %v", st, res)
	}

	// Finom-Wallet-Umbuchungen ohne IBANs: Umbuchung ja, aber nicht verbunden.
	wallets := "Buchungsdatum,Auftraggeber/Empfänger,Verwendungszweck,Betrag\n" +
		"02.12.2026 20:53:31,Von einer anderen Wallet übertragen,25% on each income,4.50\n" +
		"02.12.2026 20:53:30,Auf eine andere Wallet übertragen,25% on each income,-4.50\n"
	st, res = upload(`{"paymentAccountId":"`+accID+`"}`, "wallets.csv", []byte(wallets))
	e.expect(http.StatusOK, st, res)
	if res["imported"] != float64(2) || res["transfers"] != float64(2) || res["matched"] != float64(0) {
		t.Fatalf("wallet transfers: %v", res)
	}
	transferIDs := func(date string) map[float64]any {
		st, list := e.do("GET", "/v1/bank-transactions?limit=200", userA, tenantA, "")
		e.expect(http.StatusOK, st, list)
		ids := map[float64]any{}
		for _, it := range list["items"].([]any) {
			it := it.(map[string]any)
			if it["bookingDate"] != date {
				continue
			}
			if it["kind"] == "transfer" {
				ids[it["amountCents"].(float64)] = it["transferId"]
			}
		}
		return ids
	}
	if ids := transferIDs("2026-12-02"); ids[450] == nil || ids[450] == ids[-450] {
		t.Fatalf("without ibans no pairing: %v", ids)
	}
	// Reihenfolge am Tag nach Uhrzeit: 20:53:31 vor 20:53:30, obwohl die Datei neueste zuerst listet.
	st, list = e.do("GET", "/v1/bank-transactions?limit=200&accountId="+accID, userA, tenantA, "")
	e.expect(http.StatusOK, st, list)
	var day []map[string]any
	for _, it := range list["items"].([]any) {
		if it := it.(map[string]any); it["bookingDate"] == "2026-12-02" {
			day = append(day, it)
		}
	}
	if len(day) != 2 || day[0]["amountCents"] != float64(450) || day[0]["bookedAt"] != "2026-12-02T20:53:31+01:00" {
		t.Fatalf("order within day: %v", day)
	}

	// Mit IBANs: Abgang von Konto A an IBAN B und Zugang auf B von IBAN A am selben Tag werden
	// eine Umbuchung; die eigene Gegen-IBAN macht sie auch ohne Text zur Umbuchung.
	const ibanA, ibanB = "DE89370400440532013000", "DE02120300000000202051"
	pair := "Auftragskonto;Buchungstag;Verwendungszweck;Beguenstigter/Zahlungspflichtiger;Kontonummer/IBAN;Betrag\n" +
		ibanA + ";03.12.2026;Übertrag;Ich;" + ibanB + ";-500,00\n" +
		ibanB + ";03.12.2026;Übertrag;Ich;" + ibanA + ";500,00\n" +
		ibanA + ";03.12.2026;Übertrag;Ich;DE75512108001245126199;-300,00\n"
	st, res = upload(`{}`, "paar.csv", []byte(pair))
	e.expect(http.StatusOK, st, res)
	if res["imported"] != float64(3) || res["transfers"] != float64(2) {
		t.Fatalf("iban pair: %v", res)
	}
	if ids := transferIDs("2026-12-03"); ids[-50000] == nil || ids[-50000] != ids[50000] || ids[-30000] != nil {
		t.Fatalf("matching ibans must pair: %v", ids)
	}

	// Als privat markieren: Vorzeichen muss passen, zugeordnete Buchungen erst lösen, einzelne
	// Umbuchungen lassen sich umstellen, verbundene nicht.
	kindOf := func(date string, amount float64) map[string]any {
		st, list := e.do("GET", "/v1/bank-transactions?limit=200", userA, tenantA, "")
		e.expect(http.StatusOK, st, list)
		for _, it := range list["items"].([]any) {
			if it := it.(map[string]any); it["bookingDate"] == date && it["amountCents"] == amount {
				return it
			}
		}
		t.Fatalf("no transaction %s %v", date, amount)
		return nil
	}
	single := kindOf("2026-12-02", -450)
	setKind := func(id, kind string) (int, map[string]any) {
		return e.do("PUT", "/v1/bank-transactions/"+id+"/kind", userA, tenantA, `{"kind":"`+kind+`"}`)
	}
	if st, _ := setKind(single["id"].(string), "private_deposit"); st != http.StatusUnprocessableEntity {
		t.Fatalf("deposit on outgoing: %d", st)
	}
	st, changed := setKind(single["id"].(string), "private_withdrawal")
	e.expect(http.StatusOK, st, changed)
	if changed["kind"] != "private_withdrawal" || changed["transferId"] != nil {
		t.Fatalf("private withdrawal: %v", changed)
	}
	st, changed = setKind(single["id"].(string), "regular")
	e.expect(http.StatusOK, st, changed)
	if changed["kind"] != "regular" || changed["matched"] != false {
		t.Fatalf("back to regular: %v", changed)
	}
	if st, _ := setKind(kindOf("2026-12-03", -50000)["id"].(string), "private_withdrawal"); st != http.StatusUnprocessableEntity {
		t.Fatalf("paired transfer must stay: %d", st)
	}
	if st, _ := setKind(kindOf("2026-11-20", 80325)["id"].(string), "private_deposit"); st != http.StatusUnprocessableEntity {
		t.Fatalf("matched transaction must be unmatched first: %d", st)
	}

	// CSV ohne IBAN: braucht ein gewähltes Konto.
	plain := "Datum;Empfänger;Verwendungszweck;Betrag\n28.11.2026;Bäcker;Brötchen;-4,20\n"
	if st, _ = upload(`{}`, "plain.csv", []byte(plain)); st != http.StatusUnprocessableEntity {
		t.Fatalf("csv without iban needs account: %d", st)
	}
	st, res = upload(`{"paymentAccountId":"`+accID+`"}`, "plain.csv", []byte(plain))
	e.expect(http.StatusOK, st, res)
	if res["imported"] != float64(1) || res["accounts"].([]any)[0].(map[string]any)["id"] != accID {
		t.Fatalf("plain csv: %v", res)
	}
}
