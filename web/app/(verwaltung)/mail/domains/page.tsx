import type { Metadata } from "next"

import { StalwartDirectoryPage } from "@/components/stalwart/stalwart-directory-page"

export const metadata: Metadata = { title: "Domains" }

export default function Page() {
  return <StalwartDirectoryPage view="domains" />
}
