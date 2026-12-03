package outlook

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/analytics"
	"github.com/benouarets-dev/manduo/api/internal/msgraph"
	"github.com/benouarets-dev/manduo/api/internal/printing"
)

// Vorschau aller E-Mails, die Manduo versendet. Erzeugt mit demselben Code wie der Versand
// (TextHTML, withSignature, withLegalFooter, buildMIME):
//
//	MANDUO_MAIL_PREVIEW_DIR=$PWD/../preview go test ./internal/outlook -run TestWriteMailPreviews
//
// Die Anschreiben entsprechen der Vorbelegung im Absenden-Dialog (web/lib/document-delivery.ts).

// Beispiel-Signatur mit allen Platzhaltern, wie sie im Signatur-Editor entsteht.
const previewSignature = `<table cellpadding="0" cellspacing="0" style="font-family:Segoe UI,Arial,sans-serif;font-size:13px;color:#1f2937">
<tr><td style="padding-bottom:8px"><strong style="font-size:15px;color:#0052cc">{{firma}}</strong></td></tr>
<tr><td><strong>{{name}}</strong> · {{position}}</td></tr>
<tr><td>Telefon {{telefon}} · <a href="mailto:{{email}}" style="color:#0052cc">{{email}}</a></td></tr>
<tr><td style="padding-top:8px;font-size:11px;color:#6b7280">Musterstraße 1, 12345 Musterstadt · USt-IdNr. DE123456789</td></tr>
</table>`

// Beispiel der rechtlichen Fußzeile des Mandanten; steht unter jeder E-Mail an Kunden.
// Aufgebaut wie die Standard-Fußzeile (defaultLegalFooter).
const previewLegalFooter = `Inhaber/-in: Max Mustermann · <a href="https://benouarets.digital/impressum" style="color:#6b7280">Impressum</a> · ` +
	`<a href="https://benouarets.digital/datenschutz" style="color:#6b7280">Datenschutz</a><br>` +
	`<span style="display:inline-block;max-width:520px;margin-top:8px;font-size:10.5px;line-height:1.55;color:#9ca3af">` +
	confidentialityNotice + `</span>`

var previewProfile = profile{
	name: "Max Mustermann", email: "max.mustermann@benouarets.digital", phone: "+49 9831 123456",
	title: "Projektleitung", company: "Benouarets DigITal",
}

// letter setzt das Anschreiben wie die Vorbelegung im Absenden-Dialog.
func letter(article, ref, date, extra string) string {
	return strings.Join([]string{
		"Sehr geehrte Damen und Herren,",
		"",
		fmt.Sprintf("anbei erhalten Sie %s %s vom %s%s.", article, ref, date, extra),
		"",
		"Bei Fragen sind wir gerne für Sie da.",
		"",
		"Mit freundlichen Grüßen",
		previewProfile.name,
		previewProfile.company,
	}, "\n")
}

type mailPreview struct {
	file, title, group string
	from               msgraph.Recipient
	to                 string
	subject, body      string
	// html ist bereits fertiges HTML (Testmail), sonst wird body umgewandelt.
	html       string
	attachment string
	signature  string
	// internal: Benachrichtigung an Mitarbeiter, ohne rechtliche Fußzeile.
	internal bool
}

// Eine kleine, gültige PDF-Datei als Anhang der .eml-Vorschau.
const previewPDF = "%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n" +
	"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n"

func previews() []mailPreview {
	customer := "buchhaltung@kunde.example"
	accounting := msgraph.Recipient{Name: "Buchhaltung von Benouarets DigITal", Email: "buchhaltung@benouarets.digital"}
	sales := msgraph.Recipient{Name: "Benouarets DigITal", Email: "info@benouarets.digital"}
	support := msgraph.Recipient{Name: "Support von Benouarets DigITal", Email: "support@benouarets.digital"}
	personal := msgraph.Recipient{Name: previewProfile.name, Email: previewProfile.email}

	invoice := func(file, label, number, extra string) mailPreview {
		ref := label + " " + number
		return mailPreview{
			file: file, title: label, group: "Rechnungswesen (Absenden per E-Mail)", from: accounting, to: customer,
			subject: ref, body: letter("unsere", ref, "01.12.2026", extra),
			attachment: label + "-" + number + ".pdf", signature: previewSignature,
		}
	}
	out := []mailPreview{
		invoice("01-rechnung", "Rechnung", "RE-2026-0012", ", zahlbar bis 08.12.2026"),
		invoice("02-gutschrift", "Gutschrift", "RE-2026-0013", ""),
		invoice("03-stornorechnung", "Stornorechnung", "RE-2026-0014", ""),
		invoice("04-abschlagsrechnung", "Abschlagsrechnung", "RE-2026-0015", ", zahlbar bis 15.12.2026"),
		invoice("05-teilrechnung", "Teilrechnung", "RE-2026-0016", ", zahlbar bis 15.12.2026"),
		invoice("06-ratenrechnung", "Ratenrechnung", "RE-2026-0017", ", zahlbar bis 15.12.2026"),
		invoice("07-schlussrechnung", "Schlussrechnung", "RE-2026-0018", ", zahlbar bis 15.12.2026"),
		{
			file: "08-angebot", title: "Angebot", group: "Vertrieb (Absenden per E-Mail)", from: sales, to: customer,
			subject: "Angebot AN-2026-0042", body: letter("unser", "Angebot AN-2026-0042", "01.12.2026", ", gültig bis 31.12.2026"),
			attachment: "Angebot-AN-2026-0042.pdf", signature: previewSignature,
		},
		{
			file: "09-geschaeftsbrief", title: "Geschäftsbrief", group: "Allgemein (Absenden per E-Mail)", from: sales, to: customer,
			subject: "Schreiben 20260001", body: letter("unser", "Schreiben 20260001", "27.11.2026", ""),
			attachment: "Schreiben-20260001.pdf", signature: previewSignature,
		},
		{
			file: "10-rechnung-eigenes-postfach", title: "Rechnung aus dem eigenen Postfach", group: "Persönliches Postfach",
			from: personal, to: customer, subject: "Rechnung RE-2026-0012",
			body:       letter("unsere", "Rechnung RE-2026-0012", "01.12.2026", ", zahlbar bis 08.12.2026"),
			attachment: "Rechnung-RE-2026-0012.pdf", signature: previewSignature,
		},
	}
	for _, t := range []struct {
		file, title, group string
		from               msgraph.Recipient
	}{
		{"11-testmail-bereich", "Testmail eines Bereichs-Postfachs", "Testmails", support},
		{"12-testmail-persoenlich", "Testmail des eigenen Postfachs", "Testmails", personal},
	} {
		m := testMessage(previewProfile.email, t.from.Email, uuid.Nil)
		out = append(out, mailPreview{
			file: t.file, title: t.title, group: t.group, from: t.from, to: previewProfile.email,
			subject: m.Subject, html: m.HTML, signature: previewSignature,
		})
	}
	// Benachrichtigungen an Mitarbeiter, die sie in der Glocke per E-Mail eingestellt haben. Der Inhalt
	// wird mit NotificationHTML gebaut wie im Versand; Link-Ziel ist MANDUO_WEB_URL.
	const webURL = "https://app.manduo.example"
	staff := msgraph.Recipient{Name: previewProfile.name, Email: previewProfile.email}
	for _, n := range []struct{ file, title, subject, body, href string }{
		{"13-ticket-aus-email", "Neues Ticket aus E-Mail", "Neues Ticket aus E-Mail: Drucker druckt nicht mehr",
			"Von Erika Muster an support@benouarets.digital", "/tickets/01a20000-0000-7000-8000-000000000001"},
		{"14-zahlung-eingegangen", "Zahlung eingegangen", "Zahlung eingegangen: RE-2026-0012",
			"HMA Bau GmbH hat 803,25 € bezahlt.", "/invoices/01a20000-0000-7000-8000-000000000002"},
		{"15-rechnung-ueberfaellig", "Rechnung überfällig", "Rechnung überfällig: RE-2026-0010",
			"HMA Bau GmbH: 450,00 € offen, fällig seit 24.11.2026.", "/invoices/01a20000-0000-7000-8000-000000000003"},
		{"16-kuendigungsfrist", "Kündigungsfrist läuft ab", "Kündigungsfrist läuft ab: Wartungsvertrag",
			"Wartungsvertrag (HMA Bau GmbH) ist bis 30.09.2026 kündbar, sonst verlängert er sich um 12 Monate bis 31.12.2027.",
			"/documents/01a20000-0000-7000-8000-000000000004"},
		{"17-website-offline", "Website nicht erreichbar", "Website nicht erreichbar: Firmenwebsite",
			"hma-bau.de: Zeitüberschreitung nach 15 Sekunden.", "/websites"},
		{"18-postfach-fast-voll", "Postfach fast voll", "Postfach fast voll: info@hma-bau.de",
			"92 % belegt (942 von 1024 MB). Bitte Speicher erweitern oder aufräumen.", "/mail/mailboxes"},
	} {
		out = append(out, mailPreview{
			file: n.file, title: n.title, group: "Benachrichtigungen an Mitarbeiter (per E-Mail, wenn eingestellt)",
			from: sales, to: staff.Email, subject: n.subject, html: NotificationHTML(n.body, webURL+n.href),
			signature: previewSignature, internal: true,
		})
	}

	// Hinweise an Kunden, über das allgemeine Postfach.
	credit := printing.LowCreditMail("HMA Bau GmbH", customer, 380)
	out = append(out, mailPreview{
		file: "19-druckguthaben-niedrig", title: "Druckguthaben fast aufgebraucht", group: "Hinweise an Kunden",
		from: sales, to: credit.Email, subject: credit.Subject, body: credit.Text, signature: previewSignature,
	})
	report := analytics.Summary{
		Visitors: 1284, Pageviews: 3967, BounceRatePercent: 41, AvgDurationSec: 134,
		TopPages: []analytics.MetricBucket{{Label: "/", Count: 1520}, {Label: "/leistungen", Count: 612},
			{Label: "/kontakt", Count: 288}, {Label: "/referenzen", Count: 201}, {Label: "/impressum", Count: 54}},
		TopReferrers: []analytics.MetricBucket{{Label: "google.com", Count: 704}, {Label: "Direkt", Count: 391},
			{Label: "linkedin.com", Count: 87}},
	}
	out = append(out, mailPreview{
		file: "20-website-wochenbericht", title: "Website-Wochenbericht", group: "Hinweise an Kunden",
		from: sales, to: customer, subject: "Wochenbericht Firmenwebsite – KW 48",
		body: analytics.ReportText("Firmenwebsite", "hma-bau.de", 48, report), signature: previewSignature,
	})
	return out
}

func TestWriteMailPreviews(t *testing.T) {
	dir := os.Getenv("MANDUO_MAIL_PREVIEW_DIR")
	if dir == "" {
		t.Skip("MANDUO_MAIL_PREVIEW_DIR is not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 9, 30, 0, 0, time.FixedZone("CET", 3600))
	var index strings.Builder
	group := ""
	for _, p := range previews() {
		body := p.html
		if body == "" {
			body = TextHTML(p.body)
		}
		body = withSignature(body, p.signature, previewProfile)
		if !p.internal {
			body = withLegalFooter(body, previewLegalFooter)
		}
		msg := msgraph.Message{Subject: p.subject, HTML: body, To: []msgraph.Recipient{{Email: p.to}}}
		if p.attachment != "" {
			msg.Attachments = []msgraph.Attachment{{Name: p.attachment, ContentType: "application/pdf", Content: []byte(previewPDF)}}
		}
		eml := buildMIME(p.from, msg, "<preview-"+p.file+".manduo@benouarets.digital>", "", "", now)
		if err := os.WriteFile(filepath.Join(dir, p.file+".eml"), eml, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p.file+".html"), []byte(previewPage(p, body, now)), 0o644); err != nil {
			t.Fatal(err)
		}
		if p.group != group {
			if group != "" {
				index.WriteString("</ul>\n")
			}
			group = p.group
			index.WriteString("<h2>" + html.EscapeString(group) + "</h2>\n<ul>\n")
		}
		fmt.Fprintf(&index, `<li><a href="%s.html">%s</a> <span>%s · <a href="%s.eml">.eml</a></span></li>`+"\n",
			p.file, html.EscapeString(p.title), html.EscapeString(p.subject), p.file)
	}
	index.WriteString("</ul>\n")
	page := `<!doctype html><html lang="de"><head><meta charset="utf-8"><title>Manduo · E-Mail-Vorschau</title>` + previewStyle + `</head><body><main>
<h1>E-Mail-Vorschau</h1>
<p class="hint">Alle E-Mails, die Manduo über Outlook versendet: Belege, Testmails, Benachrichtigungen an Mitarbeiter (etwa zu neuen Tickets) und Hinweise an Kunden, mit Beispieldaten und einer Beispiel-Signatur. Die HTML-Ansicht zeigt Kopf und Inhalt, die .eml-Datei ist die exakte MIME-Nachricht samt Anhang und lässt sich in Apple Mail oder Outlook öffnen. Neu erzeugen: <code>cd api &amp;&amp; MANDUO_MAIL_PREVIEW_DIR=$PWD/../preview go test ./internal/outlook -run TestWriteMailPreviews</code></p>
` + index.String() + `</main></body></html>`
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
}

const previewStyle = `<style>
body{margin:0;background:#f4f5f7;font-family:system-ui,-apple-system,Segoe UI,sans-serif;color:#111827}
main{max-width:760px;margin:32px auto;padding:0 16px}
h1{font-size:22px;margin:0 0 8px} h2{font-size:15px;margin:28px 0 8px;color:#374151}
.hint{color:#4b5563;font-size:14px;line-height:1.5} code{font-size:12px;background:#e5e7eb;padding:1px 4px;border-radius:4px}
ul{list-style:none;padding:0;margin:0;background:#fff;border:1px solid #e5e7eb;border-radius:10px}
li{padding:10px 14px;border-top:1px solid #f0f1f3;font-size:14px} li:first-child{border-top:0}
li span{color:#6b7280;font-size:13px;margin-left:6px} a{color:#0052cc;text-decoration:none} a:hover{text-decoration:underline}
.mail{background:#fff;border:1px solid #e5e7eb;border-radius:12px;overflow:hidden}
.head{padding:16px 20px;border-bottom:1px solid #e5e7eb;font-size:13px}
.head h1{font-size:18px;margin:0 0 10px}
.head dl{display:grid;grid-template-columns:90px 1fr;gap:4px 12px;margin:0} .head dt{color:#6b7280}
.att{display:inline-block;margin-top:10px;padding:4px 8px;border:1px solid #e5e7eb;border-radius:6px;font-size:12px}
.content{padding:20px}
.back{display:inline-block;margin-bottom:12px;font-size:13px}
</style>`

func previewPage(p mailPreview, body string, at time.Time) string {
	att := ""
	if p.attachment != "" {
		att = `<div class="att">📎 ` + html.EscapeString(p.attachment) + `</div>`
	}
	from := html.EscapeString(p.from.Name) + " &lt;" + html.EscapeString(p.from.Email) + "&gt;"
	return `<!doctype html><html lang="de"><head><meta charset="utf-8"><title>` + html.EscapeString(p.title) + ` · E-Mail-Vorschau</title>` +
		previewStyle + `</head><body><main>
<a class="back" href="index.html">← Alle E-Mails</a>
<div class="mail"><div class="head"><h1>` + html.EscapeString(p.subject) + `</h1><dl>
<dt>Von</dt><dd>` + from + `</dd>
<dt>An</dt><dd>` + html.EscapeString(p.to) + `</dd>
<dt>Datum</dt><dd>` + at.Format("02.01.2006, 15:04") + `</dd>
<dt>Art</dt><dd>` + html.EscapeString(p.title) + ` · ` + html.EscapeString(p.group) + `</dd>
</dl>` + att + `</div><div class="content">` + body + `</div></div>
<p class="hint"><a href="` + p.file + `.eml">Als .eml öffnen</a></p>
</main></body></html>`
}
