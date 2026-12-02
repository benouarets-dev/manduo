"use client"

import { DownloadIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { DropdownMenuItem } from "@/components/ui/dropdown-menu"

function csvCell(value: string | number) {
  let cell = String(value)
  if (typeof value === "string" && /^\s*[=+@-]/.test(cell)) cell = "'" + cell
  return '"' + cell.replaceAll('"', '""') + '"'
}

export function PortalCsvExport({
  filename,
  columns,
  rows,
  variant = "outline",
  inMenu = false,
}: {
  filename: string
  columns: string[]
  rows: (string | number)[][]
  variant?: React.ComponentProps<typeof Button>["variant"]
  inMenu?: boolean
}) {
  function download() {
    const content = [columns, ...rows]
      .map((row) => row.map(csvCell).join(";"))
      .join("\r\n")
    const url = URL.createObjectURL(
      new Blob(["\uFEFF", content], { type: "text/csv;charset=utf-8" })
    )
    const link = document.createElement("a")
    link.href = url
    link.download = filename
    link.click()
    window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  if (inMenu) {
    return (
      <DropdownMenuItem onClick={download} disabled={!rows.length}>
        <DownloadIcon aria-hidden /> CSV exportieren
      </DropdownMenuItem>
    )
  }

  return (
    <Button
      variant={variant}
      type="button"
      onClick={download}
      disabled={!rows.length}
    >
      <DownloadIcon aria-hidden /> CSV exportieren
    </Button>
  )
}
