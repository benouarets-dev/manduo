"use client"

import Link from "next/link"

import {
  SearchableCombobox,
  StudioField,
  StudioSection,
} from "@/components/documents/studio-controls"
import type { TextTemplate } from "@/lib/api"

/** Sidebar-Abschnitt „Textvorlagen“: Kopf- und Fuß-Textvorlage einfügen. */
export function QuoteTemplatesSection({
  headerTemplates,
  footerTemplates,
  onApplyHeader,
  onApplyFooter,
}: {
  headerTemplates: TextTemplate[]
  footerTemplates: TextTemplate[]
  onApplyHeader: (template: TextTemplate) => void
  onApplyFooter: (template: TextTemplate) => void
}) {
  return (
    <StudioSection
      title="Textvorlagen"
      action={
        <Link
          href="/settings?tab=text-templates"
          className="text-[11px] text-muted-foreground hover:text-foreground hover:underline"
        >
          Verwalten
        </Link>
      }
    >
      <StudioField label="Kopf-Textvorlage (Einleitung)" optional>
        {headerTemplates.length > 0 ? (
          <SearchableCombobox
            ariaLabel="Kopf-Textvorlage auswählen"
            options={headerTemplates.map((t) => ({
              value: t.id,
              label: t.name,
              badge: t.isDefault ? "Standard" : undefined,
            }))}
            value=""
            onChange={(id) => {
              const tpl = headerTemplates.find((t) => t.id === id)
              if (tpl) onApplyHeader(tpl)
            }}
            placeholder="Kopf-Text einfügen …"
            searchPlaceholder="Vorlage suchen …"
          />
        ) : (
          <p className="text-[11px] text-muted-foreground">
            Noch keine Kopf-Textvorlagen angelegt.
          </p>
        )}
      </StudioField>

      <StudioField label="Fuß-Textvorlage (Schlusstext)" optional>
        {footerTemplates.length > 0 ? (
          <SearchableCombobox
            ariaLabel="Fuß-Textvorlage auswählen"
            options={footerTemplates.map((t) => ({
              value: t.id,
              label: t.name,
              badge: t.isDefault ? "Standard" : undefined,
            }))}
            value=""
            onChange={(id) => {
              const tpl = footerTemplates.find((t) => t.id === id)
              if (tpl) onApplyFooter(tpl)
            }}
            placeholder="Fuß-Text einfügen …"
            searchPlaceholder="Vorlage suchen …"
          />
        ) : (
          <p className="text-[11px] text-muted-foreground">
            Noch keine Fuß-Textvorlagen angelegt.
          </p>
        )}
      </StudioField>
    </StudioSection>
  )
}
