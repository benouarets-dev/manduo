import { createRequire } from "node:module"
import { resolve } from "node:path"

const modulePath = import.meta.url ?? __filename
const requireFromSchema = createRequire(modulePath)
const schemaDir = import.meta.dirname ?? __dirname
export const projectRoot = resolve(schemaDir, "../..")
const dist = resolve(
  process.env.MANDUO_STRATA_DIST ??
    resolve(projectRoot, "../opngw-platform/opngw-strata/dist"),
)

export const strata = requireFromSchema(resolve(dist, "index.js"))
export const { defineConfig } = requireFromSchema(resolve(dist, "migrate/index.js"))

export function webAuthSchema(dialect: "postgres" | "sqlite") {
  const { enableRls, index, policy, sql, table, tenant, text, timestamp } = strata
  return {
    webAuth: table(
      "web_auth",
      {
        keyHash: text().primaryKey(),
        kind: text().notNull(),
        origin: text().notNull(),
        bindingHash: text().notNull(),
        payload: text().notNull(),
        expiresAt: timestamp().notNull(),
      },
      (t) => [
        index("web_auth_expiry").on(t.expiresAt),
        tenant(t.origin, { setting: "app.web_auth_origin", policy: false }),
        ...(dialect === "postgres"
          ? [
              enableRls({ force: true }),
              policy("web_auth_origin", {
                to: "manduo_app",
                using: sql`${t.origin} = current_setting('app.web_auth_origin', true)`,
              }),
            ]
          : []),
      ],
    ),
  }
}
