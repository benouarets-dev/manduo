CREATE TABLE "web_auth" (
  "key_hash" text PRIMARY KEY,
  "kind" text NOT NULL,
  "origin" text NOT NULL,
  "binding_hash" text NOT NULL,
  "payload" text NOT NULL,
  "expires_at" timestamptz NOT NULL
);
-- strata:break
CREATE INDEX "web_auth_expiry" ON "web_auth" ("expires_at");
-- strata:break
ALTER TABLE "web_auth" ENABLE ROW LEVEL SECURITY;
-- strata:break
ALTER TABLE "web_auth" FORCE ROW LEVEL SECURITY;
-- strata:break
CREATE POLICY "web_auth_origin" ON "web_auth" AS PERMISSIVE FOR ALL TO "manduo_app" USING ("origin" = current_setting('app.web_auth_origin', true));
