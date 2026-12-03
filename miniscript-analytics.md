# Mini-Skript für Manduo Analytics

Stand: 03.12.2026 · Status: Planung

Ziel: Website-Analytics mit **einer Zeile HTML** einbinden, so wie bei Umami oder Plausible. Das Skript setzt keine Cookies, nutzt keinen Speicher im Browser und ist unter 2 KB groß (gzip).

```html
<script defer src="https://manduo.app/a.js" data-site="mdu_site_…"></script>
```

Das ist alles. Seitenaufrufe, Wechsel in Single-Page-Apps, Verweildauer und eigene Ereignisse werden erfasst. Die Auswertung erscheint unter *Websites → [Website] → Analytics*.

---

## 1. Abgrenzung zum SDK

| | Mini-Skript `a.js` | `@manduo/sdk/web` → `analytics.init()` |
| --- | --- | --- |
| Einbindung | `<script>`-Tag | npm, Build-Schritt |
| Größe | ≤ 2 KB gzip | ca. 12 KB gzip |
| Seitenaufrufe, SPA, Ereignisse | ja | ja |
| Cookie-Banner, Consent-Protokoll | **nein** | ja |
| Session Replay | **nein** | ja |
| Speicher im Browser | keiner | `localStorage` für Consent und Cache |

Das Mini-Skript ist für Websites gedacht, die **cookielos** zählen und dafür keine Einwilligung brauchen. Wer Banner oder Replay will, nimmt das SDK. Beide senden an dieselben Endpunkte, die Daten landen also in derselben Auswertung.

---

## 2. Ausgangslage

Die öffentlichen Endpunkte gibt es schon (`api/internal/httpapi/analytics.go`, `api/internal/analytics/analytics.go`):

- `GET /v1/public/analytics/{siteKey}/config` liefert die Einstellungen, unter anderem `cookielessDefault` und `respectDnt`, plus Banner.
- `POST /v1/public/analytics/{siteKey}/collect` nimmt `CollectInput` entgegen:
  - `eventType`: `pageview` oder `event`
  - `eventName`
  - `path`
  - `referrer`
  - `utmSource`, `utmMedium`, `utmCampaign`
  - `language`
  - `screenWidth`
  - `durationMs`
  - `props`
- Datenschutz auf dem Server:
  - Die IP wird nie gespeichert.
  - Die Sitzung ist ein Hash, der täglich wechselt: `sha256(siteKey | Tag | IP | User-Agent)`, gekürzt auf 16 Byte.
  - Gerät, Browser und Betriebssystem werden aus dem User-Agent abgeleitet, das Land aus `CF-IPCountry`.
- Der Body wird per `json.Unmarshal` gelesen, ohne Prüfung des `Content-Type`. Ein Body als `text/plain` funktioniert also schon. Das ist wichtig, damit `sendBeacon` ohne CORS-Preflight auskommt.

**Was fehlt:** das Skript selbst, seine Auslieferung, der Einbinde-Dialog in der Oberfläche und einige Schutzmaßnahmen auf dem Server (Abschnitt 5).

---

## 3. Das Skript

### 3.1 Optionen über `data-`-Attribute

| Attribut | Standard | Wirkung |
| --- | --- | --- |
| `data-site` | (Pflicht) | Site-Key der Website |
| `data-host` | Herkunft von `src` (`https://manduo.app`) | anderer Host, z. B. ein eigener Proxy unter `https://kunde.de/stats` |
| `data-auto-track` | `true` | `false` schaltet automatische Seitenaufrufe ab, dann nur noch `manduo.track()` |
| `data-domains` | (alle) | Komma-Liste. Nur auf diesen Hostnamen wird gezählt (gegen Staging und localhost). |
| `data-exclude-search` | `false` | Query-String nicht mitsenden (UTM-Werte werden trotzdem ausgelesen) |
| `data-exclude-hash` | `true` | `#…` nicht mitsenden. Mit `false` zählen Hash-Router als eigene Seiten. |
| `data-respect-dnt` | Wert aus der Website-Einstellung | Bei `navigator.doNotTrack === "1"` gar nichts senden |

Die Website-Konfiguration wird **nicht** abgerufen. Das spart eine Anfrage. Ob Do Not Track beachtet wird, entscheidet `data-respect-dnt`. Der Einbinde-Dialog setzt das Attribut passend zur Einstellung der Website.

### 3.2 Ablauf

1. **Start**
   - `document.currentScript` lesen und die Attribute auswerten.
   - Abbrechen bei: fehlendem `data-site`, Hostname nicht in `data-domains`, DNT aktiv (falls gewünscht), `navigator.webdriver`, `localStorage.manduo_ignore === "1"`. Der letzte Punkt ist ein Opt-out für die eigenen Besuche, den man auf der Konsole setzt. Gelesen wird nur, nie geschrieben.
2. **Seitenaufruf**
   - Wird gesendet mit:
     - `path`: `location.pathname`, je nach Option plus Suche oder Hash.
     - `referrer`: nur wenn er von einem anderen Host kommt.
     - UTM-Werte aus `location.search`.
     - `language`: `navigator.language`.
     - `screenWidth`: `screen.width`.
   - Doppelte Aufrufe für denselben Pfad direkt hintereinander werden unterdrückt.
3. **SPA**: `history.pushState` und `history.replaceState` werden umhüllt, dazu kommt ein Listener auf `popstate`. Ändert sich der Pfad, gibt es einen neuen Seitenaufruf, mit dem vorherigen Pfad als Referrer innerhalb der Seite.
4. **Verweildauer**
   - Die Zeit im Vordergrund wird gezählt. `visibilitychange` pausiert die Messung.
   - Bei `pagehide` und vor jedem SPA-Wechsel geht ein `event` mit `eventName: "$duration"` und `durationMs` raus, per `navigator.sendBeacon`.
   - Wie der Server `$duration` verarbeitet, steht in Abschnitt 5, S5.
5. **Eigene Ereignisse**
   - Deklarativ: `<button data-manduo-event="cta_click" data-manduo-event-section="hero">`. Ein einziger Click-Listener auf `document` reicht. Alle `data-manduo-event-*`-Attribute werden zu `props`.
   - Programmatisch:
     - `window.manduo.track("signup", { plan: "pro" })`
     - `window.manduo.track()` löst einen manuellen Seitenaufruf aus, wenn `data-auto-track="false"` gesetzt ist.
   - Warteschlange vor dem Laden: `window.manduo = window.manduo || { q: [] }` und `manduo.q.push([...])`. Das Skript arbeitet die Liste nach dem Laden ab.
   - Ausgehende Links: Optional über `data-manduo-outbound`. Dann gibt es ein Ereignis `$outbound` mit `props.url` (nur Host und Pfad).
6. **Versand**
   - Bevorzugt `navigator.sendBeacon(url, new Blob([json], { type: "text/plain" }))`, sonst `fetch(url, { method: "POST", body: json, keepalive: true, credentials: "omit" })`.
   - Kein Preflight, keine Cookies, keine Wiederholung. Ein verlorener Treffer ist in Ordnung.

### 3.3 Grobentwurf (Richtwert für die Größe)

```js
;(function (w, d) {
  var s = d.currentScript, a = function (k) { return s && s.getAttribute("data-" + k) }
  var site = a("site"); if (!site) return
  var host = (a("host") || new URL(s.src).origin).replace(/\/$/, "")
  var url = host + "/v1/public/analytics/" + encodeURIComponent(site) + "/collect"
  var doms = a("domains"); if (doms && doms.split(",").map(function (x) { return x.trim() }).indexOf(location.hostname) < 0) return
  if (a("respect-dnt") !== "false" && (navigator.doNotTrack === "1" || w.doNotTrack === "1")) return
  if (navigator.webdriver) return
  try { if (localStorage.getItem("manduo_ignore") === "1") return } catch (e) {}

  function send(p) {
    var body = JSON.stringify(p)
    if (!(navigator.sendBeacon && navigator.sendBeacon(url, new Blob([body], { type: "text/plain" }))))
      fetch(url, { method: "POST", body: body, keepalive: true, credentials: "omit" })
  }
  function path() {
    var p = location.pathname
    if (a("exclude-search") !== "true") p += location.search
    if (a("exclude-hash") === "false") p += location.hash
    return p
  }
  // … utm(), pageview(), duration timer, history patch, click delegation, queue
})(window, document)
```

Quelle: `packages/manduo-sdk/src/mini/a.ts` (bzw. später im Repo `manduo-sdk`, siehe `SDK.md`). Der Build mit `esbuild --minify --target=es2017` erzeugt eine IIFE. **Größenbudget: 2.048 Byte gzip**, in der CI per `size-limit` geprüft.

---

## 4. Auslieferung

Skript **und** Treffer laufen beide über **`manduo.app`**, die Domain der Web-App. Für die Website des Kunden gibt es damit nur einen fremden Host. Das hält die CSP kurz, und `api.manduo.app` taucht im HTML nicht auf.

- **Skript**: `https://manduo.app/a.js` liegt als gebaute Datei in `web/public/a.js` und wird von Next als statische Datei ausgeliefert.
  - Die Datei ist eingecheckt. Die CI prüft, dass sie zum Quellcode passt.
  - Eine versionierte Kopie liegt daneben als `web/public/a.<hash>.js`.
- **Treffer**: Das Skript sendet an `https://manduo.app/v1/public/analytics/{siteKey}/collect`. Next leitet per `rewrites()` in `web/next.config.ts` an die API weiter:

  ```ts
  async rewrites() {
    return [{ source: "/v1/public/analytics/:path*", destination: `${process.env.MANDUO_API_URL}/v1/public/analytics/:path*` }]
  }
  ```

  Nur `/v1/public/analytics/*` wird weitergeleitet. Alle anderen API-Pfade bleiben unter `manduo.app` unerreichbar.
- **Header** (über `headers()` in `next.config.ts`, für `/a.js` und `/a.:hash.js`):
  - `Content-Type: text/javascript; charset=utf-8` (setzt Next selbst)
  - `Cache-Control: public, max-age=3600, stale-while-revalidate=86400` für `/a.js`
  - `max-age=31536000, immutable` für `/a.<hash>.js`
  - `Access-Control-Allow-Origin: *` und `Cross-Origin-Resource-Policy: cross-origin`
  - Die bestehenden Sicherheits-Header (`X-Frame-Options` usw.) schaden einem Skript nicht und dürfen bleiben.
- **IP hinter dem Rewrite**: Die API sieht jetzt Next als Absender. Next muss die Besucher-IP weiterreichen (`X-Forwarded-For` bzw. `CF-Connecting-IP`), und die API darf diesem Header nur von der Web-App aus vertrauen (siehe S2). Sonst landen alle Besucher im selben Tages-Hash.
- **Adblocker**: Pfade wie `analytics.js` oder `track` werden oft blockiert. Deshalb heißt die Datei neutral `a.js`.
- **Eigene Domain (First-Party)**: Für Kunden, die den Proxy-Weg wollen, steht im Dialog eine Anleitung für einen Rewrite. Beispiele für Next.js `rewrites`, nginx und Cloudflare:

  ```
  /stats/a.js                  → https://manduo.app/a.js
  /stats/v1/public/analytics/* → https://manduo.app/v1/public/analytics/*
  ```

  Dann gilt `data-host="https://kunde.de/stats"`. Auch dieser Proxy muss `X-Forwarded-For` mit der echten Besucher-IP setzen.
- **CSP**: Der Dialog zeigt die nötigen Einträge, `script-src https://manduo.app` und `connect-src https://manduo.app`.

---

## 5. Änderungen am Server

| # | Änderung | Warum |
| --- | --- | --- |
| S1 | **Origin prüfen**: `collect` akzeptiert nur Anfragen, deren `Origin` bzw. `Referer`-Host zur `domain` der Website passt (inklusive Subdomains). Optional kommt eine Liste zusätzlicher Domains pro Website dazu. | Heute ist `Access-Control-Allow-Origin: *` gesetzt, und der Site-Key steht öffentlich im HTML. Jeder kann sonst fremde Statistiken fälschen. |
| S2 | **`X-Forwarded-For` richtig lesen**: nur den eigenen Hops vertrauen (opngw, Cloudflare und die Web-App unter `manduo.app`, die per Rewrite weiterleitet) und den ersten Eintrag *nach* den vertrauten Hops nehmen. Wenn vorhanden, `CF-Connecting-IP` bevorzugen. | Heute wird der ganze Header unverändert in den Hash gesteckt. Er ist fälschbar, und bei Proxys landen Listen wie `ip1, ip2` darin. |
| S3 | **Rate-Limit** pro Site-Key und IP-Hash, z. B. 60 Treffer pro Minute. Antwort `429`, das Skript ignoriert sie. | Schutz gegen Spam und Kosten |
| S4 | **Bots filtern**: bekannte Bot-User-Agents (Liste wie `isbot`) und leere User-Agents verwerfen, mit Antwort `202`. | Saubere Zahlen |
| S5 | **Verweildauer verbuchen**: `event` mit `eventName = "$duration"` wird nicht als eigenes Ereignis gespeichert. Stattdessen wird `duration_ms` beim letzten Seitenaufruf derselben Sitzung und desselben Pfads gesetzt. | So zeigt die Auswertung die Verweildauer pro Seite und keine Pseudo-Ereignisse. |
| S6 | Reservierte Namen mit `$`-Präfix sind nur für das Skript erlaubt (`$duration`, `$outbound`). Größe von `props` begrenzen: höchstens 20 Schlüssel, Werte höchstens 200 Zeichen, Body höchstens 4 KB. | Robustheit |
| S7 | Antwort bei `collect`: `202` ohne Body, oder `204`. Beim Beacon wird die Antwort ohnehin nicht gelesen. | Etwas weniger Last |
| S8 | **OpenAPI**: echtes Schema `AnalyticsCollectInput` statt `{ type: object }`. | Wird auch fürs SDK gebraucht (`SDK.md`, A1) |

S1 und S2 betreffen auch das SDK und sollten **vor** dem Start des Mini-Skripts umgesetzt sein.

---

## 6. Oberfläche in Manduo

Unter *Websites → [Website]* kommt ein Bereich bzw. eine Aktion **„Einbinden“** dazu:

- Ein Codeblock mit dem fertigen `<script>`-Tag (Site-Key und `data-respect-dnt` passend zur Einstellung) und einem Kopieren-Knopf.
- Ein Umschalter: **„Nur zählen (Mini-Skript)“** oder **„Mit Cookie-Banner und Replay (SDK)“**. Der zweite zeigt das npm-Snippet.
- Optional ein Feld „Nur auf diesen Domains zählen“, das `data-domains` befüllt.
- Ein Ausklappbereich „Eigene Domain / Proxy“ mit den Rewrite-Beispielen und dem CSP-Hinweis.
- Ein **Installationsstatus**: „Letzter Treffer vor 3 Minuten“ oder „Noch keine Daten“. Die Abfrage läuft über einen vorhandenen oder neuen Endpunkt für den letzten Treffer.
- Ein Hinweis, falls `cookielessDefault` aus ist: Das Mini-Skript zählt trotzdem cookielos. Wer Einwilligung verlangt, braucht das SDK mit Banner.

---

## 7. Datenschutz (Text für den Kunden)

Für die Datenschutzerklärung der Kunden kommt ein fertiger Baustein in die Rechtstexte bzw. den Einbinde-Dialog:

> Wir nutzen Manduo Analytics zur statistischen Auswertung der Besuche dieser Website. Es werden keine Cookies gesetzt und keine Daten auf Ihrem Gerät gespeichert. Ihre IP-Adresse wird nicht gespeichert, sondern nur zur Bildung einer täglich wechselnden, nicht rückrechenbaren Kennung verwendet. Erfasst werden aufgerufene Seite, Herkunftsseite, Browser, Betriebssystem, Gerätetyp, Bildschirmbreite, Sprache und Land. Rechtsgrundlage ist unser berechtigtes Interesse an der Verbesserung unseres Angebots (Art. 6 Abs. 1 lit. f DSGVO); da nichts auf Ihrem Endgerät gespeichert oder ausgelesen wird, ist keine Einwilligung nach § 25 TDDDG erforderlich. Anbieter: … (Auftragsverarbeitung).

Rechtlich wichtig: `localStorage.manduo_ignore` wird nur **gelesen**, wenn der Seitenbetreiber es selbst gesetzt hat. Das ist kein Zugriff auf Endgeräte von Besuchern im Sinne von § 25 TDDDG, sofern es nur auf den eigenen Geräten gesetzt wird. Zur Sicherheit lässt sich das Opt-out auch abschaltbar machen (`data-ignore-storage="false"`). Vor Veröffentlichung juristisch prüfen lassen.

---

## 8. Tests

- **Einheit (Skript)**: mit happy-dom bzw. jsdom.
  - Pfad, UTM, Referrer-Filter, `data-domains`, DNT.
  - SPA-Wechsel, Doppel-Unterdrückung, Warteschlange, Click-Delegation.
  - Verweildauer per Fake-Timer.
- **Größe**: `size-limit` mit höchstens 2 KB gzip. Die CI schlägt fehl, wenn es mehr wird.
- **Browser (Playwright)**: Testseite einbinden, durch eine Mini-SPA klicken, Treffer in der Datenbank prüfen.
- **Server (Go)**:
  - Origin-Prüfung (S1).
  - IP-Bestimmung hinter Proxy (S2).
  - Rate-Limit (S3), Bot-Filter (S4).
  - `$duration` landet beim richtigen Seitenaufruf (S5).
  - `text/plain`-Body wird angenommen.

---

## 9. Meilensteine

| Stufe | Inhalt |
| --- | --- |
| **M1** | Server: S1, S2, S6, S8. Damit sind die bestehenden Endpunkte sicher. |
| **M2** | Skript: Seitenaufruf, SPA, Ereignisse, Warteschlange, Versand. Build plus Größenbudget, Auslieferung unter `manduo.app/a.js` (`web/public`) mit Rewrite der Treffer an die API. |
| **M3** | Verweildauer (Skript plus S5), Bot-Filter (S4), Rate-Limit (S3) |
| **M4** | Oberfläche „Einbinden“ mit Installationsstatus, Proxy-Anleitung und Datenschutz-Baustein |
| **M5** | Optional: ausgehende Links, Datei-Downloads (`$download`), 404-Erkennung (`data-manduo-404`) |

---

## 10. Offene Fragen

Entschieden (03.12.2026): Skript und Treffer laufen über `manduo.app`, keine eigene Tracking-Subdomain.

1. Soll das Mini-Skript auch auf Websites zählen, bei denen `cookielessDefault` aus ist? Oder lehnt der Server dann Treffer ohne Consent ab? Empfehlung: zählen, denn ohne Cookies und Speicher braucht es keine Einwilligung. Die Einstellung betrifft dann nur das SDK.
2. Sollen Ereignisse mit `props` in der Auswertung eine eigene Ansicht bekommen (Ereignisse nach Name, aufgeschlüsselt nach Prop)? Heute gibt es Funnels, aber keine Prop-Auswertung.
