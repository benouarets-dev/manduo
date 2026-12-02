import { ApiError, type Me } from "@/lib/api"

export const staffRoles: Record<Me["role"], string> = {
  owner: "Inhaber",
  admin: "Admin",
  sales: "Vertrieb",
  accounting: "Buchhaltung",
  support: "Support",
  readonly: "Nur Lesen",
}

// Nur für die Anzeige; maßgeblich prüft die API.
export const canManage = ({ role }: Me) => role === "owner" || role === "admin"
export const canWriteSales = (me: Me) => canManage(me) || me.role === "sales"
export const canBill = (me: Me) => canManage(me) || me.role === "accounting"

export const canTrack = (me: Me) => me.role !== "readonly"

/** `null` statt Fehler, wenn die Berechtigung fehlt. */
export async function optional<T>(promise: Promise<T>): Promise<T | null> {
  try {
    return await promise
  } catch (error) {
    if (error instanceof ApiError && error.problem.status === 403) return null
    throw error
  }
}

/** `null` statt Fehler, wenn der Endpunkt fehlt oder keine Berechtigung besteht. */
export async function optionalFeature<T>(
  promise: Promise<T>
): Promise<T | null> {
  try {
    return await promise
  } catch (error) {
    if (
      error instanceof ApiError &&
      (error.problem.status === 403 || error.problem.status === 404)
    ) {
      return null
    }
    throw error
  }
}
