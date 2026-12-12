import { join } from "node:path"
import { pathToFileURL } from "node:url"

interface SQLiteDriver {
  execute(query: { sql: string; params: (number | string)[] }): Promise<{ rows: unknown[][] }>
  transaction<T>(work: (tx: SQLiteDriver) => Promise<T>): Promise<T>
}

interface StoredFlow {
  id: string
  kind: string
  origin: string
  binding: string
  payload: string
  expiresAt: string
}

const active = "expires_at > strftime('%Y-%m-%dT%H:%M:%fZ', 'now')"
let driver: Promise<SQLiteDriver> | undefined

async function open(path: string) {
  const dist = process.env.MANDUO_STRATA_DIST
  if (!dist) throw new Error("MANDUO_STRATA_DIST is required for SQLite session storage")
  const moduleUrl = pathToFileURL(join(dist, "index.js")).href
  const strata = (await import(
    /* webpackIgnore: true */ /* turbopackIgnore: true */ moduleUrl
  )) as { openSqlite(path: string): Promise<SQLiteDriver> }
  return strata.openSqlite(path)
}

async function payload(tx: SQLiteDriver, sql: string, params: string[]) {
  const result = await tx.execute({ sql, params })
  const value = result.rows[0]?.[0]
  return typeof value === "string" ? value : null
}

export function localSessionStore() {
  const path = process.env.MANDUO_WEB_AUTH_SQLITE
  if (process.env.NODE_ENV !== "development" || !path) return undefined

  const database = () => (driver ??= open(path))
  return {
    async save(flow: StoredFlow) {
      return (await database()).transaction(async (tx) => {
        await tx.execute({
          sql: `INSERT INTO web_auth (key_hash, kind, origin, binding_hash, payload, expires_at)
                VALUES (?, ?, ?, ?, ?, ?)`,
          params: [flow.id, flow.kind, flow.origin, flow.binding, flow.payload, flow.expiresAt],
        })
        if (flow.kind === "entry" || flow.kind === "pending") {
          await tx.execute({
            sql: `DELETE FROM web_auth WHERE key_hash IN
                    (SELECT key_hash FROM web_auth WHERE origin = ? AND NOT (${active})
                     ORDER BY expires_at LIMIT 100)`,
            params: [flow.origin],
          })
        }
      })
    },
    async take(kind: string, origin: string, id: string, binding?: string) {
      const filter = binding === undefined ? "" : " AND binding_hash = ?"
      const params = binding === undefined ? [id, kind, origin] : [id, kind, origin, binding]
      return payload(
        await database(),
        `DELETE FROM web_auth WHERE key_hash = ? AND kind = ? AND origin = ?${filter}
          AND ${active} RETURNING payload`,
        params,
      )
    },
    async withSession<T>(
      origin: string,
      id: string,
      work: (value: string) => Promise<{ result: T; replacement?: string | null }>,
    ) {
      return (await database()).transaction(async (tx) => {
        const value = await payload(
          tx,
          `SELECT payload FROM web_auth WHERE key_hash = ? AND kind = 'session' AND origin = ?
            AND ${active}`,
          [id, origin],
        )
        if (value === null) return null
        const { result, replacement } = await work(value)
        if (replacement === null) {
          await tx.execute({
            sql: "DELETE FROM web_auth WHERE key_hash = ? AND kind = 'session' AND origin = ?",
            params: [id, origin],
          })
        } else if (replacement !== undefined) {
          await tx.execute({
            sql: "UPDATE web_auth SET payload = ? WHERE key_hash = ? AND kind = 'session' AND origin = ?",
            params: [replacement, id, origin],
          })
        }
        return result
      })
    },
  }
}
