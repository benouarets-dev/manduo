"use client"

import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import {
  ArrowLeftIcon,
  ArrowRightIcon,
  MinusIcon,
  PlusIcon,
  ShoppingCartIcon,
  StoreIcon,
  Trash2Icon,
  XIcon,
} from "lucide-react"
import { useRouter } from "next/navigation"
import { useEffect, useId, useRef, useState, useTransition } from "react"
import type { ReactNode } from "react"
import { flushSync } from "react-dom"
import { toast } from "sonner"

import { SetupDialogLayout } from "@/components/create-dialog"
import { PageHeader } from "@/components/page-header"
import {
  MailCheckoutPayment,
  storageInterval,
} from "@/components/stalwart/mail-storage-checkout"
import {
  maxCartItems,
  type MarketplaceCheckoutAttempt,
} from "@/components/stalwart/marketplace-cart-store"
import {
  CreditPayment,
  MarketplaceOrderSummary,
} from "@/components/stalwart/marketplace-order-summary"
import {
  firstPaymentTotal,
  type CartEntry,
  type Offer,
} from "@/components/stalwart/marketplace-shared"
import {
  previewMailMarketplaceCart,
  purchaseMailMarketplaceCart,
} from "@/components/stalwart/portal-mail-actions"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogDescription,
  DialogPortal,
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
import { formatCents } from "@/lib/money"

export function MarketplaceCheckout({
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
