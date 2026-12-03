package billing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// MaxBankImport begrenzt die Größe einer Kontoauszugsdatei.
const MaxBankImport = 8 << 20

// BankImportInput ist ein Kontoauszug, wie ihn Banken im Online-Banking zum Download anbieten:
// CAMT.052, CAMT.053 oder CAMT.054 (ISO 20022) oder CSV.
type BankImportInput struct {
	// PaymentAccountID ist nur nötig, wenn die Datei keine IBAN enthält; sonst entscheidet die
	// IBAN, und fehlende Konten werden angelegt.
	PaymentAccountID uuid.UUID `json:"paymentAccountId"`
	Content          string    `json:"content"`
	// AutoMatch ordnet importierte Zahlungseingänge sicher erkennbaren Rechnungen zu (Standard: an).
	AutoMatch *bool `json:"autoMatch"`
}

type BankImportResult struct {
	Format     string `json:"format"` // camt, csv
	Imported   int    `json:"imported"`
	Duplicates int    `json:"duplicates"`
	// Skipped sind vorgemerkte Umsätze; Invalid Zeilen ohne lesbares Datum oder lesbaren Betrag;
	// Foreign Umsätze in anderer Währung als Euro; Zero Umsätze über 0 €.
	Skipped int `json:"skipped"`
	Invalid int `json:"invalid"`
	Foreign int `json:"foreign"`
	Zero    int `json:"zero"`
	// Transfers sind importierte Umbuchungen zwischen eigenen Unterkonten (ohne Beleg).
	Transfers int `json:"transfers"`
	Matched   int `json:"matched"`
	// Accounts sind die Konten, auf die gebucht wurde; Created markiert neu angelegte.
	Accounts []BankImportAccount `json:"accounts"`
}

type BankImportAccount struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	IBAN     string    `json:"iban"`
	Created  bool      `json:"created"`
	Imported int       `json:"imported"`
}

// bankInfo sind Angaben zur kontoführenden Bank aus der Datei, für neu angelegte Konten.
type bankInfo struct{ bic, name string }

// camtEntry ist eine gebuchte Umsatzzeile, unabhängig vom Dateiformat. iban ist das eigene
// Konto; leer, wenn die Datei es nicht nennt.
type camtEntry struct {
	// bookedAt ist der Buchungszeitpunkt, wenn die Datei eine Uhrzeit nennt.
	bookedAt *time.Time
	iban     string
	// counterIBAN ist das Konto der Gegenseite, soweit die Datei es nennt.
	counterIBAN string
	// transfer: Umbuchung zwischen eigenen Unterkonten (etwa Finom-Wallets), kein Ertrag oder Aufwand.
	transfer     bool
	ref          string
	date         string
	amountCents  int64
	counterparty string
	purpose      string
}

// Die Strukturen lesen nur die benötigten Felder; encoding/xml vergleicht ohne Namespace,
// deshalb passen sie auf alle Versionen (camt.053.001.02 bis .08).
type camtDoc struct {
	Statements []camtStatement `xml:"BkToCstmrStmt>Stmt"`
	Reports    []camtStatement `xml:"BkToCstmrAcctRpt>Rpt"`
	Notices    []camtStatement `xml:"BkToCstmrDbtCdtNtfctn>Ntfctn"`
}

type camtStatement struct {
	IBAN     string       `xml:"Acct>Id>IBAN"`
	BIC      string       `xml:"Acct>Svcr>FinInstnId>BIC"`
	BICFI    string       `xml:"Acct>Svcr>FinInstnId>BICFI"`
	BankName string       `xml:"Acct>Svcr>FinInstnId>Nm"`
	Entries  []camtEntryX `xml:"Ntry"`
}

type camtAmount struct {
	Value string `xml:",chardata"`
	Ccy   string `xml:"Ccy,attr"`
}

type camtParty struct {
	Name    string `xml:"Nm"`
	PtyName string `xml:"Pty>Nm"`
}

func (p camtParty) name() string {
	if strings.TrimSpace(p.Name) != "" {
		return p.Name
	}
	return p.PtyName
}

type camtTx struct {
	Amount       camtAmount `xml:"Amt"`
	TxAmount     camtAmount `xml:"AmtDtls>TxAmt>Amt"`
	CdtDbt       string     `xml:"CdtDbtInd"`
	EndToEnd     string     `xml:"Refs>EndToEndId"`
	AcctRef      string     `xml:"Refs>AcctSvcrRef"`
	Debtor       camtParty  `xml:"RltdPties>Dbtr"`
	Creditor     camtParty  `xml:"RltdPties>Cdtr"`
	DebtorIBAN   string     `xml:"RltdPties>DbtrAcct>Id>IBAN"`
	CreditorIBAN string     `xml:"RltdPties>CdtrAcct>Id>IBAN"`
	Ustrd        []string   `xml:"RmtInf>Ustrd"`
	StrdRef      []string   `xml:"RmtInf>Strd>CdtrRefInf>Ref"`
	AddtlInfo    string     `xml:"AddtlTxInf"`
}

// camtStatus ist bis camt.053.001.04 Text ("BOOK"), ab .08 ein Element mit <Cd>.
type camtStatus struct {
	Text string `xml:",chardata"`
	Cd   string `xml:"Cd"`
}

type camtEntryX struct {
	Amount    camtAmount `xml:"Amt"`
	CdtDbt    string     `xml:"CdtDbtInd"`
	Status    camtStatus `xml:"Sts"`
	BookDate  string     `xml:"BookgDt>Dt"`
	BookTime  string     `xml:"BookgDt>DtTm"`
	ValDate   string     `xml:"ValDt>Dt"`
	AcctRef   string     `xml:"AcctSvcrRef"`
	AddtlInfo string     `xml:"AddtlNtryInf"`
	Txs       []camtTx   `xml:"NtryDtls>TxDtls"`
}

func camtCents(a camtAmount) (int64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(a.Value), 64)
	if err != nil || v < 0 {
		return 0, false
	}
	if a.Ccy != "" && !strings.EqualFold(a.Ccy, "EUR") {
		return 0, false
	}
	return int64(math.Round(v * 100)), true
}

func camtDate(e camtEntryX) string {
	for _, d := range []string{e.BookDate, e.BookTime, e.ValDate} {
		if d = strings.TrimSpace(d); len(d) >= 10 {
			if _, err := time.Parse(time.DateOnly, d[:10]); err == nil {
				return d[:10]
			}
		}
	}
	return ""
}

// camtTime liest den Buchungszeitpunkt (BookgDt/DtTm), falls die Bank ihn liefert.
func camtTime(e camtEntryX) *time.Time {
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(e.BookTime)); err == nil {
		return &t
	}
	return nil
}

func squash(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// parseCAMT liest gebuchte Umsätze (Status BOOK) aus einer CAMT-Datei. Sammelbuchungen mit
// mehreren Einzelbeträgen werden in ihre Einzelumsätze aufgeteilt.
func parseCAMT(content []byte) (map[string]bankInfo, []camtEntry, skipCounts, error) {
	var doc camtDoc
	dec := xml.NewDecoder(bytes.NewReader(content))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	if err := dec.Decode(&doc); err != nil {
		return nil, nil, skipCounts{}, customers.ValidationError{"content": "Die Datei ist kein gültiger CAMT-Kontoauszug (XML)."}
	}
	statements := append(append(doc.Statements, doc.Reports...), doc.Notices...)
	if len(statements) == 0 {
		return nil, nil, skipCounts{}, customers.ValidationError{"content": "Die Datei enthält keinen CAMT-Kontoauszug (camt.052, camt.053 oder camt.054)."}
	}
	banks := map[string]bankInfo{}
	var out []camtEntry
	var skipped skipCounts
	for _, st := range statements {
		iban := normalizeIBAN(st.IBAN)
		if iban != "" {
			banks[iban] = bankInfo{bic: strings.TrimSpace(st.BIC + st.BICFI), name: squash(st.BankName)}
		}
		for _, e := range st.Entries {
			status := strings.ToUpper(strings.TrimSpace(e.Status.Cd))
			if status == "" {
				status = strings.ToUpper(strings.TrimSpace(e.Status.Text))
			}
			total, ok := camtCents(e.Amount)
			date := camtDate(e)
			if status != "" && status != "BOOK" {
				skipped.pending++
				continue
			}
			if e.Amount.Ccy != "" && !strings.EqualFold(e.Amount.Ccy, "EUR") {
				skipped.foreign++
				continue
			}
			if !ok || date == "" {
				skipped.invalid++
				continue
			}
			txs := e.Txs
			// Einzelbeträge nur nutzen, wenn alle angegeben sind und zur Summe passen.
			split := len(txs) > 1
			var sum int64
			for _, t := range txs {
				c, ok := camtCents(t.Amount)
				if !ok {
					c, ok = camtCents(t.TxAmount)
				}
				if !ok {
					split = false
					break
				}
				sum += c
			}
			if split && sum != total {
				split = false
			}
			for i, t := range txs {
				if !split && i > 0 {
					break
				}
				sign := e.CdtDbt
				if split && t.CdtDbt != "" {
					sign = t.CdtDbt
				}
				amount := total
				if split {
					amount, _ = camtCents(t.Amount)
					if amount == 0 {
						amount, _ = camtCents(t.TxAmount)
					}
				}
				if strings.EqualFold(strings.TrimSpace(sign), "DBIT") {
					amount = -amount
				}
				party, counterIBAN := t.Debtor.name(), t.DebtorIBAN
				if amount < 0 {
					party, counterIBAN = t.Creditor.name(), t.CreditorIBAN
				}
				purpose := strings.Join(t.Ustrd, " ")
				if purpose == "" {
					purpose = strings.Join(t.StrdRef, " ")
				}
				if purpose == "" {
					purpose = t.AddtlInfo
				}
				if purpose == "" {
					purpose = e.AddtlInfo
				}
				ref := strings.TrimSpace(e.AcctRef)
				if ref == "" {
					ref = strings.TrimSpace(t.AcctRef)
				}
				if ref != "" && split {
					ref += "#" + strconv.Itoa(i)
				}
				entry := camtEntry{bookedAt: camtTime(e), iban: iban, counterIBAN: normalizeIBAN(counterIBAN), date: date, amountCents: amount, counterparty: squash(party), purpose: squash(purpose)}
				if ref == "" || ref == "NONREF" {
					h := sha256.Sum256(fmt.Appendf(nil, "%s|%d|%s|%s|%s|%d", entry.date, entry.amountCents, entry.counterparty, entry.purpose, t.EndToEnd, i))
					ref = "h:" + hex.EncodeToString(h[:12])
				}
				entry.ref = ref
				if entry.counterparty == "" {
					entry.counterparty = "Unbekannt"
				}
				if len([]rune(entry.counterparty)) > 160 {
					entry.counterparty = string([]rune(entry.counterparty)[:160])
				}
				if len([]rune(entry.purpose)) > 500 {
					entry.purpose = string([]rune(entry.purpose)[:500])
				}
				out = append(out, entry)
			}
			if len(txs) == 0 {
				amount := total
				if strings.EqualFold(strings.TrimSpace(e.CdtDbt), "DBIT") {
					amount = -amount
				}
				entry := camtEntry{iban: iban, date: date, amountCents: amount, counterparty: "Unbekannt", purpose: squash(e.AddtlInfo)}
				entry.ref = strings.TrimSpace(e.AcctRef)
				if entry.ref == "" || entry.ref == "NONREF" {
					h := sha256.Sum256(fmt.Appendf(nil, "%s|%d|%s", entry.date, entry.amountCents, entry.purpose))
					entry.ref = "h:" + hex.EncodeToString(h[:12])
				}
				out = append(out, entry)
			}
		}
	}
	return banks, out, skipped, nil
}

func normalizeIBAN(s string) string {
	return strings.ToUpper(strings.Join(strings.Fields(s), ""))
}

// maskedIBAN kürzt eine IBAN für den Kontonamen: "DE89 … 3000".
func maskedIBAN(iban string) string {
	if len(iban) < 8 {
		return iban
	}
	return iban[:4] + " … " + iban[len(iban)-4:]
}

// ImportBankStatement liest einen Kontoauszug (CAMT oder CSV) ein. Die IBAN in der Datei
// bestimmt das Zahlungskonto; gibt es dazu noch keins, legt Manduo ein Bankkonto an. Bereits
// importierte Umsätze (gleiche Bankreferenz auf demselben Konto) werden übersprungen, sodass sich
// überlappende Auszüge gefahrlos mehrfach importieren lassen.
func ImportBankStatement(ctx context.Context, tx pgx.Tx, a database.Actor, in BankImportInput) (BankImportResult, error) {
	content := bytes.TrimPrefix([]byte(in.Content), []byte("\ufeff"))
	if len(bytes.TrimSpace(content)) == 0 {
		return BankImportResult{}, customers.ValidationError{"content": "Bitte eine CAMT- oder CSV-Datei auswählen."}
	}
	if len(content) > MaxBankImport {
		return BankImportResult{}, customers.ValidationError{"content": "Die Datei ist zu groß (höchstens 8 MB)."}
	}
	res := BankImportResult{Format: "csv", Accounts: []BankImportAccount{}}
	var (
		banks   map[string]bankInfo
		entries []camtEntry
		skipped skipCounts
		err     error
	)
	if bytes.HasPrefix(bytes.TrimSpace(content), []byte("<")) {
		res.Format = "camt"
		banks, entries, skipped, err = parseCAMT(content)
	} else {
		entries, skipped, err = parseBankCSV(content)
	}
	if err != nil {
		return BankImportResult{}, err
	}
	res.Skipped, res.Invalid, res.Foreign, res.Zero = skipped.pending, skipped.invalid, skipped.foreign, skipped.zero
	if len(entries) == 0 && skipped.invalid > 0 {
		return BankImportResult{}, customers.ValidationError{"content": fmt.Sprintf(
			"Keine der %d Zeilen ließ sich lesen: Buchungsdatum oder Betrag haben ein unbekanntes Format.", skipped.invalid)}
	}

	// Konten je IBAN auflösen; Umsätze ohne IBAN gehen auf das gewählte Konto.
	accounts := map[string]*BankImportAccount{}
	var fallback *BankImportAccount
	resolve := func(iban string) (*BankImportAccount, error) {
		if acc, ok := accounts[iban]; ok {
			return acc, nil
		}
		if iban == "" {
			if fallback != nil {
				return fallback, nil
			}
			acc := &BankImportAccount{ID: in.PaymentAccountID}
			err := tx.QueryRow(ctx, `SELECT name, iban FROM payment_accounts WHERE tenant_id = $1 AND id = $2`, a.TenantID, in.PaymentAccountID).Scan(&acc.Name, &acc.IBAN)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, customers.ValidationError{"paymentAccountId": "Die Datei nennt keine IBAN. Bitte das Zahlungskonto auswählen."}
			}
			fallback = acc
			return acc, err
		}
		acc := &BankImportAccount{IBAN: iban}
		err := tx.QueryRow(ctx, `
SELECT id, name FROM payment_accounts
WHERE tenant_id = $1 AND upper(replace(iban, ' ', '')) = $2
ORDER BY is_default DESC, created_at LIMIT 1`, a.TenantID, iban).Scan(&acc.ID, &acc.Name)
		if errors.Is(err, pgx.ErrNoRows) {
			// Gewähltes Konto ohne IBAN: Es bekommt die IBAN aus der Datei.
			var chosenIBAN string
			if in.PaymentAccountID != uuid.Nil {
				err = tx.QueryRow(ctx, `SELECT name, iban FROM payment_accounts WHERE tenant_id = $1 AND id = $2`, a.TenantID, in.PaymentAccountID).Scan(&acc.Name, &chosenIBAN)
			}
			if err == nil && in.PaymentAccountID != uuid.Nil && strings.TrimSpace(chosenIBAN) == "" {
				acc.ID = in.PaymentAccountID
				_, err = tx.Exec(ctx, `UPDATE payment_accounts SET iban = $3, bic = CASE WHEN bic = '' THEN $4 ELSE bic END,
  bank_name = CASE WHEN bank_name = '' THEN $5 ELSE bank_name END WHERE tenant_id = $1 AND id = $2`,
					a.TenantID, acc.ID, iban, banks[iban].bic, banks[iban].name)
			} else {
				bank := banks[iban]
				acc.Name = "Bankkonto " + maskedIBAN(iban)
				if bank.name != "" {
					acc.Name = bank.name + " " + maskedIBAN(iban)
				}
				acc.Created = true
				err = tx.QueryRow(ctx, `
INSERT INTO payment_accounts (tenant_id, name, account_type, iban, bic, bank_name)
VALUES ($1, $2, 'bank', $3, $4, $5) RETURNING id`, a.TenantID, acc.Name, iban, bank.bic, bank.name).Scan(&acc.ID)
				if err == nil {
					_ = database.Audit(ctx, tx, a, "payment_account.created_by_import", "payment_account", acc.ID)
				}
			}
		}
		if err != nil {
			return nil, err
		}
		accounts[iban] = acc
		return acc, nil
	}

	// Erst alle Umsätze ihren Konten zuordnen, dann je Konto gegen den Bestand abgleichen.
	type item struct {
		e   camtEntry
		acc *BankImportAccount
	}
	var items []item
	var order []*BankImportAccount
	seen := map[*BankImportAccount]bool{}
	for _, e := range entries {
		acc, err := resolve(e.iban)
		if err != nil {
			return BankImportResult{}, err
		}
		if !seen[acc] {
			seen[acc] = true
			order = append(order, acc)
		}
		items = append(items, item{e, acc})
	}
	skip, err := existingTransactions(ctx, tx, a, order, func(yield func(uuid.UUID, camtEntry) bool) {
		for _, it := range items {
			if !yield(it.acc.ID, it.e) {
				return
			}
		}
	})
	if err != nil {
		return BankImportResult{}, err
	}

	// Eine Buchung, deren Gegenkonto eines der eigenen Zahlungskonten ist, ist eine Umbuchung.
	rows, err := tx.Query(ctx, `SELECT upper(replace(iban, ' ', '')) FROM payment_accounts WHERE tenant_id = $1 AND iban <> ''`, a.TenantID)
	if err != nil {
		return BankImportResult{}, err
	}
	ownIBANs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return BankImportResult{}, err
	}
	own := map[string]bool{}
	for _, iban := range ownIBANs {
		own[iban] = true
	}
	for _, acc := range order {
		if acc.IBAN != "" {
			own[normalizeIBAN(acc.IBAN)] = true
		}
	}
	for i := range items {
		if c := items[i].e.counterIBAN; c != "" && own[c] {
			items[i].e.transfer = true
		}
	}

	// Umbuchungen paarweise verbinden, aber nur, wenn die IBANs über Kreuz passen: Der Abgang geht
	// an das Konto des Zugangs, der Zugang kommt vom Konto des Abgangs, gleicher Tag und Betrag.
	// Ohne passende IBANs bleibt jede Umbuchung für sich.
	transferIDs := map[int]uuid.UUID{}
	ownIBAN := func(acc *BankImportAccount) string { return normalizeIBAN(acc.IBAN) }
	for i, out := range items {
		if skip[i] || !out.e.transfer || out.e.amountCents >= 0 || out.e.counterIBAN == "" || ownIBAN(out.acc) == "" {
			continue
		}
		for j, in := range items {
			if _, taken := transferIDs[j]; taken || skip[j] || !in.e.transfer || in.e.amountCents != -out.e.amountCents ||
				in.e.date != out.e.date || in.e.counterIBAN == "" || ownIBAN(in.acc) == "" {
				continue
			}
			if out.e.counterIBAN == ownIBAN(in.acc) && in.e.counterIBAN == ownIBAN(out.acc) {
				id := uuid.Must(uuid.NewV7())
				transferIDs[i], transferIDs[j] = id, id
				break
			}
		}
	}
	for i, it := range items {
		if _, ok := transferIDs[i]; !ok && !skip[i] && it.e.transfer {
			transferIDs[i] = uuid.Must(uuid.NewV7())
		}
	}

	// Chronologisch anlegen (älteste zuerst): Dateien listen oft die neuesten Umsätze oben, und
	// ohne Uhrzeit bestimmt die Anlagereihenfolge die Reihenfolge am Tag.
	sequence := make([]int, len(items))
	for i := range sequence {
		sequence[len(items)-1-i] = i
	}
	if len(items) > 1 && items[0].e.date <= items[len(items)-1].e.date {
		for i := range sequence {
			sequence[i] = i
		}
	}
	slices.SortStableFunc(sequence, func(x, y int) int {
		a, b := items[x].e, items[y].e
		if c := strings.Compare(a.date, b.date); c != 0 {
			return c
		}
		if a.bookedAt != nil && b.bookedAt != nil {
			return a.bookedAt.Compare(*b.bookedAt)
		}
		return 0
	})

	var created []uuid.UUID
	for _, i := range sequence {
		it := items[i]
		if skip[i] {
			res.Duplicates++
			continue
		}
		kind := "regular"
		var transferID *uuid.UUID
		if id, ok := transferIDs[i]; ok {
			kind, transferID = "transfer", &id
			res.Transfers++
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `
INSERT INTO bank_transactions (tenant_id, payment_account_id, booking_date, counterparty, purpose, amount_cents, kind, transfer_id, import_ref, booked_at)
VALUES ($1, $2, $3::date, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (tenant_id, payment_account_id, import_ref) WHERE import_ref IS NOT NULL DO NOTHING
RETURNING id`, a.TenantID, it.acc.ID, it.e.date, it.e.counterparty, it.e.purpose, it.e.amountCents, kind, transferID, it.e.ref, it.e.bookedAt).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			res.Duplicates++
			continue
		}
		if err != nil {
			return BankImportResult{}, err
		}
		it.acc.Imported++
		created = append(created, id)
	}
	for _, acc := range order {
		res.Accounts = append(res.Accounts, *acc)
		if acc.Imported > 0 {
			_ = database.Audit(ctx, tx, a, "bank_transaction.imported", "payment_account", acc.ID)
		}
	}
	res.Imported = len(created)
	if in.AutoMatch == nil || *in.AutoMatch {
		res.Matched, err = AutoMatchBankTransactions(ctx, tx, a, created)
		if err != nil {
			return BankImportResult{}, err
		}
	}
	return res, nil
}

// existingTransactions bestimmt, welche Umsätze der Datei schon gebucht sind; sie werden
// übersprungen, nie überschrieben. Erkannt wird zuerst über die Bankreferenz eines früheren
// Imports, danach über Konto, Buchungstag und Betrag: So fallen auch derselbe Auszug in einem
// anderen Format (CAMT statt CSV), geänderte Verwendungszwecke und von Hand erfasste Buchungen
// nicht doppelt an. Je Tag und Betrag wird nur angelegt, was die Datei mehr enthält als der
// Bestand; zwei echte gleiche Umsätze am selben Tag bleiben so beide erhalten.
func existingTransactions(ctx context.Context, tx pgx.Tx, a database.Actor, accounts []*BankImportAccount,
	entries func(yield func(uuid.UUID, camtEntry) bool)) (map[int]bool, error) {
	type key struct {
		account uuid.UUID
		date    string
		amount  int64
	}
	refs := map[uuid.UUID][]string{}
	from, to := map[uuid.UUID]string{}, map[uuid.UUID]string{}
	for account, e := range entries {
		refs[account] = append(refs[account], e.ref)
		if from[account] == "" || e.date < from[account] {
			from[account] = e.date
		}
		if e.date > to[account] {
			to[account] = e.date
		}
	}
	known := map[uuid.UUID]map[string]bool{}
	stock := map[key]int{}
	for _, acc := range accounts {
		if _, ok := refs[acc.ID]; !ok {
			continue
		}
		rows, err := tx.Query(ctx, `
SELECT import_ref FROM bank_transactions
WHERE tenant_id = $1 AND payment_account_id = $2 AND import_ref = ANY($3)`, a.TenantID, acc.ID, refs[acc.ID])
		if err != nil {
			return nil, err
		}
		list, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		known[acc.ID] = map[string]bool{}
		for _, r := range list {
			known[acc.ID][r] = true
		}
		rows, err = tx.Query(ctx, `
SELECT to_char(booking_date, 'YYYY-MM-DD'), amount_cents, count(*) FROM bank_transactions
WHERE tenant_id = $1 AND payment_account_id = $2 AND booking_date BETWEEN $3::date AND $4::date
GROUP BY booking_date, amount_cents`, a.TenantID, acc.ID, from[acc.ID], to[acc.ID])
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var k key
			var n int
			if err := rows.Scan(&k.date, &k.amount, &n); err != nil {
				rows.Close()
				return nil, err
			}
			k.account = acc.ID
			stock[k] = n
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	// Erst die per Referenz bekannten Umsätze dem Bestand zurechnen, dann die übrigen.
	skip := map[int]bool{}
	i := 0
	for account, e := range entries {
		if known[account][e.ref] {
			skip[i] = true
			stock[key{account, e.date, e.amountCents}]--
		}
		i++
	}
	i = 0
	for account, e := range entries {
		k := key{account, e.date, e.amountCents}
		if !skip[i] && stock[k] > 0 {
			skip[i] = true
			stock[k]--
		}
		i++
	}
	return skip, nil
}

type openInvoice struct {
	id       uuid.UUID
	number   string
	customer string
	open     int64
}

type openExpense struct {
	id     uuid.UUID
	vendor string
	gross  int64
}

// normalize macht Verwendungszweck und Rechnungsnummer vergleichbar: nur Buchstaben und
// Ziffern, Großschreibung ("RE-2026-0012" und "re 2026 0012" ergeben dasselbe).
func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// nameMatches prüft, ob ein markantes Wort des Kundennamens im Auftraggeber vorkommt.
func nameMatches(customer, counterparty string) bool {
	cp := " " + strings.ToUpper(counterparty) + " "
	stop := map[string]bool{"GMBH": true, "UG": true, "AG": true, "KG": true, "OHG": true, "GBR": true, "EK": true, "E.K.": true, "MBH": true, "CO.": true, "UND": true, "&": true, "HAFTUNGSBESCHRÄNKT": true}
	for _, w := range strings.Fields(strings.ToUpper(customer)) {
		w = strings.Trim(w, ",.()")
		if len([]rune(w)) < 3 || stop[w] {
			continue
		}
		if strings.Contains(cp, w) {
			return true
		}
	}
	return false
}

// AutoMatchBankTransactions ordnet nicht zugeordnete Umsätze zu, wenn das Ergebnis eindeutig ist:
//   - Zahlungseingang: Rechnungsnummer im Verwendungszweck, sonst genau eine offene Rechnung mit
//     exakt dem offenen Betrag, deren Kundenname im Auftraggeber steht.
//   - Zahlungsausgang: genau eine offene Ausgabe mit exakt dem Betrag und passendem Lieferanten.
//
// ids begrenzt auf bestimmte Umsätze; leer heißt alle offenen des Mandanten.
func AutoMatchBankTransactions(ctx context.Context, tx pgx.Tx, a database.Actor, ids []uuid.UUID) (int, error) {
	query := `
SELECT id, counterparty, purpose, amount_cents FROM bank_transactions
WHERE tenant_id = $1 AND kind = 'regular' AND matched_invoice_id IS NULL AND matched_expense_id IS NULL`
	args := []any{a.TenantID}
	if ids != nil {
		if len(ids) == 0 {
			return 0, nil
		}
		query += ` AND id = ANY($2)`
		args = append(args, ids)
	}
	query += ` ORDER BY booking_date, id`
	type txRow struct {
		id           uuid.UUID
		counterparty string
		purpose      string
		amount       int64
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	pending, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (t txRow, err error) {
		err = r.Scan(&t.id, &t.counterparty, &t.purpose, &t.amount)
		return t, err
	})
	if err != nil || len(pending) == 0 {
		return 0, err
	}
	rows, err = tx.Query(ctx, `
SELECT i.id, i.number, coalesce(c.display_name, ''), i.gross_cents - i.paid_cents
FROM invoices i
LEFT JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1 AND i.issuer = 'manduo' AND i.kind <> 'quote'
  AND i.type NOT IN ('cancellation', 'credit_note', 'quote')
  AND i.status IN ('open', 'partially_paid') AND i.gross_cents > i.paid_cents AND i.number <> ''`, a.TenantID)
	if err != nil {
		return 0, err
	}
	invoices, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (o openInvoice, err error) {
		err = r.Scan(&o.id, &o.number, &o.customer, &o.open)
		return o, err
	})
	if err != nil {
		return 0, err
	}
	rows, err = tx.Query(ctx, `SELECT id, vendor, gross_cents FROM expenses WHERE tenant_id = $1 AND status = 'open' AND gross_cents > 0`, a.TenantID)
	if err != nil {
		return 0, err
	}
	expenses, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (o openExpense, err error) {
		err = r.Scan(&o.id, &o.vendor, &o.gross)
		return o, err
	})
	if err != nil {
		return 0, err
	}
	used := map[uuid.UUID]bool{}
	matched := 0
	for _, t := range pending {
		var in BankTransactionMatchInput
		if t.amount > 0 {
			purpose := normalize(t.purpose)
			var byNumber []openInvoice
			for _, inv := range invoices {
				if n := normalize(inv.number); len(n) >= 4 && !used[inv.id] && strings.Contains(purpose, n) {
					byNumber = append(byNumber, inv)
				}
			}
			var pick *openInvoice
			switch {
			case len(byNumber) == 1:
				pick = &byNumber[0]
			case len(byNumber) > 1:
				// Mehrere Nummern im Zweck: nur die mit exakt passendem Betrag nehmen.
				var exact []openInvoice
				for _, inv := range byNumber {
					if inv.open == t.amount {
						exact = append(exact, inv)
					}
				}
				if len(exact) == 1 {
					pick = &exact[0]
				}
			default:
				var byAmount []openInvoice
				for _, inv := range invoices {
					if !used[inv.id] && inv.open == t.amount && nameMatches(inv.customer, t.counterparty) {
						byAmount = append(byAmount, inv)
					}
				}
				if len(byAmount) == 1 {
					pick = &byAmount[0]
				}
			}
			if pick == nil {
				continue
			}
			id := pick.id
			in.InvoiceID = &id
		} else {
			var cands []openExpense
			for _, e := range expenses {
				if !used[e.id] && e.gross == -t.amount && (e.vendor == "" || nameMatches(e.vendor, t.counterparty)) {
					cands = append(cands, e)
				}
			}
			if len(cands) != 1 || cands[0].vendor == "" {
				continue
			}
			id := cands[0].id
			in.ExpenseID = &id
		}
		if _, err := MatchBankTransaction(ctx, tx, a, t.id, in); err != nil {
			// Eine nicht passende Rechnung (etwa nur online zahlbar) bleibt einfach offen.
			var v customers.ValidationError
			if errors.As(err, &v) || errors.Is(err, ErrSubscriptionOnlineOnly) {
				continue
			}
			return matched, err
		}
		if in.InvoiceID != nil {
			used[*in.InvoiceID] = true
		} else {
			used[*in.ExpenseID] = true
		}
		matched++
	}
	return matched, nil
}
