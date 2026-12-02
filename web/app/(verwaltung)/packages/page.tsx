import type { Metadata } from "next"

import { StalwartPackages } from "@/components/stalwart/stalwart-packages"
import {
  api,
  type ArticlePage,
  type Me,
  type PrintCreditPack,
  type StalwartPackage,
} from "@/lib/api"
import { listSearch } from "@/lib/paging"
import { canManage, optionalFeature } from "@/lib/roles"

export const metadata: Metadata = { title: "Pakete" }

export default async function Page({ searchParams }: PageProps<"/packages">) {
  const [me, packages, params] = await Promise.all([
    api<Me>("/v1/me"),
    optionalFeature(api<{ items: StalwartPackage[] }>("/v1/stalwart/packages")),
    searchParams,
  ])
  const creditPacks = canManage(me)
    ? await optionalFeature(
        api<{ items: PrintCreditPack[] }>("/v1/print/credit-packs")
      )
    : null
  const writable = canManage(me)
  const articles = writable
    ? await optionalFeature(api<ArticlePage>("/v1/articles?limit=200"))
    : null

  return (
    <StalwartPackages
      packages={packages?.items ?? []}
      creditPacks={creditPacks?.items ?? []}
      articles={articles?.items ?? []}
      canManage={writable}
      search={listSearch(params)}
    />
  )
}
