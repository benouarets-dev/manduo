import { defineConfig, webAuthSchema } from "./db/strata/web-auth.ts"

export default defineConfig({
  dialect: "postgres",
  schema: webAuthSchema("postgres"),
  out: "./db/strata/postgres",
})
