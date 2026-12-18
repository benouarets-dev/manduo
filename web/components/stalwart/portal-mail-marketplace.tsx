"use client"

import {
  BoxesIcon,
  CoinsIcon,
  HardDriveIcon,
  KeyRoundIcon,
  MailIcon,
} from "lucide-react"
import Link from "next/link"
import { useSearchParams } from "next/navigation"
import { useMemo, useSyncExternalStore } from "react"
import { toast } from "sonner"

import {
  creditCartId,
  CreditProduct,
  PRINT_CREDIT_CATEGORY,
} from "@/components/printing/credit-marketplace"
import { ListToolbar } from "@/components/list-toolbar"
import { storageInterval } from "@/components/stalwart/mail-storage-checkout"
import {
  createMarketplaceCartStore,
  emptyCartSnapshot,
  maxCartItems,
  parseMarketplaceCart,
} from "@/components/stalwart/marketplace-cart-store"
import { MarketplaceCheckout } from "@/components/stalwart/marketplace-checkout"
import { MarketplaceProduct } from "@/components/stalwart/marketplace-product"
import {
  offerDescription,
  packageTypes,
  type CartEntry,
  type Offer,
} from "@/components/stalwart/marketplace-shared"
import { Button } from "@/components/ui/button"
import type { PrintCreditOffer, Schemas } from "@/lib/api"
import { formatCents } from "@/lib/money"
import { cn } from "@/lib/utils"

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
