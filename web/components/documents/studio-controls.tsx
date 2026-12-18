"use client"

// Sammelmodul für die Dokument-Studio-Helfer; die Teile liegen in eigenen Dateien,
// damit bestehende Importe von „studio-controls“ unverändert weiter funktionieren.
export {
  formatDocumentQty,
  formatEUR,
  paginateDocumentRows,
  paperInputClass,
  reorderList,
  STANDARD_DOCUMENT_UNITS,
} from "./studio-format"
export {
  PaperPositionDiscount,
  SearchableCombobox,
  SegmentedSwitch,
  StudioField,
  studioInputClass,
  StudioSection,
  StudioSidebarTabs,
  SwitchRow,
} from "./studio-fields"
export { PositionEditDialog } from "./position-edit-dialog"
export { HeaderSenderControls, InventoryArticlePicker } from "./studio-pickers"
