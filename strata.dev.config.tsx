import { mkdir } from "node:fs/promises"
import { dirname, resolve } from "node:path"
import { defineConfig, projectRoot, strata, webAuthSchema } from "./db/strata/web-auth.ts"

export default defineConfig({
  dialect: "sqlite",
  schema: webAuthSchema("sqlite"),
  out: "./db/strata/sqlite",
  async driver() {
    const state = process.env.OPNGW_DEV_OUT
      ? resolve(process.env.OPNGW_DEV_OUT, "../..")
      : resolve(projectRoot, ".opngw/strata-dev")
    await mkdir(state, { recursive: true })
    return strata.openSqlite(resolve(state, "web-auth.sqlite"))
  },
})
