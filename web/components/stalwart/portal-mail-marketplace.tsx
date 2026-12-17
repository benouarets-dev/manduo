"use client"

import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  ArrowLeftIcon,
  ArrowRightIcon,
  BoxesIcon,
  CoinsIcon,
  HardDriveIcon,
  InfoIcon,
  KeyRoundIcon,
  MailIcon,
  MinusIcon,
  PlusIcon,
  ShoppingCartIcon,
  StoreIcon,
  Trash2Icon,
  XIcon,
} from "lucide-react"
import Link from "next/link"
import { useRouter, useSearchParams } from "next/navigation"
import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  useTransition,
} from "react"
import type { ReactNode } from "react"
import { flushSync } from "react-dom"
import { toast } from "sonner"

import { SetupDialogLayout } from "@/components/create-dialog"
import {
  creditCartId,
  CreditProduct,
  PRINT_CREDIT_CATEGORY,
} from "@/components/printing/credit-marketplace"
import { IconTip } from "@/components/icon-tip"
import { ListToolbar } from "@/components/list-toolbar"
import { OptionSelect } from "@/components/option-select"
import { PageHeader } from "@/components/page-header"
import { MailDetailFields } from "@/components/stalwart/mail-details-sheet"
import {
  MailCheckoutPayment,
  storageInterval,
} from "@/components/stalwart/mail-storage-checkout"
import {
  formatMB,
  mailboxBillingCycles,
  packageBillingPeriodNote,
} from "@/components/stalwart/mailbox-cells"
import {
  createMarketplaceCartStore,
  emptyCartSnapshot,
  maxCartItems,
  parseMarketplaceCart,
  type MarketplaceCheckoutAttempt,
} from "@/components/stalwart/marketplace-cart-store"
import {
  previewMailMarketplaceCart,
  purchaseMailMarketplaceCart,
} from "@/components/stalwart/portal-mail-actions"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogPortal,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet"
import type { PrintCreditOffer, Schemas } from "@/lib/api"
import { formatDate } from "@/lib/dates"
import { formatCents } from "@/lib/money"
import { priceTaxNote } from "@/lib/tax-display"
import { cn } from "@/lib/utils"

type Offer = Schemas["MailboxStorageOffer"]

type CartQuote = Schemas["MarketplaceCartQuote"]
type CreditQuote = Schemas["PrintCreditOffer"]

/** Sofort fällige Summe: erste Rechnungen der Pakete plus Druckguthaben. */
function firstPaymentTotal(quote: Pick<CartQuote, "quotes" | "creditQuotes">) {
  return (
    quote.quotes.reduce((sum, q) => sum + q.firstGrossCents, 0) +
    (quote.creditQuotes ?? []).reduce((sum, q) => sum + q.grossCents, 0)
  )
}

/** Gemeinsame Sicht auf Warenkorb-Einträge (Mail-Paket oder Druckguthaben). */
type CartEntry = {
  name: string
  description: string
  displayCents: number
  billingCycle: Offer["billingCycle"]
}

const packageTypes: Record<Offer["kind"], string> = {
  mailbox: "Postfachpaket",
  storage_addon: "Speichererweiterung",
}
const categories = [
  { id: "", label: "Alle Pakete", icon: BoxesIcon },
  { id: "mailbox", label: "Postfachpakete", icon: MailIcon },
  { id: "storage_addon", label: "Speichererweiterungen", icon: HardDriveIcon },
  { id: PRINT_CREDIT_CATEGORY, label: "Druckguthaben", icon: CoinsIcon },
] as const
const getEmptyCartSnapshot = () => emptyCartSnapshot

const catalogMessages = {
  disconnected: "Der Mailserver ist noch nicht verbunden.",
  externally_billed:
    "E-Mail-Pakete werden über die Verwaltung in sevDesk abgerechnet.",
  no_offers: "Zurzeit sind keine E-Mail-Pakete buchbar.",
} as const

function offerDescription(offer: Offer) {
  return offer.kind === "mailbox"
    ? `${offer.mailboxCount} ${offer.mailboxCount === 1 ? "Postfachplatz" : "Postfachplätze"} · ${formatMB(offer.quotaMb)}`
    : `+${formatMB(offer.quotaMb)} Speicher`
}

export function MailMarketplace({
  cartScope,
  marketplace,
  creditOffers = [],
}: {
  cartScope: string
  marketplace: Schemas["PortalMailStorage"]
  /** Druckguthaben; erscheint im selben Raster, eigene Kategorie im Filter. */
  creditOffers?: PrintCreditOffer[]
}) {
  const params = useSearchParams()
  const store = useMemo(
    () => createMarketplaceCartStore(cartScope),
    [cartScope]
  )
  const { ids, attempt } = parseMarketplaceCart(
    useSyncExternalStore(
      store.subscribe,
      store.getSnapshot,
      getEmptyCartSnapshot
    )
  )
  const byId = new Map<string, CartEntry>([
    ...marketplace.offers.map(
      (offer) =>
        [
          offer.id,
          {
            name: offer.name,
            description: offerDescription(offer),
            displayCents: offer.displayCents,
            billingCycle: offer.billingCycle,
          },
        ] as const
    ),
    ...creditOffers.map(
      (offer) =>
        [
          creditCartId(offer.packId),
          {
            name: offer.name,
            description: `Druckguthaben · ${formatCents(offer.creditCents)}`,
            displayCents: offer.grossCents,
            billingCycle: "one_time" as const,
          },
        ] as const
    ),
  ])
  const search = (params.get("q") ?? "")
    .toLocaleLowerCase("de-DE")
    .trim()
    .split(/\s+/)
  const kind = params.get("kind")
  const cycle = params.get("cycle")
  const sort = params.get("sort")
  const offers = marketplace.offers.filter((offer) => {
    if (
      (kind && kind !== offer.kind) ||
      (cycle && cycle !== offer.billingCycle)
    )
      return false
    const text = [
      offer.name,
      offer.description,
      offerDescription(offer),
      packageTypes[offer.kind],
      storageInterval[offer.billingCycle],
    ]
      .join(" ")
      .toLocaleLowerCase("de-DE")
    return search.every((term) => text.includes(term))
  })
  // Druckguthaben: einmalig, ohne Speicher; Rhythmus-Filter blendet es nur bei „einmalig“ ein.
  const credits = creditOffers.filter((offer) => {
    if (
      (kind && kind !== PRINT_CREDIT_CATEGORY) ||
      (cycle && cycle !== "one_time")
    )
      return false
    const text = [offer.name, "Druckguthaben Druckservice"]
      .join(" ")
      .toLocaleLowerCase("de-DE")
    return search.every((term) => text.includes(term))
  })
  if (sort === "name") {
    credits.sort((a, b) =>
      a.name.localeCompare(b.name, "de", { numeric: true })
    )
  }
  const visibleCategories = categories.filter(
    ({ id }) => id !== PRINT_CREDIT_CATEGORY || creditOffers.length > 0
  )
  const collator = new Intl.Collator("de", { numeric: true })
  if (sort === "name") {
    offers.sort((a, b) => collator.compare(a.name, b.name))
  } else if (sort === "storage_asc" || sort === "storage_desc") {
    const direction = sort === "storage_asc" ? 1 : -1
    offers.sort(
      (a, b) =>
        direction * (a.quotaMb - b.quotaMb) || collator.compare(a.name, b.name)
    )
  }

  const offersByPackage = new Map<string, Offer[]>()
  for (const offer of offers) {
    const id = offer.familyId ?? offer.id
    const tariffs = offersByPackage.get(id)
    if (tariffs) tariffs.push(offer)
    else offersByPackage.set(id, [offer])
  }

  function addOffer(id: string) {
    store.update((cart) =>
      !cart.attempt && cart.ids.length < maxCartItems
        ? { ids: [...cart.ids, id] }
        : cart
    )
  }

  return (
    <div className="space-y-5">
      <MarketplaceCheckout
        ids={ids}
        byId={byId}
        attempt={attempt}
        onAttempt={(attempt) => store.update((cart) => ({ ...cart, attempt }))}
        onAdd={addOffer}
        onRemove={(id, all) =>
          store.update((cart) => {
            if (cart.attempt) return cart
            const last = cart.ids.lastIndexOf(id)
            return {
              ids: cart.ids.filter((item, index) =>
                all ? item !== id : index !== last
              ),
            }
          })
        }
        onPurchased={() => {
          store.update(() => ({ ids: [] }))
        }}
        navigation={
          <Button
            variant="outline"
            nativeButton={false}
            render={<Link href="/licenses" />}
          >
            <KeyRoundIcon aria-hidden /> Meine Lizenzen
          </Button>
        }
      >
        <div className="space-y-5">
          {marketplace.availability === "available" ||
          creditOffers.length > 0 ? (
            <>
              <nav
                aria-label="Paketkategorien"
                className="flex flex-wrap gap-2"
              >
                {visibleCategories.map(({ id, label, icon: Icon }) => {
                  const active = (kind ?? "") === id
                  const count =
                    new Set(
                      marketplace.offers
                        .filter((offer) => !id || offer.kind === id)
                        .map((offer) => offer.familyId ?? offer.id)
                    ).size +
                    (!id || id === PRINT_CREDIT_CATEGORY
                      ? creditOffers.length
                      : 0)
                  const next = new URLSearchParams(params)
                  if (id) next.set("kind", id)
                  else next.delete("kind")
                  const query = next.toString()
                  return (
                    <Button
                      key={id}
                      size="sm"
                      variant={active ? "secondary" : "outline"}
                      className={cn(
                        active &&
                          "border-primary/25 bg-primary/10 text-primary hover:bg-primary/15"
                      )}
                      nativeButton={false}
                      render={
                        <Link
                          href={
                            query ? `/marketplace?${query}` : "/marketplace"
                          }
                          scroll={false}
                          aria-current={active ? "true" : undefined}
                        />
                      }
                    >
                      <Icon aria-hidden /> {label}
                      <span className="text-xs tabular-nums opacity-70">
                        {count}
                      </span>
                    </Button>
                  )
                })}
              </nav>
              <div className="@max-[36rem]:[&>form]:flex-col @max-[36rem]:[&>form]:items-stretch">
                <ListToolbar list="mailMarketplace" />
              </div>
              {offers.length + credits.length ? (
                <ul className="grid gap-4 @min-[34rem]:grid-cols-2 @min-[50rem]:grid-cols-3">
                  {[...offersByPackage].map(([id, tariffs]) => (
                    <MarketplaceProduct
                      key={id}
                      tariffs={tariffs}
                      cartIds={ids}
                      canAdd={!attempt && ids.length < maxCartItems}
                      onAdd={(offer) => {
                        addOffer(offer.id)
                        toast.success(
                          `${offer.name} zum Warenkorb hinzugefügt.`
                        )
                      }}
                    />
                  ))}
                  {credits.map((offer) => (
                    <CreditProduct
                      key={offer.packId}
                      offer={offer}
                      quantity={
                        ids.filter((id) => id === creditCartId(offer.packId))
                          .length
                      }
                      canAdd={!attempt && ids.length < maxCartItems}
                      onAdd={() => {
                        addOffer(creditCartId(offer.packId))
                        toast.success(
                          `${offer.name} zum Warenkorb hinzugefügt.`
                        )
                      }}
                    />
                  ))}
                </ul>
              ) : (
                <p className="rounded-xl border bg-card px-5 py-7 text-sm text-muted-foreground">
                  Keine Pakete für diese Suche und Filter gefunden.
                </p>
              )}
            </>
          ) : (
            <p className="rounded-xl border bg-card px-5 py-7 text-sm text-muted-foreground">
              {catalogMessages[marketplace.availability]}
            </p>
          )}
        </div>
      </MarketplaceCheckout>
    </div>
  )
}

function MarketplaceProduct({
  tariffs,
  cartIds,
  canAdd,
  onAdd,
}: {
  tariffs: Offer[]
  cartIds: string[]
  canAdd: boolean
  onAdd: (offer: Offer) => void
}) {
  const [picked, setPicked] = useState("")
  const offer = tariffs.find(({ id }) => id === picked) ?? tariffs[0]
  const quantity = cartIds.filter((id) => id === offer.id).length
  const mailbox = offer.kind === "mailbox"
  const Icon = mailbox ? MailIcon : HardDriveIcon
  const taxNote = priceTaxNote(offer.taxRegime, offer.taxCents)

  return (
    <li className="flex min-w-0 flex-col overflow-hidden rounded-xl border bg-card shadow-xs hover:shadow-sm motion-safe:transition-shadow">
      <div
        className={cn(
          "flex min-h-28 flex-wrap items-center justify-between gap-3 border-b px-5 py-4",
          mailbox
            ? "border-border bg-muted/80 text-foreground dark:bg-foreground/40 dark:text-muted-foreground"
            : "border-border bg-muted/80 text-foreground dark:bg-foreground/40 dark:text-muted-foreground"
        )}
      >
        <div className="grid size-11 shrink-0 place-items-center rounded-xl border border-current/15 bg-background/60">
          <Icon aria-hidden className="size-5" />
        </div>
        <div className="text-right">
          <div className="text-[0.6875rem] font-medium">
            {packageTypes[offer.kind]}
          </div>
          <p className="text-3xl leading-tight font-semibold tracking-tight tabular-nums">
            {mailbox ? "" : "+"}
            {formatMB(offer.quotaMb)}
          </p>
        </div>
      </div>
      <div className="flex flex-1 flex-col gap-4 p-4 sm:p-5">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0 space-y-1.5">
            <h2 className="text-base leading-snug font-semibold wrap-anywhere">
              {offer.name}
            </h2>
            {mailbox && (
              <p className="text-sm text-muted-foreground">
                {offer.mailboxCount}{" "}
                {offer.mailboxCount === 1 ? "Postfachplatz" : "Postfachplätze"}
              </p>
            )}
          </div>
          <MarketplacePackageDetails offer={offer} />
        </div>
        {offer.description && (
          <p className="line-clamp-2 text-sm wrap-anywhere text-muted-foreground">
            {offer.description}
          </p>
        )}
      </div>
      <div className="space-y-3 border-t p-4 sm:px-5 sm:pb-5">
        {tariffs.length > 1 && (
          <OptionSelect
            aria-label="Abrechnungsrhythmus"
            className="w-full"
            value={offer.id}
            onValueChange={setPicked}
          >
            {tariffs.map((tariff) => (
              <option key={tariff.id} value={tariff.id}>
                {mailboxBillingCycles[tariff.billingCycle]}
              </option>
            ))}
          </OptionSelect>
        )}
        <div>
          <p className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
            <span className="text-2xl font-semibold tracking-tight tabular-nums">
              {formatCents(offer.displayCents)}
            </span>
            <span className="text-sm text-muted-foreground">
              {storageInterval[offer.billingCycle]}
            </span>
          </p>
          {taxNote && (
            <p className="text-xs text-muted-foreground">{taxNote}</p>
          )}
        </div>
        <Button
          className="w-full"
          disabled={!canAdd}
          onClick={() => onAdd(offer)}
          aria-label={`${offer.name} · ${mailboxBillingCycles[offer.billingCycle]} in den Warenkorb legen`}
        >
          <ShoppingCartIcon aria-hidden /> In den Warenkorb
          {quantity > 0 && (
            <span
              className="rounded-sm bg-primary-foreground/15 px-1.5 text-xs tabular-nums"
              aria-label={`${quantity} im Warenkorb`}
            >
              {quantity}
            </span>
          )}
        </Button>
      </div>
    </li>
  )
}

function MarketplacePackageDetails({ offer }: { offer: Offer }) {
  const taxNote = priceTaxNote(offer.taxRegime, offer.taxCents)
  const fields: [string, React.ReactNode][] = [
    [
      offer.kind === "mailbox" ? "Gesamtspeicher" : "Zusätzlicher Speicher",
      formatMB(offer.quotaMb),
    ],
    [
      "Tarif",
      `${formatCents(offer.displayCents)} ${storageInterval[offer.billingCycle]}`,
    ],
  ]
  if (offer.kind === "mailbox")
    fields.unshift(["Postfachplätze", offer.mailboxCount])
  if (offer.unit) fields.push(["Einheit", offer.unit])
  if (taxNote) fields.push(["Steuerausweis", taxNote])

  return (
    <Dialog>
      <IconTip label={`Details für ${offer.name}`}>
        <DialogTrigger
          render={<Button type="button" variant="ghost" size="icon-sm" />}
        >
          <InfoIcon aria-hidden />
        </DialogTrigger>
      </IconTip>
      <DialogContent className="max-h-[85dvh] overflow-y-auto p-5 sm:max-w-lg sm:p-6">
        <DialogHeader className="pr-8">
          <DialogTitle className="wrap-anywhere">{offer.name}</DialogTitle>
          <DialogDescription>{packageTypes[offer.kind]}</DialogDescription>
        </DialogHeader>
        {offer.description && (
          <p className="text-sm wrap-anywhere whitespace-pre-wrap">
            {offer.description}
          </p>
        )}
        <MailDetailFields title="Leistung und Preis" fields={fields} />
        <section className="space-y-2 text-sm">
          <h3 className="font-medium">Abrechnung und Zuweisung</h3>
          <p className="text-muted-foreground">
            {packageBillingPeriodNote[offer.billingCycle]}
          </p>
          <p className="text-muted-foreground">
            {offer.kind === "mailbox"
              ? "Nach Zahlung kannst du freie Plätze bestehenden Postfächern zuweisen oder neue Postfächer anlegen."
              : "Nach Zahlung kannst du den zusätzlichen Speicher einem geeigneten Postfach zuweisen."}
          </p>
        </section>
      </DialogContent>
    </Dialog>
  )
}

function MarketplaceCheckout({
  ids,
  byId,
  attempt,
  onAttempt,
  onAdd,
  onRemove,
  onPurchased,
  navigation,
  children,
}: {
  ids: string[]
  byId: Map<string, CartEntry>
  attempt?: MarketplaceCheckoutAttempt
  onAttempt: (attempt?: MarketplaceCheckoutAttempt) => void
  onAdd: (id: string) => void
  onRemove: (id: string, all: boolean) => void
  onPurchased: () => void
  navigation: ReactNode
  children: ReactNode
}) {
  const router = useRouter()
  const [basketOpen, setBasketOpen] = useState(false)
  const [open, setOpen] = useState(false)
  const [checkoutStep, setCheckoutStep] = useState(0)
  const checkoutId = useId()
  const checkoutRoot = useRef<HTMLDivElement>(null)
  const mobileCartButton = useRef<HTMLButtonElement>(null)
  const desktopCheckoutButton = useRef<HTMLButtonElement>(null)
  const shopNavigation = useRef<HTMLDivElement>(null)
  const checkoutFromSheet = useRef(false)
  const [checkout, setCheckout] = useState<MarketplaceCheckoutAttempt>()
  const [cartPreview, setCartPreview] = useState<{
    key: string
    total: number | null
  }>()
  const [error, setError] = useState("")
  const [pending, start] = useTransition()
  const groups = new Map<string, number>()
  for (const id of ids) {
    groups.set(id, (groups.get(id) ?? 0) + 1)
  }
  const selected = attempt ?? checkout
  const quotes = selected?.quote.quotes
  const creditQuotes = selected?.quote.creditQuotes ?? []
  const firstQuote = quotes?.[0]
  const hasQuote = Boolean(firstQuote || creditQuotes.length)
  const steps = [
    { id: `${checkoutId}-summary`, label: "Bestellübersicht" },
    { id: `${checkoutId}-payment`, label: "Zahlungsart" },
  ]
  const page = hasQuote ? checkoutStep : 0
  const step = steps[page]
  const unavailable = ids.some((id) => !byId.has(id))
  const cartKey = ids.join(",")
  const previewEnabled = Boolean(cartKey) && !unavailable && !attempt
  const dueNow = attempt
    ? firstPaymentTotal(attempt.quote)
    : previewEnabled && cartPreview?.key === cartKey
      ? cartPreview.total
      : null
  const cannotCheckout = pending || !ids.length || (!attempt && unavailable)
  const tariffTotals = new Map<Offer["billingCycle"], number>()
  for (const [id, quantity] of groups) {
    const offer = byId.get(id)
    if (offer) {
      const { billingCycle, displayCents } = offer
      tariffTotals.set(
        billingCycle,
        (tariffTotals.get(billingCycle) ?? 0) + displayCents * quantity
      )
    }
  }

  useEffect(() => {
    if (!previewEnabled) return
    let cancelled = false
    const timer = window.setTimeout(async () => {
      const result = await previewMailMarketplaceCart(cartKey.split(",")).catch(
        () => null
      )
      if (!cancelled) {
        setCartPreview({
          key: cartKey,
          total:
            result?.ok && result.data ? firstPaymentTotal(result.data) : null,
        })
      }
    }, 200)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [cartKey, previewEnabled])

  function editCart(edit: () => void) {
    edit()
    setCheckout(undefined)
    setError("")
  }

  function openCheckout(fromSheet: boolean) {
    checkoutFromSheet.current = fromSheet
    setBasketOpen(false)
    setCheckoutStep(0)
    setOpen(true)
    if (!attempt) proceed()
  }

  function proceed(confirmed?: MarketplaceCheckoutAttempt) {
    start(async () => {
      setError("")
      try {
        if (!confirmed) {
          const result = await previewMailMarketplaceCart(ids)
          if (!result.ok) {
            setError(result.error)
            return
          }
          if (result.data) {
            setCheckout({ quote: result.data, key: crypto.randomUUID() })
          }
          return
        }
        onAttempt(confirmed)
        const result = await purchaseMailMarketplaceCart(
          confirmed.quote,
          confirmed.key
        )
        if (!result.ok) {
          if (result.rejected) {
            onAttempt(undefined)
            setCheckout(undefined)
            setCheckoutStep(0)
          }
          setError(result.error)
          return
        }
        setOpen(false)
        setCheckout(undefined)
        const onlyCredit = confirmed.quote.quotes.length === 0
        toast.success(
          confirmed.quote.quotes.some(
            ({ payment, firstGrossCents }) =>
              payment === "card" && firstGrossCents > 0
          ) ||
            confirmed.quote.creditQuotes?.some(
              ({ payment, grossCents }) => payment === "card" && grossCents > 0
            )
            ? "Bestellung erfasst. Die Kartenzahlung wird gestartet."
            : onlyCredit
              ? "Bestellung erfasst. Das Guthaben wird nach Zahlungseingang gutgeschrieben."
              : "Bestellung erfasst. Du findest die Pakete unter „Lizenzen“."
        )
        onPurchased()
        router.push(onlyCredit ? "/billing/credit" : "/licenses")
      } catch {
        setError(
          "Die Anfrage konnte nicht abgeschlossen werden. Bitte versuche es erneut."
        )
      }
    })
  }

  const cartItems = (
    <ul className="divide-y">
      {[...groups].map(([id, quantity]) => {
        const offer = byId.get(id)
        const label = offer?.name ?? "Paket nicht verfügbar"
        return (
          <li key={id} className="space-y-2.5 py-3 first:pt-0 last:pb-0">
            <div className="min-w-0">
              <p className="text-sm font-medium break-words">{label}</p>
              <p className="text-xs text-muted-foreground">
                {offer
                  ? offer.description
                  : "Entferne das Paket vor dem Checkout."}
              </p>
            </div>
            <div className="flex items-center gap-1">
              <Button
                size="icon-sm"
                variant="outline"
                aria-label={`Ein Exemplar von ${label} entfernen`}
                disabled={pending}
                onClick={() => editCart(() => onRemove(id, false))}
              >
                <MinusIcon />
              </Button>
              <span className="w-8 text-center text-sm tabular-nums">
                {quantity}
              </span>
              <Button
                size="icon-sm"
                variant="outline"
                aria-label={`Ein Exemplar von ${label} hinzufügen`}
                disabled={pending || !offer || ids.length >= maxCartItems}
                onClick={() => editCart(() => onAdd(id))}
              >
                <PlusIcon />
              </Button>
              <Button
                size="icon-sm"
                variant="ghost"
                aria-label={`${label} aus dem Warenkorb entfernen`}
                disabled={pending}
                onClick={() => editCart(() => onRemove(id, true))}
              >
                <Trash2Icon />
              </Button>
              {offer && (
                <p className="ml-auto text-right text-xs text-muted-foreground">
                  <span className="block font-medium text-foreground tabular-nums">
                    {formatCents(offer.displayCents * quantity)}
                  </span>
                  {storageInterval[offer.billingCycle]}
                </p>
              )}
            </div>
          </li>
        )
      })}
    </ul>
  )

  const basketBody = (fromSheet: boolean) => (
    <>
      <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
        {attempt ? (
          <p className="text-sm text-muted-foreground">
            Die Bestellung wurde gestartet. Du kannst sie im Checkout erneut
            prüfen.
          </p>
        ) : ids.length ? (
          cartItems
        ) : (
          <div className="flex items-start gap-3 rounded-lg border border-dashed p-3">
            <ShoppingCartIcon
              aria-hidden
              className="mt-0.5 size-4 shrink-0 text-muted-foreground"
            />
            <div>
              <p className="text-sm font-medium">Dein Warenkorb ist leer</p>
              <p className="mt-1 text-xs text-muted-foreground">
                Füge ein Paket aus dem Shop hinzu.
              </p>
            </div>
          </div>
        )}
      </div>
      <div className="shrink-0 space-y-3 border-t bg-muted/30 px-4 pt-4 pb-[calc(2rem+env(safe-area-inset-bottom))]">
        {!attempt && !unavailable && tariffTotals.size > 0 && (
          <div className="space-y-1.5">
            <h3 className="text-xs font-medium text-muted-foreground">
              Tarifübersicht
            </h3>
            <dl className="space-y-1 text-sm">
              {[...tariffTotals].map(([cycle, amount]) => (
                <div
                  key={cycle}
                  className="flex items-baseline justify-between gap-2"
                >
                  <dt className="text-muted-foreground">
                    {storageInterval[cycle]}
                  </dt>
                  <dd className="font-medium tabular-nums">
                    {formatCents(amount)}
                  </dd>
                </div>
              ))}
            </dl>
          </div>
        )}
        <Button
          ref={fromSheet ? undefined : desktopCheckoutButton}
          className="w-full justify-start"
          disabled={cannotCheckout}
          onClick={() => openCheckout(fromSheet)}
        >
          {attempt ? "Bestellung prüfen" : "Weiter zum Checkout"}
          <ArrowRightIcon aria-hidden data-icon="inline-end" />
          {dueNow !== null && (
            <span className="ml-auto shrink-0 tabular-nums">
              <span className="sr-only">Fälliger Gesamtbetrag </span>
              {formatCents(dueNow)}
            </span>
          )}
        </Button>
      </div>
    </>
  )

  function goToCheckoutStep(index: number) {
    if (pending || index === page) return
    flushSync(() => setCheckoutStep(index))
    checkoutRoot.current?.scrollTo({ top: 0 })
    document.getElementById(steps[index].id)?.focus()
  }

  function closeCheckout() {
    setOpen(false)
    setCheckout(undefined)
    setError("")
  }

  return (
    <>
      <PageHeader
        title="Marktplatz"
        icon={StoreIcon}
        className="max-md:sticky max-md:top-12 max-md:z-10 max-md:bg-background max-md:py-3 max-sm:[&>div:last-child]:justify-end"
      >
        <div ref={shopNavigation} tabIndex={-1} className="outline-none">
          {navigation}
        </div>
        <Sheet open={basketOpen} onOpenChange={setBasketOpen}>
          <SheetTrigger
            render={
              <Button
                ref={mobileCartButton}
                variant="outline"
                className="md:hidden"
              />
            }
          >
            <ShoppingCartIcon aria-hidden />
            Warenkorb{" "}
            <span
              className="rounded-sm bg-muted px-1.5 text-xs tabular-nums"
              aria-live="polite"
            >
              {ids.length}
            </span>
          </SheetTrigger>
          <SheetContent
            side="right"
            showCloseButton={false}
            finalFocus={open ? false : undefined}
            className="gap-0 data-[side=right]:w-[min(100%,24rem)] data-[side=right]:sm:max-w-96"
          >
            <SheetHeader className="relative shrink-0 border-b pr-12">
              <SheetTitle>Warenkorb</SheetTitle>
              <SheetDescription>
                {ids.length} {ids.length === 1 ? "Paket" : "Pakete"}
              </SheetDescription>
              <SheetClose
                render={
                  <Button
                    type="button"
                    size="icon-sm"
                    variant="ghost"
                    className="absolute top-3 right-3"
                    aria-label="Warenkorb schließen"
                  />
                }
              >
                <XIcon aria-hidden />
              </SheetClose>
            </SheetHeader>
            {basketBody(true)}
          </SheetContent>
        </Sheet>
      </PageHeader>
      <div className="@container min-w-0">{children}</div>
      <aside
        data-slot="marketplace-cart-sidebar"
        aria-label="Warenkorb"
        className="fixed top-12 right-0 bottom-0 z-10 hidden w-(--marketplace-cart-width) flex-col border-l border-sidebar-border bg-sidebar text-sidebar-foreground md:flex"
      >
        <div className="flex min-h-14 shrink-0 items-center justify-between gap-3 border-b border-sidebar-border px-4 py-3">
          <h2 className="flex items-center gap-2 font-semibold">
            <ShoppingCartIcon
              aria-hidden
              className="size-4 text-muted-foreground"
            />
            Warenkorb
          </h2>
          <Badge variant="secondary">
            {ids.length} {ids.length === 1 ? "Paket" : "Pakete"}
          </Badge>
        </div>
        {basketBody(false)}
      </aside>
      <Dialog
        open={open}
        onOpenChange={(value) => {
          if (!value && !pending) closeCheckout()
        }}
      >
        <DialogPortal>
          <DialogPrimitive.Popup
            aria-busy={pending}
            data-slot="create-dialog"
            className="fixed inset-0 z-50 bg-background text-sm text-foreground outline-none data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0"
            finalFocus={() => {
              const button = checkoutFromSheet.current
                ? mobileCartButton.current
                : desktopCheckoutButton.current
              return button?.offsetParent && !button.disabled
                ? button
                : shopNavigation.current
            }}
          >
            <SetupDialogLayout
              title="Checkout"
              root={checkoutRoot}
              steps={hasQuote ? steps : [steps[0]]}
              page={page}
              onStepChange={goToCheckoutStep}
            >
              <section
                aria-labelledby={step.id}
                className="flex flex-col gap-5 rounded-xl border bg-card p-6 shadow-xs sm:p-7"
              >
                <h3
                  id={step.id}
                  tabIndex={-1}
                  className="text-base font-semibold outline-none"
                >
                  {step.label}
                </h3>
                <DialogDescription className="sr-only">
                  {attempt
                    ? "Prüfe die bereits gestartete Bestellung."
                    : "Prüfe Bestellübersicht und Zahlungsart."}
                </DialogDescription>
                {error && (
                  <p
                    role="alert"
                    className="rounded-lg border border-destructive/25 bg-destructive/5 px-3 py-2 text-destructive"
                  >
                    {error}
                  </p>
                )}
                {selected && hasQuote ? (
                  page === 0 ? (
                    <MarketplaceOrderSummary quote={selected.quote} />
                  ) : (
                    <>
                      {firstQuote ? (
                        <MailCheckoutPayment
                          quote={firstQuote}
                          canSeeBilling
                          marketplace
                          embedded
                        />
                      ) : (
                        <CreditPayment quote={creditQuotes[0]} />
                      )}
                      <div className="flex justify-between gap-3 border-t pt-3 font-semibold">
                        <span>Summe der Erstbeträge</span>
                        <span className="tabular-nums">
                          {formatCents(firstPaymentTotal(selected.quote))}
                        </span>
                      </div>
                    </>
                  )
                ) : pending ? (
                  <p role="status" className="text-muted-foreground">
                    Die Preise werden berechnet …
                  </p>
                ) : null}
                <div className="flex flex-wrap justify-between gap-2">
                  <Button
                    variant="outline"
                    disabled={pending}
                    onClick={() => {
                      if (page > 0) {
                        goToCheckoutStep(0)
                      } else {
                        closeCheckout()
                        if (checkoutFromSheet.current) setBasketOpen(true)
                      }
                    }}
                  >
                    <ArrowLeftIcon aria-hidden />
                    {page > 0 ? "Zurück" : "Zurück zum Warenkorb"}
                  </Button>
                  {hasQuote && page === 0 ? (
                    <Button
                      disabled={pending}
                      onClick={() => goToCheckoutStep(1)}
                    >
                      Weiter
                      <ArrowRightIcon aria-hidden data-icon="inline-end" />
                    </Button>
                  ) : (
                    <Button
                      disabled={
                        cannotCheckout ||
                        quotes?.some((quote) => quote.payment === "missing") ||
                        creditQuotes.some(
                          (quote) =>
                            quote.payment === "missing" && quote.grossCents > 0
                        )
                      }
                      onClick={() => proceed(selected)}
                    >
                      {pending
                        ? selected
                          ? "Bestellung wird verarbeitet …"
                          : "Preise werden berechnet …"
                        : attempt
                          ? "Bestellung erneut prüfen"
                          : selected
                            ? "Zahlungspflichtig bestellen"
                            : "Preise erneut berechnen"}
                    </Button>
                  )}
                </div>
              </section>
            </SetupDialogLayout>
            <DialogClose
              render={
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  className="absolute top-4 right-4"
                  aria-label="Checkout schließen"
                  disabled={pending}
                />
              }
            >
              <XIcon aria-hidden />
            </DialogClose>
          </DialogPrimitive.Popup>
        </DialogPortal>
      </Dialog>
    </>
  )
}

/** Zahlungsart, wenn nur Druckguthaben im Warenkorb liegt. */
function CreditPayment({ quote }: { quote: CreditQuote }) {
  return (
    <div className="space-y-2 text-sm">
      <p>
        {quote.payment === "card"
          ? `Die Rechnung wird von deiner Karte •••• ${quote.cardLastFour} abgebucht.`
          : quote.payment === "sepa"
            ? "Du zahlst die Rechnung per Überweisung innerhalb von 7 Tagen."
            : "Für dieses Konto ist keine Zahlungsmethode hinterlegt."}
      </p>
      {quote.payment === "missing" && (
        <p className="text-muted-foreground">
          Hinterlege zuerst unter{" "}
          <Link
            href="/billing/payment-method"
            className="font-medium underline underline-offset-4"
          >
            Zahlungsmethode
          </Link>{" "}
          eine Karte.
        </p>
      )}
      <p className="text-muted-foreground">
        Das Guthaben wird nach Zahlungseingang gutgeschrieben.
      </p>
    </div>
  )
}

function MarketplaceOrderSummary({ quote }: { quote: CartQuote }) {
  const { quotes } = quote
  const credits = quote.creditQuotes ?? []
  const total = firstPaymentTotal(quote)
  return (
    <div>
      <ul className="divide-y">
        {quotes.map((quote, index) => {
          const firstTaxNote = priceTaxNote(
            quote.firstTaxRegime,
            quote.firstTaxCents
          )
          const renewalTaxNote = priceTaxNote(quote.taxRegime, quote.taxCents)
          return (
            <li key={`${quote.id}-${index}`} className="space-y-2 py-3 text-sm">
              <p className="font-medium break-words">{quote.name}</p>
              <dl className="space-y-1">
                <div className="flex justify-between gap-3">
                  <dt className="text-muted-foreground">
                    Erste Rechnung · {formatDate(quote.startOn)}
                    {firstTaxNote && (
                      <span className="block text-xs">{firstTaxNote}</span>
                    )}
                  </dt>
                  <dd className="text-right font-medium tabular-nums">
                    {formatCents(quote.firstGrossCents)}
                  </dd>
                </div>
                {quote.renewsOn && (
                  <div className="flex justify-between gap-3 text-xs text-muted-foreground">
                    <dt>Ab {formatDate(quote.renewsOn)}</dt>
                    <dd className="text-right">
                      {formatCents(quote.fullGrossCents)}{" "}
                      {storageInterval[quote.billingCycle]}
                      {renewalTaxNote && (
                        <span className="block">{renewalTaxNote}</span>
                      )}
                    </dd>
                  </div>
                )}
              </dl>
            </li>
          )
        })}
        {credits.map((credit, index) => {
          const taxNote = priceTaxNote(credit.taxRegime, credit.taxCents)
          return (
            <li
              key={`credit-${credit.packId}-${index}`}
              className="space-y-2 py-3 text-sm"
            >
              <p className="font-medium break-words">{credit.name}</p>
              <dl>
                <div className="flex justify-between gap-3">
                  <dt className="text-muted-foreground">
                    Rechnung · {formatDate(credit.date)} ·{" "}
                    {formatCents(credit.creditCents)} Guthaben
                    {taxNote && (
                      <span className="block text-xs">{taxNote}</span>
                    )}
                  </dt>
                  <dd className="text-right font-medium tabular-nums">
                    {formatCents(credit.grossCents)}
                  </dd>
                </div>
              </dl>
            </li>
          )
        })}
      </ul>
      <div className="flex justify-between gap-3 border-t pt-3 text-sm font-semibold">
        <span>Summe der Erstbeträge</span>
        <span className="tabular-nums">{formatCents(total)}</span>
      </div>
    </div>
  )
}
