import type { ContactRole } from "@/lib/api"

export const roles: Record<ContactRole, string> = {
  admin: "Admin",
  employee: "Mitarbeiter",
  accounting: "Buchhaltung",
  readonly: "Nur Lesen",
}
