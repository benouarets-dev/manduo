"use client"

import { StudioToolbarToggle } from "@/components/documents/document-studio-dialog"
import { RichFormatToolbar } from "@/components/documents/rich-paper-editor"

/** Kopfleiste des Angebots-Studios: Textformatierung sowie Logo-, Falzmarken- und Fenster-Schalter. */
export function QuoteStudioTopBar({
  accentHex,
  onFormatCommand,
  showLogo,
  onShowLogoChange,
  showFoldMarks,
  onShowFoldMarksChange,
  showEnvelopeWindow,
  onShowEnvelopeWindowChange,
}: {
  accentHex?: string
  onFormatCommand: (cmd: string, arg?: string) => void
  showLogo: boolean
  onShowLogoChange: (next: boolean) => void
  showFoldMarks: boolean
  onShowFoldMarksChange: (next: boolean) => void
  showEnvelopeWindow: boolean
  onShowEnvelopeWindowChange: (next: boolean) => void
}) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <RichFormatToolbar accentHex={accentHex} onCommand={onFormatCommand} />
      <div className="h-4 w-px bg-border" />
      <StudioToolbarToggle
        label="Logo"
        active={showLogo}
        onToggle={onShowLogoChange}
      />
      <StudioToolbarToggle
        label="Falzmarken"
        active={showFoldMarks}
        onToggle={onShowFoldMarksChange}
      />
      <StudioToolbarToggle
        label="Fenster"
        active={showEnvelopeWindow}
        onToggle={onShowEnvelopeWindowChange}
      />
    </div>
  )
}
