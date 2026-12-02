package billing

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"hash/fnv"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// ExportDATEV erzeugt einen deutschen DATEV EXTF v700 Buchungsstapel (SKR03 oder SKR04)
// für den gewählten Zeitraum. Nur für abrechnungsberechtigte Rollen (CanBill).
func ExportDATEV(
	ctx context.Context,
	tx pgx.Tx,
	a database.Actor,
	from, to, chart, consultant, client string,
) (string, []byte, error) {
	v := customers.ValidationError{}
	if chart == "" {
		chart = "SKR03"
	}
	chart = strings.ToUpper(strings.TrimSpace(chart))
	if chart != "SKR03" && chart != "SKR04" {
		v["chart"] = "Erlaubt sind SKR03 und SKR04."
	}
	now := time.Now().In(berlinTZ)
	if from == "" {
		from = fmt.Sprintf("%04d-01-01", now.Year())
	}
	if to == "" {
		to = now.Format(time.DateOnly)
	}
	fromTime, err1 := time.Parse(time.DateOnly, from)
	toTime, err2 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil || toTime.Before(fromTime) {
		v["from"] = "Ungültiger Datumsbereich (YYYY-MM-DD)."
	}
	if consultant == "" {
		consultant = "1001"
	}
	if client == "" {
		client = "10001"
	}
	if len(v) > 0 {
		return "", nil, v
	}

	rows, err := tx.Query(ctx, `
SELECT i.number, i.type, i.status, i.tax_regime, to_char(i.invoice_date, 'YYYY-MM-DD'),
       i.currency, i.net_cents, i.tax_cents, i.gross_cents, i.title,
       c.id, c.number, c.display_name
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1
  AND i.kind = 'invoice'
  AND i.removed_at IS NULL
  AND i.status <> 'draft'
  AND i.invoice_date BETWEEN $2::date AND $3::date
ORDER BY i.invoice_date ASC, i.number ASC`, a.TenantID, from, to)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()

	var buf bytes.Buffer
	// UTF-8 BOM + DATEV EXTF v700 Header-Zeile (Format 21 = Buchungsstapel, Version 13).
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	created := now.Format("20060102150405000")
	wjBegin := fmt.Sprintf("%04d0101", fromTime.Year())
	fmt.Fprintf(&buf, "\"EXTF\";700;21;\"Buchungsstapel\";13;%s;;\"RE\";\"Manduo\";\"\";%s;%s;%s;4;%s;%s;\"Manduo %s\";\"\";1;0;0;\"EUR\";;\"\";\"\";\"\";\"\";\"\";\"\";\"\";\"%s\"\r\n",
		created, datevNum(consultant, "1001"), datevNum(client, "10001"), wjBegin,
		fromTime.Format("20060102"), toTime.Format("20060102"), chart, chart)

	// DATEV Spaltenkopf (relevante Standardspalten 1..14).
	buf.WriteString("Umsatz (ohne Soll/Haben-Kz);Soll/Haben-Kennzeichen;WKZ Umsatz;Kurs;Basis-Umsatz;WKZ Basis-Umsatz;Konto;Gegenkonto (ohne BU-Schlüssel);BU-Schlüssel;Belegdatum;Belegfeld 1;Belegfeld 2;Skonto;Buchungstext\r\n")

	for rows.Next() {
		var (
			number, invType, status, regime, invDate, currency, title string
			netCents, taxCents, grossCents                            int64
			custID                                                    uuid.UUID
			custNum, custName                                         string
		)
		if err := rows.Scan(&number, &invType, &status, &regime, &invDate, &currency,
			&netCents, &taxCents, &grossCents, &title, &custID, &custNum, &custName); err != nil {
			return "", nil, err
		}
		if grossCents == 0 {
			continue
		}
		// Soll/Haben: Ausgangsrechnung = S (Debitor im Soll), Storno/Gutschrift = H (Debitor im Haben).
		sh := "S"
		absGross := grossCents
		if grossCents < 0 || invType == "cancellation" || invType == "credit_note" {
			sh = "H"
			if absGross < 0 {
				absGross = -absGross
			}
		}
		debitor := datevDebitorAccount(custID, custNum)
		revenueAcct, buKey := datevRevenueAccount(chart, regime, netCents, taxCents)
		dt, _ := time.Parse(time.DateOnly, invDate)
		belegDatum := dt.Format("0201") // TTMM im DATEV-Format
		text := sanitizeDATEVText(fmt.Sprintf("%s %s", custName, title), 60)
		beleg1 := sanitizeDATEVText(number, 36)

		fmt.Fprintf(&buf, "%s;%s;\"%s\";;;;%s;%s;%s;%s;\"%s\";;;\"%s\"\r\n",
			formatDATEVDecimal(absGross), sh, currency,
			debitor, revenueAcct, buKey, belegDatum, beleg1, text)
	}
	if err := rows.Err(); err != nil {
		return "", nil, err
	}

	if err := database.Audit(ctx, tx, a, "datev.exported", "tenant", a.TenantID); err != nil {
		return "", nil, err
	}
	filename := fmt.Sprintf("EXTF_Buchungsstapel_%s_%s_%s.csv", chart, from, to)
	return filename, buf.Bytes(), nil
}

func datevNum(raw, fallback string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, raw)
	if digits == "" {
		return fallback
	}
	return digits
}

func datevDebitorAccount(custID uuid.UUID, custNum string) string {
	digits := datevNum(custNum, "")
	if len(digits) == 5 && digits[0] >= '1' && digits[0] <= '6' {
		return digits
	}
	h := fnv.New32a()
	_, _ = h.Write(custID[:])
	return fmt.Sprintf("%05d", 10000+int(h.Sum32()%59999))
}

// datevRevenueAccount ordnet Steuerregime & effektiven Steuersatz dem SKR03/SKR04-Erlöskonto zu.
func datevRevenueAccount(chart, regime string, netCents, taxCents int64) (account, bu string) {
	absNet := netCents
	if absNet < 0 {
		absNet = -absNet
	}
	absTax := taxCents
	if absTax < 0 {
		absTax = -absTax
	}
	skr04 := chart == "SKR04"
	switch regime {
	case TaxSmallBusiness:
		if skr04 {
			return "4185", ""
		}
		return "8195", ""
	case TaxReverseCharge:
		if skr04 {
			return "4337", ""
		}
		return "8337", ""
	case TaxEUB2B:
		if skr04 {
			return "4125", ""
		}
		return "8125", ""
	default:
		if absNet > 0 && absTax > 0 {
			// Effektive Rate schätzen (7 % vs. 19 %).
			pct := (absTax * 100) / absNet
			if pct <= 11 {
				if skr04 {
					return "4300", "2"
				}
				return "8300", "2"
			}
			if skr04 {
				return "4400", "3"
			}
			return "8400", "3"
		}
		if skr04 {
			return "4120", ""
		}
		return "8120", ""
	}
}

func formatDATEVDecimal(cents int64) string {
	return fmt.Sprintf("%d,%02d", cents/100, cents%100)
}

func sanitizeDATEVText(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "\"", "'")
	s = strings.ReplaceAll(s, ";", ",")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > maxLen {
		return string(runes[:maxLen])
	}
	return s
}

// SEPA Direct Debit (ISO 20022 pain.008.001.08) Export.
type SEPADebitInput struct {
	InvoiceIDs     []uuid.UUID `json:"invoiceIds"`
	CollectionDate string      `json:"collectionDate"`
	CreditorID     string      `json:"creditorId"`
}

var sepaCreditorIDPattern = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{3}[A-Z0-9]{1,28}$`)

type pain008Document struct {
	XMLName xml.Name     `xml:"Document"`
	Xmlns   string       `xml:"xmlns,attr"`
	Initn   pain008Initn `xml:"CstmrDrctDbtInitn"`
}

type pain008Initn struct {
	GrpHdr pain008GrpHdr `xml:"GrpHdr"`
	PmtInf pain008PmtInf `xml:"PmtInf"`
}

type pain008GrpHdr struct {
	MsgId    string `xml:"MsgId"`
	CreDtTm  string `xml:"CreDtTm"`
	NbOfTxs  int    `xml:"NbOfTxs"`
	CtrlSum  string `xml:"CtrlSum"`
	InitgPty struct {
		Nm string `xml:"Nm"`
	} `xml:"InitgPty"`
}

type pain008PmtInf struct {
	PmtInfId string `xml:"PmtInfId"`
	PmtMtd   string `xml:"PmtMtd"`
	NbOfTxs  int    `xml:"NbOfTxs"`
	CtrlSum  string `xml:"CtrlSum"`
	PmtTpInf struct {
		SvcLvl struct {
			Cd string `xml:"Cd"`
		} `xml:"SvcLvl"`
		LclInstrm struct {
			Cd string `xml:"Cd"`
		} `xml:"LclInstrm"`
		SeqTp string `xml:"SeqTp"`
	} `xml:"PmtTpInf"`
	ReqdColltnDt string `xml:"ReqdColltnDt"`
	Cdtr         struct {
		Nm string `xml:"Nm"`
	} `xml:"Cdtr"`
	CdtrAcct struct {
		Id struct {
			IBAN string `xml:"IBAN"`
		} `xml:"Id"`
	} `xml:"CdtrAcct"`
	CdtrSchmeId struct {
		Id struct {
			PrvtId struct {
				Othr struct {
					Id      string `xml:"Id"`
					SchmeNm struct {
						Prtry string `xml:"Prtry"`
					} `xml:"SchmeNm"`
				} `xml:"Othr"`
			} `xml:"PrvtId"`
		} `xml:"Id"`
	} `xml:"CdtrSchmeId"`
	DrctDbtTxInf []pain008Tx `xml:"DrctDbtTxInf"`
}

type pain008Tx struct {
	PmtId struct {
		EndToEndId string `xml:"EndToEndId"`
	} `xml:"PmtId"`
	InstdAmt struct {
		Ccy   string `xml:"Ccy,attr"`
		Value string `xml:",chardata"`
	} `xml:"InstdAmt"`
	DrctDbtTx struct {
		MndtRltdInf struct {
			MndtId    string `xml:"MndtId"`
			DtOfSgntr string `xml:"DtOfSgntr"`
		} `xml:"MndtRltdInf"`
	} `xml:"DrctDbtTx"`
	Dbtr struct {
		Nm string `xml:"Nm"`
	} `xml:"Dbtr"`
	DbtrAcct struct {
		Id struct {
			IBAN string `xml:"IBAN"`
		} `xml:"Id"`
	} `xml:"DbtrAcct"`
	RmtInf struct {
		Ustrd string `xml:"Ustrd"`
	} `xml:"RmtInf"`
}

// ExportSEPADirectDebit erstellt eine SEPA-Basislastschrift-XML-Datei (pain.008.001.08)
// für offene Rechnungen von Kunden mit hinterlegtem SEPA-Mandat.
func ExportSEPADirectDebit(ctx context.Context, tx pgx.Tx, a database.Actor, in SEPADebitInput) (string, []byte, error) {
	v := customers.ValidationError{}
	profile, err := loadRawProfile(ctx, tx, a.TenantID)
	if err != nil {
		return "", nil, err
	}
	if profile == nil || !validIBAN(profile.IBAN) {
		v["iban"] = "Für SEPA-Lastschriften muss eine gültige IBAN im Rechnungsprofil hinterlegt sein."
	}
	creditorID := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(in.CreditorID), " ", ""))
	if creditorID == "" && profile != nil {
		creditorID = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(profile.CreditorID), " ", ""))
	}
	if !sepaCreditorIDPattern.MatchString(creditorID) {
		v["creditorId"] = "Bitte eine gültige SEPA-Gläubiger-ID (z. B. DE98ZZZ09999999999) angeben."
	}
	now := time.Now().In(berlinTZ)
	if in.CollectionDate == "" {
		in.CollectionDate = now.AddDate(0, 0, 2).Format(time.DateOnly)
	} else if d, err := time.Parse(time.DateOnly, in.CollectionDate); err != nil || d.Year() == 0 {
		v["collectionDate"] = "Ungültiges Einzugsdatum."
	}
	if len(in.InvoiceIDs) == 0 {
		v["invoiceIds"] = "Mindestens eine offene Rechnung auswählen."
	}
	if len(v) > 0 {
		return "", nil, v
	}

	var txs []pain008Tx
	var totalCents int64
	seen := map[uuid.UUID]bool{}
	for _, invID := range in.InvoiceIDs {
		if seen[invID] {
			continue
		}
		seen[invID] = true
		var (
			number, status, invType, currency, custName string
			grossCents, paidCents                       int64
			sepaIBAN, sepaMandateRef                    string
			sepaMandateDate                             *string
			subscriptionInvoice                         bool
		)
		err := tx.QueryRow(ctx, `
SELECT i.number, i.status, i.type, i.currency, i.gross_cents, i.paid_cents,
       c.display_name, c.sepa_iban, c.sepa_mandate_ref, to_char(c.sepa_mandate_date, 'YYYY-MM-DD'),
       i.subscription_invoice
FROM invoices i
JOIN customers c ON c.tenant_id = i.tenant_id AND c.id = i.customer_id
WHERE i.tenant_id = $1 AND i.id = $2 AND i.kind = 'invoice' AND i.removed_at IS NULL`,
			a.TenantID, invID).Scan(&number, &status, &invType, &currency, &grossCents, &paidCents,
			&custName, &sepaIBAN, &sepaMandateRef, &sepaMandateDate, &subscriptionInvoice)
		if err != nil {
			return "", nil, customers.ValidationError{"invoiceIds": "Rechnung nicht gefunden."}
		}
		if subscriptionInvoice {
			return "", nil, customers.ValidationError{"invoiceIds": fmt.Sprintf("Für Abonnementrechnung %s ist keine SEPA-Lastschrift vorgesehen.", number)}
		}
		openCents := grossCents - paidCents
		if (status != "open" && status != "partially_paid") || invType == "cancellation" || invType == "credit_note" || openCents <= 0 || currency != "EUR" {
			return "", nil, customers.ValidationError{"invoiceIds": fmt.Sprintf("Rechnung %s ist nicht als offene EUR-Forderung einziehbar.", number)}
		}
		cleanIBAN := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(sepaIBAN), " ", ""))
		if !validIBAN(cleanIBAN) || strings.TrimSpace(sepaMandateRef) == "" || sepaMandateDate == nil {
			return "", nil, customers.ValidationError{"invoiceIds": fmt.Sprintf("Für Kunde %s fehlt ein vollständiges SEPA-Lastschriftmandat (IBAN, Mandatsreferenz, Datum).", custName)}
		}

		var txEntry pain008Tx
		txEntry.PmtId.EndToEndId = sanitizeDATEVText(number, 35)
		txEntry.InstdAmt.Ccy = "EUR"
		txEntry.InstdAmt.Value = fmt.Sprintf("%d.%02d", openCents/100, openCents%100)
		txEntry.DrctDbtTx.MndtRltdInf.MndtId = strings.TrimSpace(sepaMandateRef)
		txEntry.DrctDbtTx.MndtRltdInf.DtOfSgntr = *sepaMandateDate
		txEntry.Dbtr.Nm = sanitizeDATEVText(custName, 70)
		txEntry.DbtrAcct.Id.IBAN = cleanIBAN
		txEntry.RmtInf.Ustrd = sanitizeDATEVText("Rechnung "+number, 140)
		txs = append(txs, txEntry)
		totalCents += openCents
	}

	ctrlSum := fmt.Sprintf("%d.%02d", totalCents/100, totalCents%100)
	msgID := "MANDUO-SEPA-" + now.UTC().Format("20060102150405")
	var doc pain008Document
	doc.Xmlns = "urn:iso:std:iso:20022:tech:xsd:pain.008.001.08"
	doc.Initn.GrpHdr.MsgId = msgID
	doc.Initn.GrpHdr.CreDtTm = now.UTC().Format(time.RFC3339)
	doc.Initn.GrpHdr.NbOfTxs = len(txs)
	doc.Initn.GrpHdr.CtrlSum = ctrlSum
	doc.Initn.GrpHdr.InitgPty.Nm = sanitizeDATEVText(profile.Name, 70)

	p := &doc.Initn.PmtInf
	p.PmtInfId = msgID + "-1"
	p.PmtMtd = "DD"
	p.NbOfTxs = len(txs)
	p.CtrlSum = ctrlSum
	p.PmtTpInf.SvcLvl.Cd = "SEPA"
	p.PmtTpInf.LclInstrm.Cd = "CORE"
	p.PmtTpInf.SeqTp = "RCUR"
	p.ReqdColltnDt = in.CollectionDate
	p.Cdtr.Nm = sanitizeDATEVText(profile.Name, 70)
	p.CdtrAcct.Id.IBAN = profile.IBAN
	p.CdtrSchmeId.Id.PrvtId.Othr.Id = creditorID
	p.CdtrSchmeId.Id.PrvtId.Othr.SchmeNm.Prtry = "SEPA"
	p.DrctDbtTxInf = txs

	xmlBody, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", nil, err
	}
	out := append([]byte(xml.Header), xmlBody...)
	out = append(out, '\n')
	if err := database.Audit(ctx, tx, a, "sepa.exported", "tenant", a.TenantID); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("sepa-pain008-%s.xml", in.CollectionDate), out, nil
}

type SEPAMandate struct {
	IBAN        string  `json:"iban"`
	BIC         string  `json:"bic"`
	MandateRef  string  `json:"mandateRef"`
	MandateDate *string `json:"mandateDate"`
}

// SetCustomerSEPAMandate speichert oder aktualisiert das SEPA-Lastschriftmandat eines Kunden.
func SetCustomerSEPAMandate(ctx context.Context, tx pgx.Tx, a database.Actor, customerID uuid.UUID, in SEPAMandate) (SEPAMandate, error) {
	if _, err := customers.Get(ctx, tx, a, customerID); err != nil {
		return SEPAMandate{}, err
	}
	v := customers.ValidationError{}
	in.IBAN = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(in.IBAN), " ", ""))
	in.BIC = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(in.BIC), " ", ""))
	in.MandateRef = strings.TrimSpace(in.MandateRef)
	if !validIBAN(in.IBAN) {
		v["iban"] = "Gib eine gültige SEPA-IBAN an."
	}
	if in.MandateRef == "" || len(in.MandateRef) > 35 {
		v["mandateRef"] = "Mandatsreferenz erforderlich (max. 35 Zeichen)."
	}
	if in.MandateDate == nil || *in.MandateDate == "" {
		v["mandateDate"] = "Mandatsdatum erforderlich."
	} else if d, err := time.Parse(time.DateOnly, *in.MandateDate); err != nil || d.Year() == 0 {
		v["mandateDate"] = "Ungültiges Mandatsdatum."
	}
	if len(v) > 0 {
		return SEPAMandate{}, v
	}
	_, err := tx.Exec(ctx, `
UPDATE customers
SET sepa_iban = $3, sepa_bic = $4, sepa_mandate_ref = $5, sepa_mandate_date = $6::date
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, customerID, in.IBAN, in.BIC, in.MandateRef, *in.MandateDate)
	if err != nil {
		return SEPAMandate{}, err
	}
	if err := database.Audit(ctx, tx, a, "customer.sepa_mandate_updated", "customer", customerID); err != nil {
		return SEPAMandate{}, err
	}
	return in, nil
}
