import { TabLinks } from "@/components/ui/tabs"

export function InvoiceNav({ active }: { active: "invoices" | "inbox" }) {
  return (
    <TabLinks
      label="Rechnungsansichten"
      variant="chips"
      items={[
        {
          href: "/invoices",
          label: "Alle Rechnungen",
          active: active === "invoices",
        },
        {
          href: "/invoices/inbox",
          label: "Abrechnungs-Eingang",
          active: active === "inbox",
        },
      ]}
    />
  )
}
