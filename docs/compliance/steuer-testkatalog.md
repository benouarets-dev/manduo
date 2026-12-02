# Steuer-Testkatalog (§ 5 PLAN.md · M0 / M5)

> **Stand:** 2026-11-26 · **Automatisierte Prüfsuite:** `api/internal/httpapi/tax_catalog_test.go` (`TestM5SteuerTestkatalog`)
>
> **Zweck:** Referenzkatalog aus definierten Eingaben und erwarteten Cent-Werten sowie E-Rechnungs-Strukturen zur fachlichen Abnahme durch die Steuerberatung (Qualitätstor PLAN §5).

---

## Übersicht der automatisierten Testfälle

| ID | Steuerfall | Rechtsgrundlage | Eingabe (Netto / Satz) | Erwartet (Netto / USt / Brutto) | E-Rechnung (UBL / CII) | Automatisierter Test |
|---|---|---|---|---|---|---|
| **TK-01** | Regelbesteuerung 19 % (Inland B2B) | §§ 14, 12 Abs. 1 UStG | 1.000,00 € @ 19 % | 1.000,00 € / 190,00 € / 1.190,00 € | Typ `380`, Kategorie `S`, `19.00` | `TestM5SteuerTestkatalog/TK-01` |
| **TK-02** | Gemischte Steuersätze 19 % + 7 % + 0 % (Rundung je Steuersatz) | § 12 Abs. 1 & 2 UStG, EN 16931 | 3 × 33,33 € (19 %) + 2 × 14,29 € (7 %) + 1 × 50,00 € (0 %) | 178,57 € / 21,00 € / 199,57 € | 3 Steuer-Subtotals (`S 19`, `S 7`, `Z 0`) | `TestM5SteuerTestkatalog/TK-02` |
| **TK-03** | Kleinbetragsrechnung ≤ 250 € brutto | § 33 UStDV | 150,00 € @ 19 % | 150,00 € / 28,50 € / 178,50 € | Typ `380`, Brutto 178,50 € | `TestM5SteuerTestkatalog/TK-03` |
| **TK-04** | Kleinunternehmer (§ 19 UStG) unter Grenze | § 19 Abs. 1 UStG (2025/2026) | 500,00 € (`small_business`) | 500,00 € / 0,00 € / 500,00 € | Kategorie `E`, § 19-Hinweis | `TestM5SteuerTestkatalog/TK-04` |
| **TK-05** | Kleinunternehmer-Grenze 100.000 € im laufenden Jahr überschritten → automatische Umstellung | § 19 Abs. 1 UStG (Fassung ab 01.01.2025) | 100.001,00 € im laufenden Jahr | Sofortige Regelbesteuerung 19 %: 100.001,00 € / 19.000,19 € / 119.001,19 € | Kategorie `S`, Audit `billing.tax_regime_auto_switched` | `TestM5SteuerTestkatalog/TK-05` |
| **TK-06** | Reverse Charge (Inland § 13b UStG / Bauleistung) | § 13b UStG | 2.500,00 € (`reverse_charge`) | 2.500,00 € / 0,00 € / 2.500,00 € | Kategorie `AE`, Reverse-Charge-Vermerk | `TestM5SteuerTestkatalog/TK-06` |
| **TK-07** | Innergemeinschaftliche B2B-Leistung (EU mit USt-IdNr.) | § 3a Abs. 2 / § 13b UStG | 4.000,00 € (`eu_b2b`, ATU-Kunde) | 4.000,00 € / 0,00 € / 4.000,00 € | Kategorie `AE`, EU-USt-IdNr. | `TestM5SteuerTestkatalog/TK-07` |
| **TK-08** | Gutschrift / Rechnungskorrektur mit Rechnungsbezug | § 14 Abs. 2 S. 2 UStG, EN 16931 BR-27 | 200,00 € @ 19 % auf TK-01 | 200,00 € / 38,00 € / 238,00 € | `<cn:CreditNote>` Typ `381`, `cac:BillingReference` | `TestM5SteuerTestkatalog/TK-08` |
| **TK-09** | Stornorechnung einer ausgestellten Rechnung | GoBD / § 14c UStG | Vollstorno TK-01 | 1.000,00 € / 190,00 € / 1.190,00 € (`ST-...`) | `<cn:CreditNote>` Typ `381`, Bezug auf Original | `TestM5SteuerTestkatalog/TK-09` |
| **TK-10** | Bau-Schlussrechnung mit Bauabzugsteuer (§ 48 EStG 15 %) vs. gültiger § 48b-Freistellungsbescheinigung | §§ 48, 48b EStG | 10.000,00 € @ 19 % Bauleistung | Ohne § 48b: 1.785,00 € Einbehalt (15 % von 11.900,00 €) · Mit § 48b: 0,00 € Einbehalt | Typ `380`, ZUGFeRD PDF/A-3b | `TestM5SteuerTestkatalog/TK-10` |

---

## KoSIT-Validierungsstand (EN 16931 / XRechnung 3.0 / ZUGFeRD 2.3)

- Geprüft mit **KoSIT Validator 1.6.3** (Konfiguration `2026-09-02`):
  - Standardrechnung `380`, Teilrechnung `326`, Abschlagsrechnung `386`, Schlussrechnung `380` (mit `PrepaidAmount`), Gutschrift `381`, Storno `381`, Kleinunternehmer § 19 (`E`), Reverse Charge § 13b (`AE`) – jeweils als **XRechnung 3.0 UBL 2.1** und **ZUGFeRD 2.3 / Factur-X CII (`factur-x.xml`)** aus dem PDF/A-3b extrahiert → `ACCEPTABLE` (Schema `Y`, Schematron `Y`).

## Abnahmeprotokoll Steuerberatung (M0 / M5)

| Prüfpunkt | Status | Prüfer / Kanzlei | Datum / Vermerk |
|---|---|---|---|
| Testfälle TK-01 bis TK-10 fachlich geprüft | ⬜ offen (extern) | | |
| § 19 UStG (25.000 € / 100.000 € ab 2025) bestätigt | ⬜ offen (extern) | | |
| § 48 / § 48b EStG Bauabzugsteuer-Berechnung bestätigt | ⬜ offen (extern) | | |
| GoBD-Prüferexport (`GET /v1/gobd/export`) & Verfahrensdokumentation | ⬜ offen (extern) | | |
