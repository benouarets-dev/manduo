/**
 * @manduo/sdk – Zero-Dependency Website-SDK für Manduo.
 *
 * Funktionen:
 * - Zweistufiger SWR- + ETag-Cache (In-Memory + localStorage) für ultraschnelles Rendering
 * - Dynamischer Formular-Renderer (direkt aus Manduo-API, inkl. Honeypot, Validierung & Consent)
 * - Cal.eu-Terminbuchungs-Client (Profil, Slots, Buchung)
 * - CMS-Delivery-Client (Collections, Blog-Beiträge, Einzelseiten mit ETag-Cache)
 * - DSGVO-Analytics, Cookie-Banner, Consent-Protokollierung & Privacy-maskiertes Session Replay
 */

export interface ManduoSDKConfig {
  /** Basis-URL deiner Manduo-API (z. B. https://api.manduo.app oder https://manduo.app) */
  apiUrl: string
  /** Mandanten-Slug (z. B. benouarets) */
  tenantSlug: string
  /** Cache-Gültigkeit in Millisekunden (Standard: 60.000 ms = 60s; SWR revalidiert im Hintergrund). */
  cacheTtlMs?: number
  /** Optionales Prefix für localStorage-Cache (Standard: "manduo_sdk_v1:"). */
  storagePrefix?: string
}

export interface WebFormField {
  key: string
  label: string
  type:
    | "text"
    | "email"
    | "tel"
    | "textarea"
    | "select"
    | "radio"
    | "checkbox"
    | "date"
    | "number"
    | "consent"
  required: boolean
  placeholder?: string
  helpText?: string
  options?: string[]
  mapTo?: string
}

export interface PublicFormSchema {
  tenantSlug: string
  tenantName: string
  accent: string
  formId: string
  slug: string
  title: string
  description: string
  submitLabel: string
  successMessage: string
  redirectUrl: string
  fields: WebFormField[]
  honeypotField: string
  schemaVersion: number
  etag: string
  updatedAt: string
}

export interface FormSubmitResult {
  submissionId: string
  customerId?: string | null
  requestId?: string | null
  successMessage: string
  redirectUrl?: string
}

export interface RenderFormOptions {
  /** CSS-Klassen-Überschreibungen für einfaches Styling in jedem Website-Theme. */
  classNames?: {
    form?: string
    field?: string
    label?: string
    input?: string
    button?: string
    error?: string
    success?: string
  }
  onSuccess?: (result: FormSubmitResult) => void
  onError?: (error: Error) => void
}

interface CacheEntry<T> {
  data: T
  etag?: string
  storedAt: number
}

export class ManduoClient {
  private readonly baseUrl: string
  private readonly tenantSlug: string
  private readonly ttlMs: number
  private readonly prefix: string
  private readonly memory = new Map<string, CacheEntry<unknown>>()

  constructor(config: ManduoSDKConfig) {
    this.baseUrl = config.apiUrl.replace(/\/+$/, "")
    this.tenantSlug = config.tenantSlug.trim().toLowerCase()
    this.ttlMs = config.cacheTtlMs ?? 60_000
    this.prefix = config.storagePrefix ?? "manduo_sdk_v1:"
  }

  private readCache<T>(key: string): CacheEntry<T> | null {
    const mem = this.memory.get(key) as CacheEntry<T> | undefined
    if (mem) return mem
    if (typeof window !== "undefined" && window.localStorage) {
      try {
        const raw = window.localStorage.getItem(this.prefix + key)
        if (raw) {
          const parsed = JSON.parse(raw) as CacheEntry<T>
          this.memory.set(key, parsed)
          return parsed
        }
      } catch {
        // Ignorieren bei gesperrtem Storage (z. B. Private Mode).
      }
    }
    return null
  }

  private writeCache<T>(key: string, entry: CacheEntry<T>) {
    this.memory.set(key, entry)
    if (typeof window !== "undefined" && window.localStorage) {
      try {
        window.localStorage.setItem(this.prefix + key, JSON.stringify(entry))
      } catch {
        // Quota überschritten – In-Memory-Cache bleibt aktiv.
      }
    }
  }

  /**
   * Ruft einen öffentlichen GET-Endpunkt mit 2-stufigem SWR- und ETag-Cache ab.
   * Frische Einträge kommen sofort (< 1 ms) aus dem Cache; abgelaufene werden
   * sofort geliefert und parallel via If-None-Match (HTTP 304) aktualisiert.
   */
  async fetchCached<T>(path: string, forceRefresh = false): Promise<T> {
    const key = path
    const cached = !forceRefresh ? this.readCache<T>(key) : null
    const now = Date.now()

    if (cached && now - cached.storedAt < this.ttlMs) {
      return cached.data
    }

    const revalidate = async (): Promise<T> => {
      const headers: Record<string, string> = { Accept: "application/json" }
      if (cached?.etag) headers["If-None-Match"] = cached.etag
      const res = await fetch(`${this.baseUrl}${path}`, { headers })
      if (res.status === 304 && cached) {
        const refreshed: CacheEntry<T> = { ...cached, storedAt: Date.now() }
        this.writeCache(key, refreshed)
        return cached.data
      }
      if (!res.ok) {
        throw new Error(`Manduo API Fehler (${res.status}) für ${path}`)
      }
      const data = (await res.json()) as T
      const etag = res.headers.get("ETag") ?? undefined
      this.writeCache(key, { data, etag, storedAt: Date.now() })
      return data
    }

    // Stale-While-Revalidate: vorhandenen Cache sofort ausliefern & im Hintergrund prüfen.
    if (cached) {
      void revalidate().catch(() => {})
      return cached.data
    }
    return revalidate()
  }

  /** Lädt die dynamische Formular-Definition aus Manduo (mit ETag-/SWR-Cache). */
  getForm(formSlug: string, forceRefresh = false): Promise<PublicFormSchema> {
    return this.fetchCached<PublicFormSchema>(
      `/v1/public/forms/${encodeURIComponent(this.tenantSlug)}/${encodeURIComponent(formSlug)}`,
      forceRefresh
    )
  }

  /** Sendet Formulardaten an Manduo (erzeugt dort direkt eine Anfrage). */
  async submitForm(
    formSlug: string,
    data: Record<string, unknown>,
    meta?: { sourceUrl?: string; referrer?: string; honeypot?: string }
  ): Promise<FormSubmitResult> {
    const res = await fetch(
      `${this.baseUrl}/v1/public/forms/${encodeURIComponent(this.tenantSlug)}/${encodeURIComponent(formSlug)}/submit`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          data,
          sourceUrl:
            meta?.sourceUrl ??
            (typeof window !== "undefined" ? window.location.href : ""),
          referrer:
            meta?.referrer ??
            (typeof document !== "undefined" ? document.referrer : ""),
          _honeypot: meta?.honeypot ?? "",
        }),
      }
    )
    const body = await res.json().catch(() => ({}))
    if (!res.ok) {
      const err = new Error(body?.title || `Absenden fehlgeschlagen (${res.status})`)
      ;(err as Error & { fieldErrors?: Record<string, string> }).fieldErrors =
        body?.errors
      throw err
    }
    return body as FormSubmitResult
  }

  /**
   * Rendert ein in Manduo gepflegtes Formular vollständig dynamisch in ein DOM-Element.
   */
  async renderForm(
    container: HTMLElement | string,
    formSlug: string,
    options: RenderFormOptions = {}
  ): Promise<PublicFormSchema> {
    const el =
      typeof container === "string"
        ? document.querySelector<HTMLElement>(container)
        : container
    if (!el) throw new Error(`Manduo Form-Container nicht gefunden: ${container}`)

    const schema = await this.getForm(formSlug)
    const cls = options.classNames ?? {}

    el.innerHTML = ""
    const form = document.createElement("form")
    form.className = cls.form ?? "manduo-form"
    form.noValidate = false

    if (schema.title) {
      const h = document.createElement("h3")
      h.textContent = schema.title
      form.appendChild(h)
    }
    if (schema.description) {
      const p = document.createElement("p")
      p.textContent = schema.description
      form.appendChild(p)
    }

    // Unsichtbares Honeypot-Feld gegen Bots.
    const hp = document.createElement("input")
    hp.type = "text"
    hp.name = schema.honeypotField || "_website"
    hp.tabIndex = -1
    hp.autocomplete = "off"
    hp.setAttribute("aria-hidden", "true")
    hp.style.position = "absolute"
    hp.style.left = "-9999px"
    hp.style.opacity = "0"
    form.appendChild(hp)

    for (const f of schema.fields) {
      const wrap = document.createElement("div")
      wrap.className = cls.field ?? "manduo-field"
      const inputId = `manduo-${schema.slug}-${f.key}`

      if (f.type === "checkbox" || f.type === "consent") {
        const label = document.createElement("label")
        label.className = cls.label ?? "manduo-checkbox-label"
        const input = document.createElement("input")
        input.type = "checkbox"
        input.id = inputId
        input.name = f.key
        input.required = f.required
        label.appendChild(input)
        label.appendChild(document.createTextNode(` ${f.label}${f.required ? " *" : ""}`))
        wrap.appendChild(label)
      } else {
        const label = document.createElement("label")
        label.htmlFor = inputId
        label.className = cls.label ?? "manduo-label"
        label.textContent = `${f.label}${f.required ? " *" : ""}`
        wrap.appendChild(label)

        let control: HTMLElement
        if (f.type === "textarea") {
          const ta = document.createElement("textarea")
          ta.rows = 4
          ta.placeholder = f.placeholder ?? ""
          ta.required = f.required
          ta.name = f.key
          ta.id = inputId
          ta.className = cls.input ?? "manduo-input"
          control = ta
        } else if (f.type === "select") {
          const sel = document.createElement("select")
          sel.required = f.required
          sel.name = f.key
          sel.id = inputId
          sel.className = cls.input ?? "manduo-input"
          const emptyOpt = document.createElement("option")
          emptyOpt.value = ""
          emptyOpt.textContent = f.placeholder || "Bitte wählen …"
          sel.appendChild(emptyOpt)
          for (const optVal of f.options ?? []) {
            const opt = document.createElement("option")
            opt.value = optVal
            opt.textContent = optVal
            sel.appendChild(opt)
          }
          control = sel
        } else {
          const input = document.createElement("input")
          input.type = f.type === "radio" ? "text" : f.type
          input.placeholder = f.placeholder ?? ""
          input.required = f.required
          input.name = f.key
          input.id = inputId
          input.className = cls.input ?? "manduo-input"
          control = input
        }
        wrap.appendChild(control)
      }

      if (f.helpText) {
        const small = document.createElement("small")
        small.textContent = f.helpText
        wrap.appendChild(small)
      }
      form.appendChild(wrap)
    }

    const statusBox = document.createElement("div")
    statusBox.setAttribute("role", "status")
    statusBox.setAttribute("aria-live", "polite")
    form.appendChild(statusBox)

    const btn = document.createElement("button")
    btn.type = "submit"
    btn.className = cls.button ?? "manduo-submit"
    btn.textContent = schema.submitLabel || "Absenden"
    form.appendChild(btn)

    form.addEventListener("submit", async (evt) => {
      evt.preventDefault()
      btn.disabled = true
      statusBox.textContent = ""
      const fd = new FormData(form)
      const payload: Record<string, unknown> = {}
      for (const f of schema.fields) {
        if (f.type === "checkbox" || f.type === "consent") {
          payload[f.key] = fd.get(f.key) === "on"
        } else {
          payload[f.key] = String(fd.get(f.key) ?? "")
        }
      }
      try {
        const res = await this.submitForm(formSlug, payload, {
          honeypot: String(fd.get(schema.honeypotField || "_website") ?? ""),
        })
        statusBox.className = cls.success ?? "manduo-success"
        statusBox.textContent = res.successMessage
        form.reset()
        options.onSuccess?.(res)
        if (res.redirectUrl && typeof window !== "undefined") {
          window.location.assign(res.redirectUrl)
        }
      } catch (err) {
        const error = err instanceof Error ? err : new Error("Fehler beim Absenden")
        statusBox.className = cls.error ?? "manduo-error"
        statusBox.textContent = error.message
        options.onError?.(error)
      } finally {
        btn.disabled = false
      }
    })

    el.appendChild(form)
    return schema
  }

  /** Cal.eu-Terminbuchungsprofil aus dem Cache abrufen. */
  getBookingProfile<T = unknown>() {
    return this.fetchCached<T>(
      `/v1/public/booking/${encodeURIComponent(this.tenantSlug)}`
    )
  }

  /** Freie Zeitslots einer Terminart live abrufen (ungecacht für exakte Verfügbarkeit). */
  async getBookingSlots<T = unknown>(
    eventSlug: string,
    opts?: { from?: string; to?: string; tz?: string }
  ): Promise<T> {
    const q = new URLSearchParams()
    if (opts?.from) q.set("from", opts.from)
    if (opts?.to) q.set("to", opts.to)
    if (opts?.tz) q.set("tz", opts.tz)
    const suffix = q.size > 0 ? `?${q.toString()}` : ""
    const res = await fetch(
      `${this.baseUrl}/v1/public/booking/${encodeURIComponent(this.tenantSlug)}/${encodeURIComponent(eventSlug)}/slots${suffix}`
    )
    if (!res.ok) throw new Error(`Slots konnten nicht geladen werden (${res.status})`)
    return (await res.json()) as T
  }

  /** Verbindliche Buchung eines freien Cal.eu-Slots über die Manduo-API. */
  async bookSlot(
    eventSlug: string,
    input: {
      startsAt: string
      guestName: string
      guestEmail: string
      guestPhone?: string
      guestCompany?: string
      notes?: string
      timezone?: string
    }
  ): Promise<{
    id: string
    number: string
    status: string
    startsAt: string
    endsAt: string
    manageToken: string
  }> {
    const res = await fetch(
      `${this.baseUrl}/v1/public/booking/${encodeURIComponent(this.tenantSlug)}/${encodeURIComponent(eventSlug)}/book`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          ...input,
          timezone:
            input.timezone ??
            (typeof Intl !== "undefined"
              ? Intl.DateTimeFormat().resolvedOptions().timeZone
              : "Europe/Berlin"),
        }),
      }
    )
    const body = await res.json().catch(() => ({}))
    if (!res.ok) {
      throw new Error(body?.title || `Terminbuchung fehlgeschlagen (${res.status})`)
    }
    return body
  }

  /**
   * Rendert ein einbettbares Cal.eu-Buchungs-Widget (Slot-Auswahl + Buchungsformular) direkt in ein DOM-Element.
   */
  async renderBookingWidget(
    container: HTMLElement | string,
    eventSlug: string,
    options?: {
      onBooked?: (receipt: { id: string; number: string; manageToken: string }) => void
      onError?: (error: Error) => void
    }
  ): Promise<void> {
    const el =
      typeof container === "string"
        ? document.querySelector<HTMLElement>(container)
        : container
    if (!el) throw new Error(`Manduo Booking-Container nicht gefunden: ${container}`)

    const tz =
      typeof Intl !== "undefined"
        ? Intl.DateTimeFormat().resolvedOptions().timeZone
        : "Europe/Berlin"
    const data = await this.getBookingSlots<{
      eventType: { title: string; description?: string; durationMinutes: number }
      slots: { startsAt: string; date: string; label: string }[]
    }>(eventSlug, { tz })

    el.innerHTML = ""
    const form = document.createElement("form")
    form.className = "manduo-booking-widget"

    const heading = document.createElement("h3")
    heading.textContent = `${data.eventType.title} (${data.eventType.durationMinutes} Min.)`
    form.appendChild(heading)

    if (data.eventType.description) {
      const desc = document.createElement("p")
      desc.textContent = data.eventType.description
      form.appendChild(desc)
    }

    const select = document.createElement("select")
    select.name = "startsAt"
    select.required = true
    for (const slot of data.slots.slice(0, 60)) {
      const opt = document.createElement("option")
      opt.value = slot.startsAt
      opt.textContent = `${slot.date} · ${slot.label} Uhr`
      select.appendChild(opt)
    }
    form.appendChild(select)

    const addInput = (name: string, placeholder: string, type = "text", required = false) => {
      const inp = document.createElement("input")
      inp.name = name
      inp.type = type
      inp.placeholder = placeholder
      inp.required = required
      form.appendChild(inp)
    }
    addInput("guestName", "Dein Name", "text", true)
    addInput("guestEmail", "Deine E-Mail-Adresse", "email", true)
    addInput("guestCompany", "Unternehmen (optional)")
    addInput("notes", "Kurzbeschreibung / Thema (optional)")

    const statusBox = document.createElement("div")
    statusBox.setAttribute("role", "status")
    form.appendChild(statusBox)

    const btn = document.createElement("button")
    btn.type = "submit"
    btn.textContent = data.slots.length > 0 ? "Termin verbindlich buchen" : "Keine freien Slots verfügbar"
    btn.disabled = data.slots.length === 0
    form.appendChild(btn)

    form.addEventListener("submit", async (evt) => {
      evt.preventDefault()
      btn.disabled = true
      statusBox.textContent = ""
      const fd = new FormData(form)
      try {
        const receipt = await this.bookSlot(eventSlug, {
          startsAt: String(fd.get("startsAt") ?? ""),
          guestName: String(fd.get("guestName") ?? ""),
          guestEmail: String(fd.get("guestEmail") ?? ""),
          guestCompany: String(fd.get("guestCompany") ?? ""),
          notes: String(fd.get("notes") ?? ""),
          timezone: tz,
        })
        statusBox.textContent = `Termin gebucht (${receipt.number}).`
        form.reset()
        options?.onBooked?.(receipt)
      } catch (err) {
        const error = err instanceof Error ? err : new Error("Buchung fehlgeschlagen")
        statusBox.textContent = error.message
        options?.onError?.(error)
      } finally {
        btn.disabled = false
      }
    })
    el.appendChild(form)
  }

  /** Gecachte CMS-Inhalte aus Manduo laden (M18 EmDash-CMS). */
  getCMSCollection<T = unknown>(collectionSlug: string, query?: { tag?: string; search?: string }) {
    const q = new URLSearchParams()
    if (query?.tag) q.set("tag", query.tag)
    if (query?.search) q.set("search", query.search)
    const suffix = q.size > 0 ? `?${q.toString()}` : ""
    return this.fetchCached<T>(
      `/v1/public/cms/${encodeURIComponent(this.tenantSlug)}/${encodeURIComponent(collectionSlug)}${suffix}`
    )
  }

  /** Einzelnen CMS-Eintrag (z. B. Blogpost oder Seite) mit ETag-/SWR-Cache laden. */
  getCMSEntry<T = unknown>(collectionSlug: string, entrySlug: string) {
    return this.fetchCached<T>(
      `/v1/public/cms/${encodeURIComponent(this.tenantSlug)}/${encodeURIComponent(collectionSlug)}/${encodeURIComponent(entrySlug)}`
    )
  }

  /** Gecachtes CMS-Navigationsmenü (z. B. "main" oder "footer") abrufen. */
  getCMSMenu<T = unknown>(menuSlug: string) {
    return this.fetchCached<T>(
      `/v1/public/cms-menus/${encodeURIComponent(this.tenantSlug)}/${encodeURIComponent(menuSlug)}`
    )
  }

  /** URL zum RSS-2.0-Feed einer Collection (z. B. "blog"). */
  getCMSRSSUrl(collectionSlug: string) {
    return `${this.baseUrl}/v1/public/cms/${encodeURIComponent(this.tenantSlug)}/${encodeURIComponent(collectionSlug)}/rss.xml`
  }

  /**
   * Initialisiert datenschutzkonformes Analytics (Umami-Stil), DSGVO-Cookie-Banner,
   * Consent-Protokollierung in Manduo sowie optionales Privacy-maskiertes Session Replay.
   */
  async initAnalytics(siteKey: string): Promise<{
    track: (eventName: string, props?: Record<string, unknown>) => Promise<void>
    getConsent: () => { analytics: boolean; replay: boolean; marketing: boolean } | null
  }> {
    interface BannerCfg {
      title: string
      description: string
      privacyUrl: string
      acceptAllLabel: string
      rejectAllLabel: string
      saveLabel: string
      position: string
    }
    interface SiteCfg {
      cookielessDefault: boolean
      respectDnt: boolean
      replayEnabled: boolean
      replaySampleRate: number
      bannerEnabled: boolean
      bannerConfig: BannerCfg
      bannerVersion: number
    }

    const cfg = await this.fetchCached<SiteCfg>(
      `/v1/public/analytics/${encodeURIComponent(siteKey)}/config`
    )
    const storageKey = `${this.prefix}consent:${siteKey}`
    const dntBlocked =
      cfg.respectDnt &&
      typeof navigator !== "undefined" &&
      (navigator.doNotTrack === "1" || (window as unknown as { doNotTrack?: string }).doNotTrack === "1")

    const readConsent = (): {
      consentId: string
      version: number
      analytics: boolean
      replay: boolean
      marketing: boolean
    } | null => {
      if (typeof window === "undefined" || !window.localStorage) return null
      try {
        const raw = window.localStorage.getItem(storageKey)
        return raw ? JSON.parse(raw) : null
      } catch {
        return null
      }
    }

    const saveConsent = async (
      decision: "accept_all" | "reject_all" | "custom",
      prefs: { analytics: boolean; replay: boolean; marketing: boolean }
    ) => {
      const existing = readConsent()
      const consentId =
        existing?.consentId ??
        `cns_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 10)}`
      const stored = { consentId, version: cfg.bannerVersion, ...prefs }
      try {
        window.localStorage.setItem(storageKey, JSON.stringify(stored))
      } catch {
        // Ignorieren
      }
      await fetch(`${this.baseUrl}/v1/public/analytics/${encodeURIComponent(siteKey)}/consent`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          consentId,
          ...prefs,
          decision,
          sourceUrl: typeof window !== "undefined" ? window.location.href : "",
        }),
      }).catch(() => {})
      if (prefs.analytics) void sendEvent("pageview", "")
      if (prefs.replay && cfg.replayEnabled) startReplay()
    }

    const sendEvent = async (
      eventType: "pageview" | "event",
      eventName: string,
      props?: Record<string, unknown>
    ) => {
      if (dntBlocked) return
      const consent = readConsent()
      const allowed = cfg.cookielessDefault || Boolean(consent?.analytics)
      if (!allowed) return
      const params =
        typeof window !== "undefined"
          ? new URLSearchParams(window.location.search)
          : new URLSearchParams()
      await fetch(`${this.baseUrl}/v1/public/analytics/${encodeURIComponent(siteKey)}/collect`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        keepalive: true,
        body: JSON.stringify({
          eventType,
          eventName,
          path: typeof window !== "undefined" ? window.location.pathname : "/",
          referrer: typeof document !== "undefined" ? document.referrer : "",
          utmSource: params.get("utm_source") ?? "",
          utmMedium: params.get("utm_medium") ?? "",
          utmCampaign: params.get("utm_campaign") ?? "",
          language: typeof navigator !== "undefined" ? navigator.language : "",
          screenWidth: typeof window !== "undefined" ? window.innerWidth : 0,
          props: props ?? {},
        }),
      }).catch(() => {})
    }

    let replayStarted = false
    const startReplay = () => {
      if (replayStarted || dntBlocked || typeof window === "undefined") return
      if (Math.random() * 100 > cfg.replaySampleRate) return
      replayStarted = true
      const sessionId = `rpl_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 10)}`
      const startedAt = Date.now()
      const entryPath = window.location.pathname
      let queue: Record<string, unknown>[] = [{ t: 0, type: "navigate", path: entryPath }]
      let lastMove = 0

      const flush = () => {
        if (queue.length === 0) return
        const batch = queue
        queue = []
        void fetch(`${this.baseUrl}/v1/public/analytics/${encodeURIComponent(siteKey)}/replay`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          keepalive: true,
          body: JSON.stringify({
            replaySessionId: sessionId,
            entryPath,
            viewportWidth: window.innerWidth,
            viewportHeight: window.innerHeight,
            durationMs: Date.now() - startedAt,
            events: batch,
          }),
        }).catch(() => {})
      }

      window.addEventListener("mousemove", (e) => {
        const now = Date.now()
        if (now - lastMove < 250) return
        lastMove = now
        queue.push({ t: now - startedAt, type: "move", x: e.clientX, y: e.clientY })
      }, { passive: true })

      window.addEventListener("click", (e) => {
        const target = e.target as HTMLElement | null
        // Datenschutz: niemals Inhalte von Eingabefeldern oder [data-manduo-mask] erfassen!
        const tag = target?.tagName?.toLowerCase() ?? "unknown"
        const masked = tag === "input" || tag === "textarea" || Boolean(target?.closest("[data-manduo-mask]"))
        const label = masked ? "[maskiert]" : (target?.textContent ?? "").trim().slice(0, 48)
        queue.push({ t: Date.now() - startedAt, type: "click", x: e.clientX, y: e.clientY, target: tag, label })
      }, { passive: true })

      window.addEventListener("scroll", () => {
        queue.push({ t: Date.now() - startedAt, type: "scroll", scrollY: Math.round(window.scrollY) })
      }, { passive: true })

      window.setInterval(flush, 5000)
      window.addEventListener("pagehide", flush)
    }

    const existing = readConsent()
    if (existing && existing.version === cfg.bannerVersion) {
      void sendEvent("pageview", "")
      if (existing.replay && cfg.replayEnabled) startReplay()
    } else if (cfg.bannerEnabled && typeof document !== "undefined") {
      // Barrierefreien DSGVO-Cookie-Banner rendern.
      const banner = document.createElement("aside")
      banner.setAttribute("role", "dialog")
      banner.setAttribute("aria-label", cfg.bannerConfig.title)
      banner.style.cssText =
        "position:fixed;bottom:16px;right:16px;z-index:99999;max-width:420px;background:#fff;color:#111827;border:1px solid #e5e7eb;border-radius:12px;padding:18px;box-shadow:0 12px 32px rgba(0,0,0,.14);font-family:system-ui,sans-serif;font-size:14px;line-height:1.45"
      banner.innerHTML = `
        <strong style="display:block;font-size:15px;margin-bottom:6px"></strong>
        <p style="margin:0 0 12px;color:#4b5563"></p>
        <div style="display:flex;flex-direction:column;gap:6px;margin-bottom:12px">
          <label><input type="checkbox" checked disabled /> Technisch notwendig</label>
          <label><input type="checkbox" data-cat="analytics" checked /> Anonyme Statistik</label>
          ${cfg.replayEnabled ? '<label><input type="checkbox" data-cat="replay" /> Session Replay (maskiert)</label>' : ""}
          <label><input type="checkbox" data-cat="marketing" /> Marketing</label>
        </div>
        <div style="display:flex;flex-wrap:wrap;gap:8px;justify-content:flex-end">
          <button type="button" data-act="reject" style="padding:7px 12px;border-radius:8px;border:1px solid #d1d5db;background:#fff;cursor:pointer"></button>
          <button type="button" data-act="save" style="padding:7px 12px;border-radius:8px;border:1px solid #d1d5db;background:#fff;cursor:pointer"></button>
          <button type="button" data-act="accept" style="padding:7px 12px;border-radius:8px;border:none;background:#0052CC;color:#fff;font-weight:600;cursor:pointer"></button>
        </div>`
      banner.querySelector("strong")!.textContent = cfg.bannerConfig.title
      banner.querySelector("p")!.textContent = cfg.bannerConfig.description
      banner.querySelector('[data-act="reject"]')!.textContent = cfg.bannerConfig.rejectAllLabel
      banner.querySelector('[data-act="save"]')!.textContent = cfg.bannerConfig.saveLabel
      banner.querySelector('[data-act="accept"]')!.textContent = cfg.bannerConfig.acceptAllLabel

      const closeWith = (decision: "accept_all" | "reject_all" | "custom", prefs: { analytics: boolean; replay: boolean; marketing: boolean }) => {
        banner.remove()
        void saveConsent(decision, prefs)
      }
      banner.querySelector('[data-act="reject"]')?.addEventListener("click", () =>
        closeWith("reject_all", { analytics: false, replay: false, marketing: false })
      )
      banner.querySelector('[data-act="accept"]')?.addEventListener("click", () =>
        closeWith("accept_all", { analytics: true, replay: cfg.replayEnabled, marketing: true })
      )
      banner.querySelector('[data-act="save"]')?.addEventListener("click", () => {
        const analyticsOn = Boolean(banner.querySelector<HTMLInputElement>('[data-cat="analytics"]')?.checked)
        const replayOn = Boolean(banner.querySelector<HTMLInputElement>('[data-cat="replay"]')?.checked)
        const marketingOn = Boolean(banner.querySelector<HTMLInputElement>('[data-cat="marketing"]')?.checked)
        closeWith("custom", { analytics: analyticsOn, replay: replayOn, marketing: marketingOn })
      })
      document.body.appendChild(banner)
      if (cfg.cookielessDefault) void sendEvent("pageview", "")
    } else {
      void sendEvent("pageview", "")
    }

    return {
      track: (eventName: string, props?: Record<string, unknown>) =>
        sendEvent("event", eventName, props),
      getConsent: () => {
        const c = readConsent()
        return c ? { analytics: c.analytics, replay: c.replay, marketing: c.marketing } : null
      },
    }
  }
}

export function createManduoClient(config: ManduoSDKConfig) {
  return new ManduoClient(config)
}
