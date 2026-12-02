"use client"

import { MailIcon, Maximize2Icon, Minimize2Icon } from "lucide-react"
import * as React from "react"

import { Button } from "@/components/ui/button"
import type { BillingProfile, Branding } from "@/lib/api"

/** Exakte DIN-A4-Maße (210 × 297 mm bei 96 DPI ≈ 794 × 1123 px; 1 mm ≈ 3,781 px). */
const A4_WIDTH = 794
const A4_HEIGHT = 1123
export const A4_PAGE1_CONTENT_HEIGHT = 588 // 960 - 372
export const A4_CONT_CONTENT_HEIGHT = 775 // 960 - 185
const A4_CONTRACT_PAGE1_CONTENT_HEIGHT = 824 // 960 - 136

function formatIBAN(iban?: string | null): string {
  const compact = (iban ?? "").replace(/\s+/g, "").toUpperCase()
  if (!compact) return ""
  return compact.replace(/(.{4})(?=.)/g, "$1 ")
}

/**
 * Maßstabsgetreues DIN-5008-Form-B-A4-Geschäftspapier als eigenständige Einzelseite.
 * Jede Seite besitzt ihren eigenen, nach unten sauber begrenzten Inhaltsbereich (kein Überlaufen
 * in Seitenzahl/Footer und kein seitenübergreifender Einzel-Textblock).
 */
export function A4SheetPreview({
  branding,
  profile,
  headerExtra,
  senderLine,
  recipient,
  metaRows,
  showLogo = true,
  showFoldMarksOverride,
  showEnvelopeWindowOverride,
  onEnvelopeWindowChange,
  pageNumber = 1,
  totalPages = 1,
  continuation = false,
  contractMode = false,
  compactFooter,
  contentRef,
  children,
}: {
  branding?: Branding | null
  profile?: BillingProfile | null
  headerExtra?: React.ReactNode
  senderLine?: string
  recipient?: React.ReactNode
  metaRows?: { label: string; value: React.ReactNode }[]
  showLogo?: boolean
  showFoldMarksOverride?: boolean
  showEnvelopeWindowOverride?: boolean
  onEnvelopeWindowChange?: (next: boolean) => void
  pageNumber?: number
  totalPages?: number
  /** Folgeseite (Seite 2, 3, …): ohne Anschriftenfeld/Infoblock, Inhaltsbereich startet unterhalb des Logos. */
  continuation?: boolean
  /** Vertragsmodus (Seite 1 ohne Brief-Anschriftenfenster, volle Breite ab Kopfbereich). */
  contractMode?: boolean
  /** Schlichte Fußzeile statt Briefbogen: Zeilen unten links, Seitenzahl rechts (Verträge). */
  compactFooter?: string[]
  /** Optionaler Ref auf den inneren Inhaltsbereich (für seitenbezogene Höhenmessung). */
  contentRef?: (el: HTMLDivElement | null) => void
  children: React.ReactNode
}) {
  const containerRef = React.useRef<HTMLDivElement>(null)
  const [containerWidth, setContainerWidth] = React.useState<number>(640)
  const [zoomFull, setZoomFull] = React.useState(false)
  const [internalEnvelopeWindow, setInternalEnvelopeWindow] =
    React.useState(false)

  const showEnvelopeWindow =
    showEnvelopeWindowOverride ?? internalEnvelopeWindow
  const toggleEnvelopeWindow = () => {
    const next = !showEnvelopeWindow
    if (onEnvelopeWindowChange) {
      onEnvelopeWindowChange(next)
    } else {
      setInternalEnvelopeWindow(next)
    }
  }

  React.useEffect(() => {
    const el = containerRef.current
    if (!el) return
    const update = () => {
      const next = el.clientWidth
      if (next > 0) setContainerWidth(next)
    }
    update()
    const observer = new ResizeObserver(update)
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  const fitScale = Math.min(1, Math.max(0.35, (containerWidth - 16) / A4_WIDTH))
  const scale = zoomFull ? 1 : fitScale

  const accent = branding?.accent || "#0052CC"
  const secondary = branding?.secondary || "#111827"
  const showFoldMarks = showFoldMarksOverride ?? branding?.showFoldMarks ?? true
  const logoSrc = branding?.hasUploadedLogo
    ? `/settings/branding/logo?v=${encodeURIComponent(branding.logoMime || "1")}`
    : branding?.logoUrl || null

  const companyName = profile?.name || "Ihr Unternehmen"
  const resolvedSenderLine =
    senderLine ||
    branding?.senderLine ||
    [
      companyName,
      profile?.street,
      [profile?.postalCode, profile?.city].filter(Boolean).join(" "),
    ]
      .filter(Boolean)
      .join(", ")

  return (
    <div className="group/sheet relative">
      {/* Hover-only schwebende Werkzeugleiste – verschiebt das Dokument um 0 px */}
      <div className="no-print pointer-events-none absolute top-2 right-3 left-3 z-30 flex items-center justify-between opacity-0 transition-opacity duration-150 group-hover/sheet:opacity-100 focus-within:opacity-100">
        <div className="pointer-events-auto flex items-center gap-2 rounded-full border bg-background/90 px-2.5 py-1 text-[11px] text-muted-foreground shadow-sm backdrop-blur">
          <span>
            Seite {pageNumber} / {totalPages}
          </span>
          <span className="font-mono tabular-nums">
            {Math.round(scale * 100)} %
          </span>
          {headerExtra}
        </div>
        <div className="pointer-events-auto flex items-center gap-1 rounded-full border bg-background/90 p-0.5 shadow-sm backdrop-blur">
          {!continuation && !contractMode && (
            <Button
              type="button"
              variant={showEnvelopeWindow ? "secondary" : "ghost"}
              size="sm"
              className="h-6 rounded-full px-2 text-[11px]"
              onClick={toggleEnvelopeWindow}
            >
              <MailIcon aria-hidden className="size-3" />
              Umschlagfenster
            </Button>
          )}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-6 rounded-full px-2 text-[11px]"
            onClick={() => setZoomFull((z) => !z)}
          >
            {zoomFull ? (
              <>
                <Minimize2Icon aria-hidden className="size-3" />
                Einpassen
              </>
            ) : (
              <>
                <Maximize2Icon aria-hidden className="size-3" />
                100 %
              </>
            )}
          </Button>
        </div>
      </div>

      <div
        ref={containerRef}
        className={`w-full py-1 ${zoomFull ? "overflow-x-auto" : "overflow-hidden"}`}
      >
        <div
          className="mx-auto"
          style={{
            width: Math.ceil(A4_WIDTH * scale),
            height: Math.ceil(A4_HEIGHT * scale),
          }}
        >
          <div
            data-print-sheet="a4"
            className="relative bg-white shadow-lg ring-1 ring-slate-900/10"
            style={{
              width: A4_WIDTH,
              height: A4_HEIGHT,
              transform: `scale(${scale})`,
              transformOrigin: "top left",
              color: secondary,
              fontFamily: "Arial, 'Helvetica Neue', Helvetica, sans-serif",
            }}
          >
            {/* DIN 5008 Form B Falz- & Lochmarken (105 mm / 148,5 mm / 210 mm) */}
            {showFoldMarks && (
              <>
                <span
                  aria-hidden
                  className="pointer-events-none absolute left-0 h-px w-[19px] bg-slate-500"
                  style={{ top: 397 }}
                />
                <span
                  aria-hidden
                  className="pointer-events-none absolute left-0 h-px w-[30px] bg-slate-500"
                  style={{ top: 561 }}
                />
                <span
                  aria-hidden
                  className="pointer-events-none absolute left-0 h-px w-[19px] bg-slate-500"
                  style={{ top: 794 }}
                />
              </>
            )}

            {/* Optionales DIN-680-Umschlagfenster-Overlay (nur auf Seite 1 im Briefmodus) */}
            {!continuation && !contractMode && showEnvelopeWindow && (
              <div
                aria-hidden
                className="no-print pointer-events-none absolute z-20 rounded-sm border-2 border-dashed border-sky-500/80 bg-sky-500/5"
                style={{ left: 76, top: 170, width: 340, height: 170 }}
              >
                <span className="absolute -top-4 left-1 rounded bg-sky-600 px-1.5 py-0.5 text-[9px] font-medium text-white">
                  DIN-lang-Umschlagfenster (20–110 × 45–90 mm)
                </span>
              </div>
            )}

            {/* Logo oben rechts: vertikal exakt mittig zwischen oberem Seitenrand (0 px) und Info-Block (189 px = 50 mm) */}
            {showLogo && (
              <div
                className="absolute flex items-center justify-end"
                style={{ top: 0, right: 76, maxWidth: 159, height: 189 }}
              >
                {logoSrc ? (
                  /* eslint-disable-next-line @next/next/no-img-element */
                  <img
                    src={logoSrc}
                    alt="Unternehmenslogo"
                    className="max-h-[68px] max-w-[159px] object-contain"
                  />
                ) : (
                  <span
                    className="text-sm font-semibold tracking-tight"
                    style={{ color: accent }}
                  >
                    {companyName}
                  </span>
                )}
              </div>
            )}

            {/* DIN-5008-Form-B-Anschriftenfeld & rechter Informationsblock (nur Seite 1 im Briefmodus) */}
            {!continuation && !contractMode && (
              <>
                <div
                  className="absolute"
                  style={{ left: 95, top: 202, width: 302 }}
                >
                  {resolvedSenderLine ? (
                    <p className="truncate text-[9px] leading-[1.3] text-slate-500">
                      {resolvedSenderLine}
                    </p>
                  ) : (
                    <p className="text-[9px] leading-[1.3] text-amber-700">
                      Unternehmensdaten unter Einstellungen → Unternehmen
                      ergänzen
                    </p>
                  )}
                  <div
                    className="text-[13px] leading-[1.35] text-slate-900"
                    style={{ marginTop: 6 }}
                  >
                    {recipient}
                  </div>
                </div>

                <dl
                  className="absolute grid grid-cols-[117px_1fr] gap-x-2 gap-y-1 text-[11px] leading-[1.4]"
                  style={{ left: 473, right: 76, top: 189 }}
                >
                  {(metaRows ?? []).map((row) => (
                    <React.Fragment key={row.label}>
                      <dt className="truncate text-slate-600">{row.label}</dt>
                      <dd className="text-right font-medium text-slate-900">
                        {row.value}
                      </dd>
                    </React.Fragment>
                  ))}
                </dl>
              </>
            )}

            {/* Eigenständiger Hauptinhaltsbereich dieser Seite (endet streng über der Seitenzahl bei 960 px) */}
            <div
              ref={contentRef}
              className="absolute text-[12.5px] leading-[1.55]"
              style={{
                top:
                  contractMode && !continuation
                    ? 136
                    : continuation
                      ? 185
                      : 372,
                left: 95,
                right: 76,
                height:
                  contractMode && !continuation
                    ? A4_CONTRACT_PAGE1_CONTENT_HEIGHT
                    : continuation
                      ? A4_CONT_CONTENT_HEIGHT
                      : A4_PAGE1_CONTENT_HEIGHT,
                clipPath: "inset(-16px -48px 0px -48px)",
              }}
            >
              {children}
            </div>

            {compactFooter ? (
              <div
                className="absolute flex items-start justify-between text-[10px] leading-[1.5] text-slate-500"
                style={{ left: 95, right: 76, top: 1052 }}
              >
                <div>
                  {compactFooter.map((line) => (
                    <p key={line}>{line}</p>
                  ))}
                </div>
                <p className="tabular-nums">
                  Seite {pageNumber} von {totalPages}
                </p>
              </div>
            ) : (
              <StationeryFooter
                branding={branding}
                profile={profile}
                pageNumber={pageNumber}
                totalPages={totalPages}
              />
            )}
          </div>
        </div>
      </div>
    </div>
  )
}

/** Briefbogen-Fußzeile (4 Spalten) mit Seitenzahl darüber, wie im PDF. */
export function StationeryFooter({
  branding,
  profile,
  pageNumber,
  totalPages,
}: {
  branding?: Branding | null
  profile?: BillingProfile | null
  pageNumber: number
  totalPages: number
}) {
  const accent = branding?.accent || "#0052CC"
  const secondary = branding?.secondary || "#111827"
  const companyName = profile?.name || "Ihr Unternehmen"
  const ownerLabel = branding?.ownerLabel || "Inhaber/-in:"
  const ownerName = branding?.ownerName || profile?.contact || ""
  const registerLine = [branding?.registerCourt, branding?.commercialRegister]
    .filter(Boolean)
    .join(" · ")
  return (
    <div className="absolute" style={{ left: 95, right: 76, top: 980 }}>
      <p
        className="mb-2 text-right text-[10px] leading-none"
        style={{ color: secondary }}
      >
        {pageNumber}/{totalPages}
      </p>
      <div
        className="grid grid-cols-[0.9fr_1.2fr_0.95fr_1.4fr] items-end gap-2.5 text-[9px] leading-[1.48]"
        style={{ color: accent }}
      >
        <div className="min-w-0 break-words">
          <p>{companyName}</p>
          {profile?.street && <p>{profile.street}</p>}
          {(profile?.postalCode || profile?.city) && (
            <p>
              {[profile.postalCode, profile.city].filter(Boolean).join(" ")}
            </p>
          )}
          <p>Deutschland</p>
        </div>
        <div className="min-w-0 break-words">
          {profile?.phone && <p>Tel.: {profile.phone}</p>}
          {profile?.email && <p>E-Mail: {profile.email}</p>}
          {branding?.website && (
            <p>
              Web:{" "}
              {/^https?:\/\//i.test(branding.website)
                ? branding.website
                : `https://${branding.website}`}
            </p>
          )}
        </div>
        <div className="min-w-0 break-words">
          {profile?.taxNumber && <p>Steuer-Nr.: {profile.taxNumber}</p>}
          {profile?.vatId && <p>USt-IdNr.: {profile.vatId}</p>}
          {ownerName && (
            <>
              <p>{ownerLabel}</p>
              <p>{ownerName}</p>
            </>
          )}
          {registerLine && <p>{registerLine}</p>}
        </div>
        <div className="min-w-0 break-words">
          {branding?.bankName && <p>Bank: {branding.bankName}</p>}
          {profile?.iban && (
            <p className="whitespace-nowrap tabular-nums">
              IBAN: {formatIBAN(profile.iban)}
            </p>
          )}
          {branding?.bic && <p>BIC: {branding.bic}</p>}
        </div>
      </div>
    </div>
  )
}
