import { UsersIcon } from "lucide-react"
import type { Metadata } from "next"
import Link from "next/link"
import { notFound } from "next/navigation"

import { ContactsSection } from "@/components/contacts/contacts-section"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { api, type ContactPage } from "@/lib/api"
import { pageQuery } from "@/lib/paging"
import { getPortalMe } from "@/lib/portal"

export const metadata: Metadata = { title: "Mitarbeiter" }

export default async function Page({
  searchParams,
}: PageProps<"/portal/[slug]/employees">) {
  const me = await getPortalMe()
  if (me?.contact.role !== "admin" || me.customer.kind !== "organization")
    notFound()
  const contacts = await api<ContactPage>(
    `/v1/portal/contacts?${pageQuery(await searchParams, "contacts")}`
  )
  return (
    <>
      <PageHeader icon={UsersIcon} title="Mitarbeiter">
        <Button
          variant="outline"
          nativeButton={false}
          render={<Link href="/approval-rules" />}
        >
          Freigaberegel verwalten
        </Button>
      </PageHeader>
      <ContactsSection
        title="Portalzugänge"
        description="Lade Kollegen ein, ändere Rollen oder sperre Zugänge."
        contacts={contacts}
        customer={null}
        self={me.contact.id}
      />
    </>
  )
}
