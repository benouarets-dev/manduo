# Spike: Eigene Portal-Domains (Automatisierung, Zertifikate, Skalierung)

> Stand: 2026-11-25 · Bezug: [PLAN.md §6–§7](../../PLAN.md), [ROADMAP.md](../../ROADMAP.md) (M0, M9)

## 1. Zielsetzung

Mandanten sollen ihr Kundenportal neben `<slug>.manduo.app` auch unter einer eigenen Domain betreiben können (z. B. `portal.hma-bau.de`), ohne geteilte Cookies, ohne manuelle Zertifikatspflege und ohne Risiko von Domain-Takeover.

## 2. Host-Architektur

| Host | Zweck | Zertifikat |
|---|---|---|
| `manduo.app` | Mandantenverwaltung | ACME HTTP-01 / DNS-01 |
| `*.manduo.app` | Mandantenportale per Subdomain | Wildcard-Zertifikat via DNS-01 (`opngw` M4) |
| `id.manduo.app` | Zentraler OIDC-Anmeldehost (`opngw`) | Einzelzertifikat |
| `cdn.manduo.app` | Separate Download-Origin ohne Manduo-Sitzung | Einzelzertifikat |
| `<custom-domain>` | Eigene Mandanten-Domain (z. B. `portal.kunde.de`) | On-Demand / automatisiertes ACME-Zertifikat je verifiziertem Host |

### Subdomain vs. Apex-Domain

- **Empfohlener Standard (CNAME)**: Mandant legt `portal.kunde.de CNAME portals.manduo.app` an. Änderungen an Edge-IPs wirken automatisch ohne Kundenaktion.
- **Apex-Domains (`kunde.de`)**: Klassisches DNS erlaubt kein CNAME am Zone-Apex. Unterstützung über DNS-Anbieter mit `ALIAS`/`ANAME`/CNAME-Flattening oder dedizierte statische Anycast-/Edge-IPs (A/AAAA). Zum Pilotstart wird explizit **Subdomain per CNAME** empfohlen; Apex-Domains bleiben dokumentierte Option.

## 3. Lebenszyklus und Verifikation

```mermaid
stateDiagram-v2
    [*] --> pending_txt: Mandant trägt Host ein
    pending_txt --> pending_dns: TXT-Token bestätigt
    pending_dns --> provisioning_tls: CNAME/A zeigt auf Edge
    provisioning_tls --> active: TLS-Zertifikat ausgestellt
    active --> degraded: Nachprüfung fehlgeschlagen
    degraded --> active: Nachprüfung erfolgreich
    degraded --> disabled: Karenzzeit abgelaufen (7 Tage)
    active --> disabled: Mandant entfernt Domain
```

1. **Eintragung & Sperrliste**: Normalisierung (IDNA/Punycode, Kleinbuchstaben), Ablehnung von `*.manduo.app`, IP-Adressen, privaten TLD-Zonen und bereits vergebenen Hosts.
2. **Eigentumsprüfung (TXT)**: Manduo erzeugt ein kryptografisches Token (`manduo-verify=<random>`), das unter `_manduo.<host>` abgefragt wird. Erst nach erfolgreicher TXT-Prüfung darf die Domain einem Mandanten zugeordnet werden (verhindert Pre-Claiming/Takeover).
3. **DNS-Routing-Prüfung**: Prüfung, ob `<host>` auf `portals.manduo.app` (CNAME) bzw. die produktiven Edge-IPs auflöst.
4. **Zertifikatsausstellung (TLS)**:
   - Nach bestandener TXT- und DNS-Prüfung registriert ein Hintergrundjob (`jobs.Worker`, Migration `00033`) den Host über die `opngw`-Control-API bzw. schaltet den Host für automatische ACME HTTP-01-Ausstellung frei.
   - Ohne Eintrag in `tenant_domains` mit `status IN ('provisioning_tls', 'active')` lehnt der Edge-Proxy TLS-Handshakes / ACME-Anforderungen ab (Schutz vor ACME-Rate-Limit-Missbrauch).
5. **Regelmäßige Nachprüfung**: Periodischer Job prüft DNS und Zertifikatsstatus (alle 24 h). Bei dauerhaftem DNS-Verlust wird die Domain nach Karenzzeit deaktiviert; bei manuellem Entfernen durch den Mandanten **sofort**.

## 4. Host → Mandant und Login-Übergabe

- **Host-Auflösung**: Next.js löst den eingehenden `Host`-Header (nach `opngw`-Proxy) gegen verifizierte Einträge auf. Unbekannte oder nicht aktive Hosts erhalten sofort HTTP `404`/`421` ohne Weiterleitung.
- **Zentrale Anmeldung (`id.manduo.app`)**:
  - Die OIDC-Anmeldung erfolgt zentral über `id.manduo.app` (vermeidet hunderte dynamische OIDC-Redirect-URIs bei externen IdPs).
  - Nach erfolgreicher Authentifizierung stellt Manduo einen einmaligen, 60 Sekunden gültigen Übergabecode aus, der an Ziel-Host und Browser-Kontext gebunden ist (bereits in [HANDOFF.md](../../HANDOFF.md) für lokale Portalhosts implementiert und getestet).
  - Die eigene Domain setzt ausschließlich ein Host-only-Cookie (`__Host-manduo-session`, kein `Domain`-Attribut). Sitzungen werden niemals zwischen Subdomains oder eigenen Domains geteilt.

## 5. Skalierung und Limits

| Aspekt | Einschätzung bis ~1.000 Mandanten | Maßnahme ab >1.000 Domains |
|---|---|---|
| Let's Encrypt Rate Limits | 300 neue Orders / 3 h pro Account, 50 Zertifikate / Woche pro registrierbarer Domain (je Kunde eigene Domain → unkritisch) | Queueing über `outbox_jobs` mit Rate-Limit und Multi-ACME-Fallback (ZeroSSL) |
| Host-Lookup | Indizierte PostgreSQL-Abfrage (`UNIQUE (host)`) + kurzer In-Memory-Cache (30–60 s) | Invalidierung bei Domain-Änderung |
| Zertifikatsspeicher | Zentrale Verwaltung in `opngw` | Verteilter Zertifikatsspeicher in `opngw` Cluster |

## 6. Ergebnis des Spikes

- **Technischer Weg steht fest**: CNAME-Subdomains + TXT-Verifikation + `opngw`-TLS-Terminierung + zentraler Login über `id.manduo.app` mit einmaligem hostgebundenem Übergabecode.
- **Umsetzung in M9**:
  1. Produktive Basis-Domains registrieren und delegieren (`manduo.app`, `id.manduo.app`, `cdn.manduo.app`).
  2. `tenant_domains`-Tabelle mit RLS, Verifikations-Workflow (UI + API) und `jobs.Worker`-Prüfjob ergänzen.
  3. Produktive End-to-End-Abnahme von Einladung, Anmeldung, Übergabe und Abmeldung auf Subdomain und eigener HTTPS-Domain.
