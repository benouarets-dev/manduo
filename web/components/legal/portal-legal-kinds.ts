import type { PortalLegalText } from "@/lib/api"

export const portalLegalLabels: Record<PortalLegalText["kind"], string> = {
  terms: "AGBs",
  privacy: "Datenschutzerklärung",
  imprint: "Impressum",
}
