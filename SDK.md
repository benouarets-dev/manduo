# Manduo SDK: Plan für alle Sprachen

Stand: 03.12.2026 · Status: S1 in Arbeit, Repo `manduo-sdk` angelegt

Ziel: offizielle SDKs unter dem Namen **manduo/sdk**, veröffentlicht als

| Sprache | Registry | Paketname | Import | Stufe |
| --- | --- | --- | --- | --- |
| TypeScript/JS | npmjs | `@manduo/sdk` | `import { Manduo } from "@manduo/sdk"` | S1 |
| Python | PyPI | `manduo-sdk` | `from manduo import Manduo` | S1 |
| Go | Go-Modul (Tag) | `github.com/benouarets-dev/manduo-sdk/go` | `import "github.com/benouarets-dev/manduo-sdk/go"` (Paket `manduo`) | S1 |
| Rust | crates.io | `manduo-sdk` | `use manduo::Manduo;` | S1 |
| .NET | NuGet | `Manduo.Sdk` | `using Manduo;` | S1 |
| Java/Kotlin | Maven Central | `app.manduo:manduo-sdk` | `import app.manduo.sdk.ManduoClient;` | S1 |

PHP ist vorerst nicht geplant.

Alle Pakete haben dieselbe Oberfläche und dieselben Namen (soweit die Sprache es zulässt). Sie halten sich an denselben Verhaltensvertrag (`docs/behavior.md` im SDK-Repo) und werden aus derselben OpenAPI-Beschreibung (`api/openapi.yaml`) erzeugt.

**Warum ein Repo statt eines pro Sprache:** OpenAPI-Spiegel, Codegen, Konformitätsfälle und Webhook-Testvektoren gibt es dann nur einmal. Eine Änderung am Verhalten landet in einem PR, der alle Sprachen gleichzeitig prüft. Jede Sprache wird trotzdem einzeln über ihren eigenen Tag veröffentlicht. Für Go bedeutet das den Modulpfad `…/manduo-sdk/go` mit Tags `go/vX.Y.Z`.

---

## 1. Ausgangslage

**Vorhanden: `packages/manduo-sdk`**
- `@manduo/sdk` in Version 0.1.0, eine Datei `src/index.ts` mit rund 810 Zeilen, keine Abhängigkeiten.
- Nur für den Browser gedacht. Es nutzt die öffentlichen Endpunkte ohne Anmeldung:
  - Formulare (`/v1/public/forms/…`) mit `getForm`, `submitForm` und `renderForm`.
  - Terminbuchung (`/v1/public/booking/…`) mit `getBookingProfile`, `getBookingSlots`, `bookSlot` und `renderBookingWidget`.
  - CMS (`/v1/public/cms/…`, `/v1/public/cms-menus/…`, RSS).
  - Analytics, Banner, Consent und Replay (`/v1/public/analytics/{siteKey}/…`) mit `initAnalytics`.
- Ein Cache mit zwei Stufen: Speicher plus `localStorage`, Stale-While-Revalidate und ETag/304.
- Es wird roher TypeScript-Code ausgeliefert (`main: ./src/index.ts`). Es gibt keinen Build, keine Tests und keine Veröffentlichung.

**API**
- 649 Operationen in `api/openapi.yaml`. Die meisten liegen unter `/v1/…` und verlangen eine Anmeldung, 20 sind öffentlich (`/v1/public/…`).
- Für Integrationen ohne Benutzer gibt es API-Schlüssel (`mdu_…`, Paket `api/internal/apikeys`):
  - Scopes `read`, `write`, `admin` und `billing:read`.
  - Übergabe als `Authorization: Bearer mdu_…`, optional zusammen mit `X-Manduo-Tenant`.
- Fehler kommen als `application/problem+json` mit `type`, `title`, `status`, `code` und bei Feldfehlern `errors` (eine Map von Feld zu Meldung, Code `validation_failed`). Ein `detail` gibt es nicht.
- Bei jedem POST greift Idempotenz über den Header `Idempotency-Key` (höchstens 200 Zeichen). Wird derselbe Schlüssel mit anderem Inhalt wiederverwendet, antwortet die API mit 422 `idempotency_key_reused`.
- Ausgehende Webhooks sind signiert. Der Header lautet `X-Manduo-Signature: t=<unix>,v1=<hex>`, mit `hex = HMAC-SHA256(secret, "<t>." + body)` (`webhooks.Sign`/`Verify`).
- Zum Blättern gibt es `cursor`, `page` und `limit` (höchstens 200). Antworten haben die Form `{ items, nextCursor, total }`.
- Versionierte Ressourcen verlangen bei `PUT` den Header `If-Match` (ETag). Ist die Version veraltet, antwortet die API mit 412 `version_stale`.

**Lücken in der OpenAPI, die ein generiertes SDK sofort zeigt**
- Mehrere Request-Bodies sind nur `{ type: object }` beschrieben, zum Beispiel alle öffentlichen Analytics-Endpunkte (`collect`, `consent`, `replay`). Sie brauchen echte Schemas wie `CollectInput` und `ConsentInput`.
- Als Security-Schema ist nur `opngw` (Bearer) dokumentiert. API-Schlüssel müssen als eigenes Schema `apiKey` (Bearer `mdu_…`) beschrieben werden.
- Tags fehlen oder sind uneinheitlich. Das SDK gruppiert Ressourcen nach Tags (`customers`, `invoices`, …), deshalb braucht jede Operation genau einen Tag.

---

## 2. Grundsätze

1. **Zwei Ebenen, klar getrennt**
   - **Öffentlich** (`siteKey` oder `tenantSlug`): darf im Browser laufen und braucht kein Geheimnis.
   - **Server** (`apiKey`): nur für Node, Python, Edge, n8n und Backends. Das SDK wirft einen Fehler, wenn ein `mdu_`-Schlüssel im Browser benutzt wird (`typeof window !== "undefined"`), außer man setzt bewusst `dangerouslyAllowBrowser: true`.
2. **Typen werden generiert, die Bedienung ist handgeschrieben.** Modelle und Operationen entstehen aus `openapi.yaml`. Darüber liegt eine dünne Schicht mit Ressourcen (`manduo.invoices.list()`), die von Hand geschrieben ist. So bleibt das SDK zur API synchron, ohne dass es sich wie ein Generatorprodukt anfühlt.
3. **Wenige Abhängigkeiten**
   - npm: keine Laufzeitabhängigkeiten (nur `fetch` und Web Crypto).
   - Python: nur `httpx`, ab S2 zusätzlich `pydantic` (v2) für die Modelle.
   - Go: nur die Standardbibliothek.
   - Rust: `reqwest` (rustls), `serde`, `tokio` und die Krypto-Crates für HMAC.
   - .NET: keine (System.Text.Json und HttpClient sind eingebaut), Ziel net8.0 und net10.0.
   - Java: nur Jackson, HTTP über `java.net.http`, Java ≥ 17, auch aus Kotlin nutzbar.
4. **Gleiches Verhalten in beiden Sprachen.** Wiederholungen, Fehlertypen, Blättern, Idempotenz, Webhook-Prüfung und Timeouts verhalten sich gleich. Dafür gibt es eine gemeinsame Testsuite (siehe Abschnitt 8).
5. **Deutsch im Produkt, Englisch im Code.** Bezeichner, Typnamen und Docstrings sind Englisch, wie bei Stripe und Co. Fehlermeldungen der API bleiben Deutsch und werden durchgereicht. README und Beispiele gibt es auf Deutsch, plus eine englische Kurzfassung.

---

## 3. Oberfläche

### 3.1 Client

```ts
// Server (Node ≥ 18, Bun, Deno, Cloudflare Workers)
import { Manduo } from "@manduo/sdk"

const manduo = new Manduo({
  apiKey: process.env.MANDUO_API_KEY, // mdu_…
  baseUrl: "https://api.manduo.app",  // Standard
  tenant: "…uuid…",                   // optional, X-Manduo-Tenant
  timeoutMs: 30_000,
  maxRetries: 2,
})

const page = await manduo.customers.list({ search: "Müller", limit: 50 })
for await (const invoice of manduo.invoices.listAll({ status: "open" })) { … }
const quote = await manduo.quotes.create({ … }, { idempotencyKey: "crm-4711" })
```

```py
from manduo import Manduo, AsyncManduo

manduo = Manduo(api_key=os.environ["MANDUO_API_KEY"])
page = manduo.customers.list(search="Müller", limit=50)
for invoice in manduo.invoices.list_all(status="open"):
    ...

async with AsyncManduo(api_key=...) as manduo:
    quote = await manduo.quotes.create({...}, idempotency_key="crm-4711")
```

```go
c := manduo.New(manduo.WithAPIKey(os.Getenv("MANDUO_API_KEY")))
page, err := c.Customers.List(ctx, &manduo.CustomerListParams{Search: "Müller", Limit: 50})
for inv, err := range c.Invoices.ListAll(ctx, &manduo.InvoiceListParams{Status: "open"}) { … }
quote, err := c.Quotes.Create(ctx, manduo.QuoteCreateInput{…}, manduo.WithIdempotencyKey("crm-4711"))
```

```rust
let manduo = Manduo::builder().api_key(std::env::var("MANDUO_API_KEY")?).build()?;
let page = manduo.customers().list(CustomerListParams { search: Some("Müller".into()), ..Default::default() }).await?;
let mut invoices = manduo.invoices().list_all(InvoiceListParams { status: Some("open".into()), ..Default::default() });
while let Some(invoice) = invoices.try_next().await? { … }
```

In S1 gibt es in allen Sprachen zunächst den allgemeinen Aufruf (`request`/`Do`) und `listAll`/`List` über einen Pfad. Die Ressourcen wie oben kommen in S2.

### 3.2 Öffentliche Website-Funktionen (nur npm, Browser)

Hier wird das vorhandene SDK übernommen, aber als eigener Einstiegspunkt, damit Server-Code nicht im Browser-Bundle landet:

```ts
import { createWebsiteClient } from "@manduo/sdk/web"

const site = createWebsiteClient({ tenantSlug: "benouarets" })
await site.forms.render("#kontakt", "kontakt")
const slots = await site.booking.slots("beratung", { from, to })
const posts = await site.cms.collection("blog", { tag: "gobd" })
const analytics = await site.analytics.init("mdu_site_…") // Banner, Consent, Replay
```

Für das reine Zählen von Seitenaufrufen ist das Mini-Skript gedacht, nicht das SDK (siehe `miniscript-analytics.md`).

In Python gibt es dieselben öffentlichen Lesefunktionen ohne DOM-Teil (`manduo.public.cms.collection(...)`, `manduo.public.forms.submit(...)`), etwa für statische Seitengeneratoren oder Django.

### 3.3 Einstiegspunkte (npm)

| Export | Inhalt | Umgebung |
| --- | --- | --- |
| `@manduo/sdk` | `Manduo`-Client, alle Ressourcen, Typen | Server, Edge |
| `@manduo/sdk/web` | Formulare, Buchung, CMS, Analytics/Banner/Replay | Browser |
| `@manduo/sdk/webhooks` | `verifyWebhook`, Typen der Ereignisse | Server, Edge |
| `@manduo/sdk/types` | nur Typen (generiert) | überall |

Python: `manduo` (Client), `manduo.public`, `manduo.webhooks`, `manduo.types`.

Go: `manduo` (Client, Fehler, `List`), `manduo/webhook` (`Verify`, `Sign`). Rust: `manduo` (Client, `Error`), `manduo::webhooks`. Die öffentlichen Website-Funktionen gibt es in Go und Rust nur als Lesezugriff (CMS, Formular senden), ohne DOM-Teil.

### 3.4 Ressourcen (erste Ausbaustufe)

Die Auswahl richtet sich nach typischen Integrationen (CRM, Shop, n8n, Buchhaltungs-Export):

- `customers` (inklusive `contacts`)
- `articles`
- `quotes`
- `orders`
- `invoices`, inklusive PDF-Download als Stream bzw. `bytes`
- `documents`
- `tickets`
- `projects`
- `bookings`
- `expenses`
- `webhooks` (Endpunkte verwalten, Testzustellung)
- `analytics` (Websites, Kennzahlen, Consent-Export als CSV)

Alles Weitere bleibt über einen allgemeinen Aufruf erreichbar, ohne dass man auf ein neues SDK-Release warten muss:
- npm: `manduo.request("GET", "/v1/…")`
- Python: `manduo.request("GET", "/v1/…")`
- Go: `c.Do(ctx, "GET", "/v1/…", nil, &out)`
- Rust: `manduo.request::<Value>(Method::GET, "/v1/…", opts).await`

---

## 4. Querschnitt

| Thema | Verhalten |
| --- | --- |
| **Auth** | `Authorization: Bearer mdu_…`. Der Mandant kommt optional über `X-Manduo-Tenant`. Ohne Schlüssel funktioniert nur `public`. |
| **Fehler** | `ManduoError` mit `status`, `code`, `title`, `fields` (aus `errors` im Problem JSON) und `requestId`. Unterklassen: `ValidationError` (400/422), `AuthenticationError` (401), `PermissionError` (403, in Python `PermissionDeniedError`), `NotFoundError` (404), `ConflictError` (409/412), `RateLimitError` (429), `ApiError` (sonstige), `ApiConnectionError`. In Go ist es ein `*manduo.Error` mit `Kind` und `errors.Is(err, manduo.ErrNotFound)`, in Rust ein Enum `manduo::Error`. |
| **Wiederholen** | Standardmäßig 2 Wiederholungen bei Netzwerkfehlern, 408, 429, 500, 502, 503 und 504, mit Exponential Backoff (0,5 s verdoppelt, höchstens 8 s) plus Jitter. `Retry-After` wird beachtet (höchstens 60 s). Das SDK setzt bei **jedem** POST automatisch eine UUID als `Idempotency-Key`, die man überschreiben kann. Damit ist jeder POST sicher wiederholbar. PATCH wird nur mit eigenem Schlüssel wiederholt. |
| **Blättern** | `list()` liefert eine Seite (`items`, `nextCursor`). `listAll()` bzw. `list_all()` ist ein (Async-)Iterator über alle Seiten per `cursor`. |
| **Timeouts** | 30 s als Standard, einstellbar pro Client und pro Aufruf. Abbruch per `AbortSignal` bzw. `httpx`-Timeout. |
| **Dateien** | PDF und CSV kommen in npm als `Response`/`ReadableStream`, in Python als `bytes` oder als Stream mit `iter_bytes()`. Uploads gehen per `multipart/form-data`. |
| **Webhooks** | `verifyWebhook(rawBody, header, secret, { toleranceSec: 300 })` prüft `t=…,v1=…` zeitkonstant und lehnt Zeitstempel außerhalb der Toleranz ab. Es liefert das typisierte Ereignis zurück. Der Algorithmus ist derselbe wie `webhooks.Verify` in Go. Die Testvektoren erzeugt Go, und beide SDKs prüfen dagegen. |
| **Cache** | Nur für `public` (ETag/304, SWR wie heute). Server-Aufrufe werden nicht gecacht. |
| **Telemetrie** | Keine. Gesendet wird nur `User-Agent: manduo-sdk-<js\|python\|go\|rust>/<version>`. |
| **Logging** | Optional über `MANDUO_LOG=debug` bzw. einen eigenen Logger. Schlüssel werden immer maskiert (`mdu_…abcd`). |

---

## 5. Codeerzeugung

```
api/openapi.yaml
   │  (1) Lint: redocly lint + eigene Regeln (jede Operation hat Tag, operationId, Schemas statt {type: object})
   ▼
sdk/codegen  ──►  js/src/generated/   (Typen + Operationstabelle)
             └──►  python/manduo/_generated/ (pydantic-Modelle + Operationstabelle)
```

- **npm**: `openapi-typescript` für die Typen. Dazu kommt ein kleines eigenes Skript, das aus den `operationId`s eine Tabelle (Methode, Pfad, Tag) erzeugt. Die Ressourcenklassen sind handgeschrieben und nutzen diese Typen.
- **Python**: `datamodel-code-generator` erzeugt die Pydantic-v2-Modelle aus `components/schemas`, die Operationstabelle entsteht wie bei npm. `openapi-python-client` wird nicht genommen, weil es eine eigene Struktur erzwingt und attrs statt Pydantic verwendet.
- **Go**: `oapi-codegen` nur für die Modelle (`-generate types`), nicht für den Client. Optionale Felder werden Zeiger. Die Ressourcen sind handgeschrieben wie bei npm.
- **Rust**: `typify` erzeugt serde-Strukturen aus `components/schemas` (`#[serde(rename_all = "camelCase")]`). `progenitor` wird nicht genommen, weil es den ganzen Client erzeugt und Retry/Fehler nicht zu unserem Vertrag passen.
- **.NET/Java**: Modelle per `openapi-generator` (nur Models; .NET als `record`s mit System.Text.Json, Java als `record`s mit Jackson), Transport und Ressourcen handgeschrieben nach demselben Vertrag.
- Generierter Code liegt im Repo (eingecheckt). Die CI prüft mit `make sdk-generate && git diff --exit-code`, dass er aktuell ist.
- Feldnamen: In npm bleibt `camelCase` wie in der API. In Python werden Attribute zu `snake_case`, mit Pydantic-Alias auf `camelCase`, damit Ein- und Ausgabe korrekt bleiben.

---

## 6. Aufbau des Repos

Weil API und App getrennte Repos bekommen sollen, bekommt das SDK ein eigenes Repo **`benouarets-dev/manduo-sdk`** (lokal `~/Projects/manduo-sdk`):

```
manduo-sdk/
├── openapi/openapi.yaml        # gespiegelt aus manduo (make openapi; später CI-Job dort, der hier einen PR öffnet)
├── docs/behavior.md            # Verhaltensvertrag für alle Sprachen
├── conformance/                # http.json (Fälle) + webhooks.json (Vektoren, gegen webhooks.Verify geprüft)
├── codegen/                    # webhookvectors/, später Modell-Generatoren und Lint-Regeln
├── js/                         # @manduo/sdk (tsup, vitest)
├── python/                     # manduo-sdk (hatchling, uv, Python ≥ 3.10)
├── go/                         # Modul …/manduo-sdk/go, nur Standardbibliothek, Go ≥ 1.23
├── rust/                       # Crate manduo-sdk, lib manduo
├── dotnet/                     # NuGet Manduo.Sdk (xUnit)
├── java/                       # app.manduo:manduo-sdk (Gradle-Wrapper, JUnit 5)
├── Makefile                    # make test, test-<sprache>, openapi, vectors
└── .github/workflows/{ci.yml,release.yml}
```

`packages/manduo-sdk` im Monorepo wird danach entfernt. Die Web-App (`web/`) braucht das SDK nicht.

**Build**
- npm: `tsup` erzeugt ESM und CJS plus `.d.ts`. `sideEffects: false`, `engines.node >= 18`.
- Größenbudget für `@manduo/sdk/web`: höchstens 12 KB gzip, geprüft per `size-limit` in der CI.
- Python: `hatchling`, Typen mit `py.typed`. `mypy --strict` und `ruff` laufen in der CI.
- Go: `gofmt`, `go vet` und `go test -race` gegen Go 1.23 und die aktuelle Version.
- Rust: `cargo fmt`, `clippy -D warnings` und `cargo test`.
- .NET: `dotnet format --verify-no-changes`, Build mit Warnungen als Fehler, `dotnet test`, `dotnet pack`.
- Java: `./gradlew build` (inklusive Javadoc) auf Java 17, 21 und 25.

---

## 7. Versionierung und Veröffentlichung

- Beide Pakete folgen SemVer. Die **Hauptversion folgt der API-Version** (`/v1` entspricht SDK 1.x). Bis zur ersten stabilen Fassung gilt `0.x`.
- Neue API-Felder lösen ein Minor-Release aus. Entfernte oder umbenannte Felder sind ein Major-Release, das es bei `/v1` nicht geben darf.
- Changelog per Changesets (npm) bzw. towncrier (Python), oder einfach `CHANGELOG.md` pro Paket.
- Releases laufen per Tag (`js-v0.2.0`, `py-v0.2.0`, `rs-v0.2.0`, `go/v0.2.0`, `dotnet-v0.2.0`, `java-v0.2.0`) über GitHub Actions (`release.yml`). Außer Maven Central nutzen alle Registries Trusted Publishing (OIDC), ohne Token im Repo:
  - npm: `npm publish --provenance`. Vorher muss die **npm-Organisation `manduo` angelegt werden**, weil der Scope `@manduo` sonst nicht verfügbar ist.
  - PyPI: Vorher **Verfügbarkeit von `manduo-sdk` und `manduo` prüfen** und den Namen sichern (ggf. Platzhalter 0.0.1).
  - crates.io: Den Namen `manduo-sdk` (und am besten auch `manduo`) sichern. Trusted Publishing wird nach der ersten Veröffentlichung in den Crate-Einstellungen aktiviert.
  - NuGet: Paket-ID `Manduo.Sdk` reservieren und eine Trusted-Publishing-Richtlinie für das Repo anlegen. Optional das Präfix `Manduo.` reservieren lassen (Prefix Reservation).
  - Maven Central: Namespace `app.manduo` über einen DNS-TXT-Eintrag für `manduo.app` verifizieren. Ein OIDC-Verfahren gibt es dort nicht, deshalb liegen Portal-Token und GPG-Schlüssel als Secrets in der GitHub-Umgebung `maven-central`.
  - Go: Kein Upload nötig. Der Tag `go/vX.Y.Z` ist die Veröffentlichung, `pkg.go.dev` holt sie beim ersten `go get`.
- Lizenz: MIT, außer es ist anders gewünscht.

---

## 8. Tests

1. **Unit**: Transport gemockt (npm über `fetch`-Mock, Python über `respx`). Geprüft werden Retries, Fehlerzuordnung, Blättern, Idempotenz-Header und Maskierung.
2. **Konformität**: `conformance/*.json` beschreibt Fälle als Eingabe, erwarteten Request und Antwort. Beide SDKs führen dieselben Fälle aus, damit sie sich gleich verhalten.
3. **Webhook-Vektoren**: `codegen/webhookvectors` im SDK-Repo erzeugt mit demselben Algorithmus wie `webhooks.Sign` 18 Fälle (gültige und manipulierte) in `conformance/webhooks.json`. Am 03.12.2026 wurden alle gegen `webhooks.Verify` der API geprüft. Damit das so bleibt, soll ein Go-Test in `api/internal/webhooks` die Datei aus dem SDK-Repo (bzw. eine Kopie) gegen `Verify` laufen lassen.
4. **Gegen die echte API**: ein nächtlicher Job startet API und Postgres per `compose.yaml` mit Testmandant und API-Schlüssel und spielt einen Rundgang durch: Kunde anlegen, Angebot, Rechnung, PDF und Webhook.
5. **Browser**: `@manduo/sdk/web` wird mit Playwright gegen eine Testseite geprüft (Formular rendern und senden, Banner, Consent).

---

## 9. Vorarbeiten in der API

| # | Änderung | Wo |
| --- | --- | --- |
| A1 | Schemas für alle `{ type: object }`-Bodies, mindestens für die öffentlichen Endpunkte | `api/openapi.yaml` |
| A2 | Security-Schema `apiKey` dokumentieren. Für jede Operation angeben, ob ein API-Schlüssel erlaubt ist und welcher Scope nötig ist (`x-manduo-scope`). | `openapi.yaml`, `httpapi` |
| A3 | Einheitliche Tags. `operationId`s sind stabil und werden ohne Major nicht umbenannt. | `openapi.yaml` |
| A4 | `Retry-After` bei 429 und 503 sowie `X-Request-Id` in jeder Antwort | `httpapi` |
| A5 | Webhook-Ereignisse als Schemas (`components/schemas/WebhookEvent*`) | `openapi.yaml`, `webhooks` |
| A6 | `openapi.yaml` unter `/v1/openapi.yaml` öffentlich ausliefern, damit Nutzer eigene Clients erzeugen können | `httpapi` |

---

## 10. Meilensteine

| Stufe | Inhalt | Ergebnis |
| --- | --- | --- |
| **S0** | Paketnamen auf npm, PyPI und crates.io sichern, Repo `manduo-sdk` anlegen (erledigt), A1 bis A3 | Namen reserviert, OpenAPI sauber |
| **S1** | Kern in TS, Python, Go, Rust, .NET und Java: Client, Auth, Fehler, Retry, Blättern, `request()`, Webhook-Prüfung, Verhaltensvertrag und Konformitätsfälle (TS, Python, Go und Rust fertig, .NET und Java in Arbeit) | `0.1.0` in allen Registries |
| **S2** | Ressourcen aus 3.4 und generierte Modelle in allen sechs Sprachen | `0.2.0` |
| **S3** | `@manduo/sdk/web` aus dem vorhandenen Paket übernommen, aufgeräumt und getestet, plus `public` in den übrigen Sprachen | `0.3.0`, altes `packages/manduo-sdk` entfernt |
| **S4** | Dokumentation (README, Beispiele für Next.js, Django, n8n, net/http, axum, ASP.NET Core und Spring Boot), nächtlicher Test gegen die echte API | `1.0.0` |

---

## 11. Offene Fragen

1. Gehört die npm-Organisation `manduo` schon uns? Falls nicht: Alternative `@benouarets/manduo-sdk`.
2. Lizenz: MIT oder Apache-2.0?
3. Soll das SDK Operator- und Enterprise-Endpunkte (`/v1/operator`, `/v1/enterprise`) überhaupt enthalten, oder bleiben die intern?
4. Python-Minimalversion: 3.10 ist seit Oktober 2026 ohne Sicherheitsupdates. Vorerst bleibt 3.10, weil es kaum etwas kostet. Spätestens zu 1.0 sollte es auf 3.11 angehoben werden.
5. Ab wann wird das Repo öffentlich? Vorschlag: zum ersten Release `0.1.0`, bis dahin privat.
