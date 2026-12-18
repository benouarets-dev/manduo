import type { StudioInfoTopic } from "@/components/documents/document-studio-dialog"

export type ContractPreset = {
  id: string
  label: string
  title: string
  subtitle: string
  body: string
}

export const CONTRACT_PRESETS: ContractPreset[] = [
  {
    id: "recurring",
    label: "Wiederkehrende Dienstleistungen",
    title: "Vertrag über wiederkehrende Dienstleistungen",
    subtitle: "",
    body: `<p>§1 Vertragsgegenstand</p>
<p>Der {{rolle_anbieter}} erbringt für den {{rolle_kunde}} fortlaufende Dienstleistungen im Bereich Website-Betreuung, technische Wartung und digitaler Infrastruktur.</p>
<p>Mögliche Leistungen sind insbesondere:</p>
<ul><li>Technische Betreuung der Website</li><li>Deployment neuer Versionen</li><li>Überwachung der Erreichbarkeit (Monitoring)</li><li>Unterstützung bei DNS-Konfiguration</li><li>SSL-Zertifikatsverwaltung</li><li>Sicherheits- und Softwareupdates</li><li>Technische Beratung</li></ul>
<p>§2 Vergütung</p>
<p>Die jährliche Vergütung beträgt, falls nicht in einem vorherigen Angebot anders vereinbart:</p>
<p style="text-align: center"><strong>800 EUR</strong> pro Jahr</p>
<p>Die Abrechnung erfolgt jährlich im Voraus. Rechnungen sind innerhalb von 14 Tagen ohne Abzug zahlbar.</p>
<p>§3 Vertragslaufzeit und Kündigung</p>
<p>Der Vertrag beginnt am {{vertragsbeginn}} und wird auf unbestimmte Zeit geschlossen. Er kann von beiden Parteien mit einer Frist von 14 Tagen vor Vertragsende gekündigt werden. Das Recht zur außerordentlichen Kündigung aus wichtigem Grund bleibt unberührt.</p>
<p>§4 Verfügbarkeit und Drittanbieter</p>
<p>Der {{rolle_anbieter}} übernimmt keine Gewähr für die Verfügbarkeit von Leistungen Dritter, insbesondere von:</p>
<ul><li>Hosting-Anbietern</li><li>Domain-Registraren</li><li>DNS-Dienstleistern</li><li>CDN-Anbietern</li></ul>
<p>§5 Datenschutz</p>
<p>Soweit für die Leistungserbringung erforderlich, verarbeitet der {{rolle_anbieter}} personenbezogene Daten ausschließlich im Rahmen der geltenden Datenschutzgesetze. Sofern gesetzlich erforderlich, schließen die Parteien einen gesonderten Auftragsverarbeitungsvertrag.</p>
<p>§6 Schlussbestimmungen</p>
<p>Änderungen und Ergänzungen dieses Vertrages bedürfen der Textform.</p>
<p>Sollten einzelne Bestimmungen dieses Vertrages unwirksam sein oder werden, bleibt die Wirksamkeit der übrigen Bestimmungen unberührt.</p>
<p>Es gilt das Recht der Bundesrepublik Deutschland.</p>`,
  },
  {
    id: "service",
    label: "Dienstleistungsvertrag",
    title: "Dienstleistungsvertrag",
    subtitle:
      "Vereinbarung über fortlaufende Beratungs- und IT-Dienstleistungen",
    body: `<p><strong>§ 1 Vertragsgegenstand</strong></p>
<p>Der {{rolle_anbieter}} erbringt für den {{rolle_kunde}} die nachfolgend beschriebenen Dienstleistungen nach aktuellem Stand der Technik.</p>
<p><strong>§ 2 Leistungsumfang &amp; Mitwirkung</strong></p>
<ul><li>Laufende Betreuung, Beratung und Umsetzung gemäß Einzelabsprache</li><li>Bereitstellung erforderlicher Zugänge und Ansprechpartner durch den Auftraggeber</li></ul>
<p><strong>§ 3 Vergütung &amp; Zahlungsbedingungen</strong></p>
<p>Die Vergütung erfolgt gemäß gültiger Preisliste bzw. Einzelangebot zuzüglich der gesetzlichen Umsatzsteuer. Rechnungen sind innerhalb von 14 Tagen nach Erhalt ohne Abzug fällig.</p>
<p><strong>§ 4 Laufzeit &amp; Kündigung</strong></p>
<p>Dieser Vertrag beginnt am vereinbarten Startdatum und läuft auf unbestimmte Zeit. Er kann von beiden Parteien mit einer Frist von einem Monat zum Monatsende in Textform gekündigt werden.</p>
<p><strong>§ 5 Vertraulichkeit &amp; Datenschutz</strong></p>
<p>Beide Vertragsparteien verpflichten sich, sämtliche im Rahmen der Zusammenarbeit bekannt gewordenen Geschäfts- und Betriebsgeheimnisse streng vertraulich zu behandeln und die geltenden Bestimmungen der DSGVO einzuhalten.</p>
<p><strong>§ 6 Schlussbestimmungen</strong></p>
<p>Änderungen und Ergänzungen dieses Vertrags bedürfen der Textform. Es gilt das Recht der Bundesrepublik Deutschland. Sollten einzelne Bestimmungen unwirksam sein, bleibt die Wirksamkeit der übrigen Bestimmungen unberührt.</p>`,
  },
  {
    id: "project",
    label: "Werk- / Projektvertrag",
    title: "Projekt- und Werkvertrag",
    subtitle: "Umsetzung eines definierten Projekts mit Abnahme",
    body: `<p><strong>§ 1 Projektgegenstand</strong></p>
<p>Der Auftragnehmer erstellt für {{kunde}} das im beigefügten Angebot bzw. Leistungsbeschreibung definierte Werk.</p>
<p><strong>§ 2 Zeitplan &amp; Abnahme</strong></p>
<p>Nach Fertigstellung stellt der Auftragnehmer das Ergebnis zur Prüfung bereit. Der Auftraggeber erklärt die Abnahme innerhalb von 10 Werktagen oder meldet etwaige wesentliche Mängel schriftlich.</p>
<p><strong>§ 3 Vergütung &amp; Abschläge</strong></p>
<p>Die vereinbarte Projektvergütung wird anteilig bei Projektstart (50 %) sowie nach erfolgreicher Abnahme (50 %) in Rechnung gestellt.</p>
<p><strong>§ 4 Nutzungsrechte</strong></p>
<p>Mit vollständiger Bezahlung der vereinbarten Vergütung erhält der Auftraggeber die zeitlich und räumlich unbeschränkten einfachen Nutzungsrechte an den individuell erstellten Arbeitsergebnissen.</p>
<p><strong>§ 5 Schlussbestimmungen</strong></p>
<p>Es gilt deutsches Recht. Nebenabreden bedürfen der Textform.</p>`,
  },
  {
    id: "nda",
    label: "Geheimhaltungsvereinbarung (NDA)",
    title: "Geheimhaltungsvereinbarung (NDA)",
    subtitle: "Vereinbarung zum Schutz vertraulicher Informationen",
    body: `<p><strong>§ 1 Zweck der Vereinbarung</strong></p>
<p>Die Parteien ({{anbieter}} und {{kunde}}) beabsichtigen eine geschäftliche Zusammenarbeit und tauschen hierzu vertrauliche Informationen aus.</p>
<p><strong>§ 2 Vertrauliche Informationen</strong></p>
<p>Als vertraulich gelten sämtliche technischen, wirtschaftlichen, geschäftlichen oder personenbezogenen Informationen, Dokumente, Zugangsdaten und Konzepte, die einer Partei im Rahmen der Zusammenarbeit zugänglich gemacht werden.</p>
<p><strong>§ 3 Geheimhaltungspflicht</strong></p>
<ul><li>Vertrauliche Informationen dürfen ausschließlich für den vereinbarten Zweck genutzt werden.</li><li>Eine Weitergabe an Dritte ist ohne vorherige Zustimmung in Textform untersagt.</li><li>Die Informationen sind durch angemessene technische und organisatorische Maßnahmen zu schützen.</li></ul>
<p><strong>§ 4 Laufzeit</strong></p>
<p>Die Verpflichtung zur Geheimhaltung gilt ab Unterzeichnung und besteht für drei Jahre nach Beendigung der Zusammenarbeit fort.</p>`,
  },
  {
    id: "avv",
    label: "Auftragsverarbeitung (AVV / Art. 28 DSGVO)",
    title: "Vertrag zur Auftragsverarbeitung (AVV)",
    subtitle: "Gemäß Art. 28 Datenschutz-Grundverordnung (DSGVO)",
    body: `<p><strong>§ 1 Gegenstand &amp; Dauer</strong></p>
<p>Dieser Vertrag konkretisiert die datenschutzrechtlichen Rechte und Pflichten zwischen {{kunde}} (Verantwortlicher) und {{anbieter}} (Auftragsverarbeiter) im Zusammenhang mit dem Hauptvertrag ({{vertragsnummer}}).</p>
<p><strong>§ 2 Art und Zweck der Verarbeitung</strong></p>
<p>Verarbeitet werden Kommunikations-, Kontakt- und Projektdaten ausschließlich im Rahmen dokumentierter Weisungen des Verantwortlichen.</p>
<p><strong>§ 3 Technische und organisatorische Maßnahmen (TOM)</strong></p>
<p>Der Auftragsverarbeiter gewährleistet ein dem Risiko angemessenes Schutzniveau gemäß Art. 32 DSGVO (insbesondere Verschlüsselung, Zugriffsbeschränkungen, regelmäßige Sicherungen).</p>
<p><strong>§ 4 Unterauftragsverarbeiter &amp; Löschung</strong></p>
<p>Nach Beendigung der Leistungen werden alle im Auftrag verarbeiteten personenbezogenen Daten nach Wahl des Verantwortlichen zurückgegeben oder datenschutzkonform gelöscht, sofern keine gesetzliche Aufbewahrungspflicht besteht.</p>`,
  },
  {
    id: "sla",
    label: "Wartungs- & SLA-Vertrag",
    title: "Wartungs- und Service-Level-Vertrag",
    subtitle: "Laufende Wartung, Updates und garantierte Reaktionszeiten",
    body: `<p><strong>§ 1 Vertragsgegenstand</strong></p>
<p>{{anbieter}} übernimmt die technische Wartung, Sicherheitsupdates sowie den Support der vereinbarten Systeme für {{kunde}}.</p>
<p><strong>§ 2 Servicezeiten &amp; Reaktionszeiten</strong></p>
<ul><li>Reguläre Servicezeiten: Montag bis Freitag, 09:00 – 17:00 Uhr (außer gesetzliche Feiertage).</li><li>Kritische Störungen (Totalausfall): Reaktionszeit innerhalb von 4 Stunden.</li><li>Normale Anfragen: Reaktionszeit innerhalb eines Werktags.</li></ul>
<p><strong>§ 3 Monatliche Pauschale &amp; Laufzeit</strong></p>
<p>Die Abrechnung erfolgt monatlich im Voraus. Der Vertrag verlängert sich automatisch um jeweils einen weiteren Monat, sofern er nicht 14 Tage vor Ablauf gekündigt wird.</p>`,
  },
]

export const contractInfoTopics: StudioInfoTopic[] = [
  {
    title: "Direkt im DIN-A4-Format (Arial) schreiben",
    body: "Der Vertrag wird exakt im gezeigten DIN-A4-Layout in Arial mit deinem Firmenlogo und Briefbogen-Footer als PDF gespeichert.",
  },
  {
    title: "Versionierung & spätere Bearbeitung",
    body: "Jede gespeicherte Änderung eines in Manduo geschriebenen Vertrags erzeugt automatisch eine neue Version (v2, v3, …), während ältere Fassungen revisionssicher erhalten bleiben.",
  },
  {
    title: "Elektronische Signatur",
    body: "Wenn ein Kunde verknüpft ist und „Zum Signieren vorbereiten“ aktiv ist, platziert Manduo die Unterschriftsfelder automatisch passend zum Unterschriftenblock.",
  },
]

export function todayISO(): string {
  const now = new Date()
  const y = now.getFullYear()
  const m = String(now.getMonth() + 1).padStart(2, "0")
  const d = String(now.getDate()).padStart(2, "0")
  return `${y}-${m}-${d}`
}
