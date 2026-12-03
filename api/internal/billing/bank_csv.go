package billing

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/benouarets-dev/manduo/api/internal/customers"
)

// Spaltennamen der CSV-Exporte deutscher Banken, normalisiert (klein, Umlaute ausgeschrieben,
// nur Buchstaben und Ziffern). Die erste passende Spalte gewinnt.
var (
	csvDate      = []string{"buchungstag", "buchungsdatum", "buchung", "datum", "bookingdate", "date"}
	csvValueDate = []string{"valutadatum", "valuta", "wertstellung", "wertstellungsdatum", "valuedate"}
	csvAmount    = []string{"betrag", "betrageur", "betragineur", "betrageuro", "umsatz", "umsatzineur", "umsatzeur", "amount", "betragwaehrung"}
	csvDebit     = []string{"soll", "sollbetrag", "ausgang", "lastschrift", "debit"}
	csvCredit    = []string{"haben", "habenbetrag", "eingang", "gutschrift", "credit"}
	csvSign      = []string{"sollhaben", "sh"}
	csvPayer     = []string{"zahlungspflichtiger", "zahlungspflichtige", "auftraggeber"}
	csvPayee     = []string{"zahlungsempfaengerin", "zahlungsempfaenger", "empfaenger", "beguenstigter"}
	csvParty     = []string{"beguenstigterzahlungspflichtiger", "namezahlungsbeteiligter", "auftraggeberempfaenger", "auftraggeberbeguenstigter",
		"zahlungsbeteiligter", "gegenkontoname", "name", "payee", "counterparty", "partner"}
	csvPurpose     = []string{"verwendungszweck", "vorgangverwendungszweck", "buchungsdetails", "purpose", "reference", "beschreibung"}
	csvPostText    = []string{"buchungstext", "umsatzart", "vorgang", "transactiontype"}
	csvCounterIBAN = []string{"kontonummeriban", "iban", "ibanzahlungsbeteiligter", "ibanbeguenstigterzahlungspflichtiger",
		"ibangegenkonto", "gegenkontoiban", "ibanauftraggeberempfaenger", "counterpartyiban"}
	csvOwnIBAN  = []string{"auftragskonto", "ibanauftragskonto", "ibankontoinhaber", "eigeneiban", "kontoiban", "ownaccount"}
	csvStatus   = []string{"info", "status", "buchungsstatus"}
	csvCurrency = []string{"waehrung", "currency", "wahrung"}
	ibanPattern = regexp.MustCompile(`[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}`)
	// Umbuchungen zwischen eigenen Unterkonten, wie Finom sie bezeichnet.
	transferPattern = regexp.MustCompile(`(?i)(von|auf) eine(r)? andere(n)? wallet übertragen|transfer (from|to) another wallet`)
	headerRepl      = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "Ä", "ae", "Ö", "oe", "Ü", "ue")
)

func normHeader(s string) string {
	s = headerRepl.Replace(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// toUTF8 wandelt Windows-1252 (Standard vieler Bank-Exporte) in UTF-8 um.
func toUTF8(b []byte) []byte {
	if utf8.Valid(b) {
		return b
	}
	cp1252 := map[byte]rune{0x80: '€', 0x82: '‚', 0x84: '„', 0x85: '…', 0x8A: 'Š', 0x8C: 'Œ', 0x8E: 'Ž', 0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x96: '–', 0x97: '—', 0x9A: 'š', 0x9C: 'œ', 0x9E: 'ž', 0x9F: 'Ÿ'}
	var out bytes.Buffer
	for _, c := range b {
		if r, ok := cp1252[c]; ok {
			out.WriteRune(r)
		} else {
			out.WriteRune(rune(c))
		}
	}
	return out.Bytes()
}

func csvDelimiter(head string) rune {
	best, count := ';', -1
	for _, d := range []rune{';', ',', '\t'} {
		if n := strings.Count(head, string(d)); n > count {
			best, count = d, n
		}
	}
	return best
}

// parseCSVAmount liest "1.234,56", "-12,50 €", "1234.56" oder "12,50 S".
func parseCSVAmount(s string) (int64, bool) {
	s = strings.TrimSpace(strings.NewReplacer("€", "", "EUR", "", " ", "", " ", "", "+", "").Replace(s))
	neg := false
	if strings.HasSuffix(s, "S") || strings.HasSuffix(s, "s") {
		neg, s = true, s[:len(s)-1]
	} else if strings.HasSuffix(s, "H") || strings.HasSuffix(s, "h") {
		s = s[:len(s)-1]
	}
	if s == "" {
		return 0, false
	}
	// Stehen Punkt und Komma, ist das letzte das Dezimalzeichen ("1.234,56" und "1,234.56");
	// ein Komma allein ist deutsch ("12,50").
	dot, comma := strings.LastIndex(s, "."), strings.LastIndex(s, ",")
	switch {
	case dot >= 0 && comma > dot, dot < 0 && comma >= 0:
		s = strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
	case comma >= 0 && dot > comma:
		s = strings.ReplaceAll(s, ",", "")
	case strings.Count(s, ".") > 1:
		s = strings.ReplaceAll(s, ".", "")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	cents := int64(math.Round(v * 100))
	if neg {
		cents = -cents
	}
	return cents, true
}

// parseCSVTime liest die Uhrzeit, die manche Banken (etwa Finom) ans Datum hängen:
// "01.12.2026 20:53:32" oder ISO "2026-12-01T20:53:32"; Ortszeit Berlin, sofern ohne Zone.
func parseCSVTime(s, date string) *time.Time {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return &t
	}
	_, clock, ok := strings.Cut(strings.Replace(s, "T", " ", 1), " ")
	if !ok {
		return nil
	}
	for _, layout := range []string{"15:04:05", "15:04"} {
		if c, err := time.Parse(layout, strings.TrimSpace(clock)); err == nil {
			d, err := time.Parse(time.DateOnly, date)
			if err != nil {
				return nil
			}
			t := time.Date(d.Year(), d.Month(), d.Day(), c.Hour(), c.Minute(), c.Second(), 0, berlinTZ)
			return &t
		}
	}
	return nil
}

func parseCSVDate(s string) (string, bool) {
	// Manche Banken (etwa Finom) hängen die Uhrzeit an: "01.12.2026 20:53:32" oder ISO mit "T".
	s, _, _ = strings.Cut(strings.TrimSpace(s), " ")
	s, _, _ = strings.Cut(s, "T")
	for _, layout := range []string{"02.01.2006", "2.1.2006", "02.01.06", "2006-01-02", "02/01/2006"} {
		if t, err := time.Parse(layout, s); err == nil && t.Year() >= 2000 && t.Year() <= 2200 {
			return t.Format(time.DateOnly), true
		}
	}
	return "", false
}

// parseBankCSV liest Umsätze aus einem CSV-Export. Die Kopfzeile wird an den Spaltennamen
// erkannt; Zeilen davor (Kontoinfo bei DKB, ING, Commerzbank) liefern die eigene IBAN.
func parseBankCSV(content []byte) ([]camtEntry, skipCounts, error) {
	content = toUTF8(content)
	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	r := csv.NewReader(strings.NewReader(strings.Join(lines, "\n")))
	r.Comma = csvDelimiter(strings.Join(lines[:min(len(lines), 40)], "\n"))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	records, err := r.ReadAll()
	if err != nil {
		return nil, skipCounts{}, customers.ValidationError{"content": "Die CSV-Datei ist nicht lesbar."}
	}
	fileIBAN := ""
	header := -1
	cols := map[string]int{}
	find := func(names []string, row []string) int {
		normed := make([]string, len(row))
		for i, h := range row {
			normed[i] = normHeader(h)
		}
		for _, n := range names {
			for i, h := range normed {
				if h == n {
					return i
				}
			}
		}
		return -1
	}
	for i, rec := range records {
		if i > 40 {
			break
		}
		date, amount, debit := find(csvDate, rec), find(csvAmount, rec), find(csvDebit, rec)
		if date >= 0 && (amount >= 0 || debit >= 0) {
			header = i
			for key, names := range map[string][]string{
				"date": csvDate, "value": csvValueDate, "amount": csvAmount, "debit": csvDebit, "credit": csvCredit, "sign": csvSign,
				"payer": csvPayer, "payee": csvPayee, "party": csvParty, "purpose": csvPurpose, "posttext": csvPostText,
				"iban": csvOwnIBAN, "counteriban": csvCounterIBAN, "status": csvStatus, "currency": csvCurrency,
			} {
				cols[key] = find(names, rec)
			}
			break
		}
		// Kontoinfo vor der Tabelle, etwa "Girokonto";"DE12 3456 …".
		for _, cell := range rec {
			if m := ibanPattern.FindString(normalizeIBAN(cell)); m != "" && fileIBAN == "" {
				fileIBAN = m
			}
		}
	}
	if header < 0 {
		return nil, skipCounts{}, customers.ValidationError{"content": "In der CSV-Datei fehlt eine Kopfzeile mit Buchungsdatum und Betrag."}
	}
	get := func(rec []string, key string) string {
		if i := cols[key]; i >= 0 && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	var out []camtEntry
	var skipped skipCounts
	occurrences := map[string]int{}
	for _, rec := range records[header+1:] {
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		status := strings.ToLower(get(rec, "status"))
		if strings.Contains(status, "vorgemerkt") || strings.Contains(status, "pending") || strings.Contains(status, "vormerk") {
			skipped.pending++
			continue
		}
		if c := strings.ToUpper(get(rec, "currency")); c != "" && c != "EUR" && c != "€" {
			skipped.foreign++
			continue
		}
		date, ok := parseCSVDate(get(rec, "date"))
		bookedAt := parseCSVTime(get(rec, "date"), date)
		if !ok {
			date, ok = parseCSVDate(get(rec, "value"))
		}
		var amount int64
		var amountOK bool
		if cols["amount"] >= 0 {
			amount, amountOK = parseCSVAmount(get(rec, "amount"))
		} else {
			debit, dOK := parseCSVAmount(get(rec, "debit"))
			credit, cOK := parseCSVAmount(get(rec, "credit"))
			amountOK = dOK || cOK
			if debit < 0 {
				debit = -debit
			}
			if credit < 0 {
				credit = -credit
			}
			amount = credit - debit
		}
		if s := strings.ToUpper(get(rec, "sign")); s == "S" && amount > 0 {
			amount = -amount
		}
		if !ok || !amountOK {
			skipped.invalid++
			continue
		}
		if amount == 0 {
			skipped.zero++
			continue
		}
		party := ""
		if amount > 0 {
			party = get(rec, "payer")
		} else {
			party = get(rec, "payee")
		}
		if party == "" {
			party = get(rec, "party")
		}
		purpose := get(rec, "purpose")
		if purpose == "" {
			purpose = get(rec, "posttext")
		}
		iban := fileIBAN
		if own := ibanPattern.FindString(normalizeIBAN(get(rec, "iban"))); own != "" {
			iban = own
		}
		e := camtEntry{bookedAt: bookedAt, iban: iban, counterIBAN: ibanPattern.FindString(normalizeIBAN(get(rec, "counteriban"))), date: date, amountCents: amount, counterparty: squash(party), purpose: squash(purpose),
			transfer: transferPattern.MatchString(party) || transferPattern.MatchString(get(rec, "posttext"))}
		if e.counterparty == "" {
			e.counterparty = "Unbekannt"
		}
		if len([]rune(e.counterparty)) > 160 {
			e.counterparty = string([]rune(e.counterparty)[:160])
		}
		if len([]rune(e.purpose)) > 500 {
			e.purpose = string([]rune(e.purpose)[:500])
		}
		// CSV hat keine Bankreferenz: Inhalt plus laufende Nummer gleicher Zeilen, damit zwei
		// identische Umsätze am selben Tag beide ankommen und ein Reimport sie wiedererkennt.
		key := fmt.Sprintf("%s|%s|%d|%s|%s", iban, date, amount, e.counterparty, e.purpose)
		occurrences[key]++
		h := sha256.Sum256(fmt.Appendf(nil, "%s|%d", key, occurrences[key]))
		e.ref = "c:" + hex.EncodeToString(h[:12])
		out = append(out, e)
	}
	return out, skipped, nil
}

// skipCounts zählt nicht übernommene Zeilen nach Grund.
type skipCounts struct {
	pending int // vorgemerkt, noch nicht gebucht
	invalid int // Datum oder Betrag nicht lesbar
	foreign int // andere Währung als Euro
	zero    int // Betrag 0
}
