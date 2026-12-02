import "server-only"

import { webSession } from "./api"

export async function currentAccount(local: { name: string; email: string }) {
  const session = await webSession()
  if (!session?.profile) return local

  const { name, email } = session.profile
  return {
    name: name || email || local.name,
    email: email ?? "",
  }
}
