import { revalidatePath } from "next/cache"

import {
  SettingsCard,
  SettingsRow,
  SettingsSection,
} from "@/components/settings-list"
import { Button } from "@/components/ui/button"
import { api } from "@/lib/api"
import { formatDateTime } from "@/lib/dates"
import { optionalFeature } from "@/lib/roles"

type Connection = {
  id: string
  provider: string
  scopes: string[]
  createdAt: string
}

export async function MCPConnections() {
  const data = await optionalFeature(
    api<{ items: Connection[] }>("/v1/mcp/oauth/connections")
  )
  if (!data) return null
  return (
    <SettingsSection title="Verbundene MCP-Konnektoren">
      {data.items.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          Keine verbundenen Konnektoren.
        </p>
      ) : (
        <SettingsCard>
          {data.items.map((connection) => (
            <SettingsRow
              key={connection.id}
              label={connection.provider}
              subtitle={`Verbunden am ${formatDateTime(connection.createdAt)}`}
            >
              <form action={revoke.bind(null, connection.id)}>
                <Button type="submit" variant="outline" size="sm">
                  Verbindung trennen
                </Button>
              </form>
            </SettingsRow>
          ))}
        </SettingsCard>
      )}
    </SettingsSection>
  )
}

async function revoke(id: string) {
  "use server"
  await api(`/v1/mcp/oauth/connections/${encodeURIComponent(id)}/revoke`, {
    method: "POST",
  })
  revalidatePath("/settings")
}
