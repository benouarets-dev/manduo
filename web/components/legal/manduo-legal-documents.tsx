import "server-only"

import { readFile } from "node:fs/promises"
import { join } from "node:path"

import { LegalMarkdown } from "@/components/legal/legal-markdown"

export async function ManduoLegalDocuments({
  openPrivacy = false,
}: {
  openPrivacy?: boolean
}) {
  const [privacy, avv] = await Promise.all([
    readFile(
      join(process.cwd(), "content/legal/datenschutzerklaerung.md"),
      "utf8"
    ),
    readFile(join(process.cwd(), "content/legal/avv.md"), "utf8"),
  ])

  return (
    <section className="space-y-3" aria-labelledby="manduo-legal">
      <h2 id="manduo-legal" className="text-base font-semibold">
        Manduo-Plattform
      </h2>
      <details
        id="datenschutz-manduo"
        open={openPrivacy}
        className="rounded-xl border bg-card p-4"
      >
        <summary className="cursor-pointer text-sm font-medium">
          Datenschutzerklärung von Manduo
        </summary>
        <LegalMarkdown text={privacy} />
      </details>
      <details id="avv-manduo" className="rounded-xl border bg-card p-4">
        <summary className="cursor-pointer text-sm font-medium">
          Auftragsverarbeitungsvertrag (AVV) von Manduo
        </summary>
        <LegalMarkdown text={avv} />
      </details>
    </section>
  )
}
