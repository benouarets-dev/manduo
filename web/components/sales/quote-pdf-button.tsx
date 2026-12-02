import { DownloadIcon } from "lucide-react"

import { Button } from "@/components/ui/button"

export function QuotePDFButton({
  id,
  revision,
  selection,
}: {
  id: string
  revision: number
  selection: number[]
}) {
  const query = new URLSearchParams({
    revision: String(revision),
    selection: selection.join(","),
  })
  return (
    <Button
      variant="outline"
      nativeButton={false}
      render={
        <a href={`/quotes/${encodeURIComponent(id)}/pdf?${query}`} download />
      }
    >
      <DownloadIcon aria-hidden />
      PDF herunterladen
    </Button>
  )
}
