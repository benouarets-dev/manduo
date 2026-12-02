import type { Schemas } from "@/lib/api"

export const maxCartItems = 20

export type MarketplaceCheckoutAttempt = {
  quote: Schemas["MarketplaceCartQuote"]
  key: string
}

type Cart = {
  ids: string[]
  attempt?: MarketplaceCheckoutAttempt
}

export const emptyCartSnapshot = '{"ids":[]}'

export function parseMarketplaceCart(raw: string): Cart {
  try {
    const parsed: Cart = JSON.parse(raw)
    if (!Array.isArray(parsed.ids)) return { ids: [] }
    // Mail-Pakete als UUID, Druckguthaben als „credit:<UUID>“.
    const ids = parsed.ids
      .filter(
        (id) => typeof id === "string" && /^(credit:)?[0-9a-f-]{36}$/i.test(id)
      )
      .slice(0, maxCartItems)
    const mailIds = ids.filter((id) => !id.startsWith("credit:"))
    const creditIds = ids
      .filter((id) => id.startsWith("credit:"))
      .map((id) => id.slice("credit:".length))
    const attempt = parsed.attempt
    const quotes = attempt?.quote?.quotes
    const creditQuotes = attempt?.quote?.creditQuotes ?? []
    if (
      attempt &&
      typeof attempt.key === "string" &&
      Array.isArray(quotes) &&
      Array.isArray(creditQuotes) &&
      quotes.length + creditQuotes.length > 0 &&
      quotes.length === mailIds.length &&
      creditQuotes.length === creditIds.length &&
      quotes.every((quote, index) => quote?.id === mailIds[index]) &&
      creditQuotes.every((quote, index) => quote?.packId === creditIds[index])
    ) {
      return { ids, attempt }
    }
    return { ids }
  } catch {
    return { ids: [] }
  }
}

// A separate cart for each portal account in this browser tab.
export function createMarketplaceCartStore(scope: string) {
  const key = `manduo:marketplace-cart:${scope}`
  const listeners = new Set<() => void>()
  let memory = emptyCartSnapshot
  let useMemory = false

  function getSnapshot() {
    if (!useMemory) {
      try {
        return window.sessionStorage.getItem(key) ?? emptyCartSnapshot
      } catch {
        useMemory = true
      }
    }
    return memory
  }

  return {
    getSnapshot,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
    update(edit: (cart: Cart) => Cart) {
      const cart = edit(parseMarketplaceCart(getSnapshot()))
      memory = cart.ids.length ? JSON.stringify(cart) : emptyCartSnapshot
      if (!useMemory) {
        try {
          if (cart.ids.length) window.sessionStorage.setItem(key, memory)
          else window.sessionStorage.removeItem(key)
        } catch {
          useMemory = true
        }
      }
      for (const listener of listeners) listener()
    },
  }
}
