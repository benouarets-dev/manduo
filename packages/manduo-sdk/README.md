# `@manduo/sdk`

Zero-Dependency TypeScript-/Browser-SDK für Manduo Websites:

- **Zweistufiger Cache (In-Memory + `localStorage` mit Stale-While-Revalidate & HTTP `ETag`/`304 Not Modified`)**: Formular-Schemas, CMS-Inhalte und Analytics-/Banner-Konfigurationen werden in unter 1 ms aus dem Cache bedient und im Hintergrund gegen die Manduo-API revalidiert.
- **M16 · Cal.eu-Terminbuchung**: Abruf von Terminarten und freien Zeitslots (`getBookingProfile`, `getBookingSlots`).
- **M17 · Dynamischer Formular-Renderer**: Felder, Pflichtfelder, Validierung, Einwilligungs-Checkbox und Honeypot werden vollständig in Manduo unter `/formulare` gepflegt (`getForm`, `submitForm`, `renderForm`); Einsendungen landen direkt als Anfrage in Manduo.
- **M18 · EmDash-CMS-Delivery**: Abruf von Collections, Einträgen, Menüs und RSS-2.0-Feeds (`getCMSCollection`, `getCMSEntry`, `getCMSMenu`, `getCMSRSSUrl`).
- **M19 · Umami-Analytics, Cookie-Banner, Consent-Protokoll & Session Replays**: DSGVO-konformes Web-Analytics, barrierefreies Cookie-Banner, revisionssichere Consent-Speicherung in Manduo und eingabemaskierte Session Replays (`initAnalytics`).

## Beispiel (Formular, CMS & Analytics auf eigener Website)

```ts
import { createManduoClient } from "@manduo/sdk"

const manduo = createManduoClient({
  apiUrl: "https://api.manduo.app",
  tenantSlug: "benouarets",
  cacheTtlMs: 60_000, // 60s frisch, danach SWR + ETag 304
})

// 1. Dynamisches Kontaktformular aus Manduo rendern
await manduo.renderForm("#kontakt-formular", "kontakt", {
  onSuccess(res) {
    console.log("Anfrage erstellt:", res.requestId)
  },
})

// 2. CMS-Inhalte (Blog, Seiten, Menüs) laden
const blog = await manduo.getCMSCollection("blog", { tag: "gobd" })
const nav = await manduo.getCMSMenu("main")

// 3. DSGVO-Analytics, Cookie-Banner & Session Replays starten
const analytics = await manduo.initAnalytics("mdu_site_...")
analytics.trackEvent("cta_click", { section: "hero" })
```
