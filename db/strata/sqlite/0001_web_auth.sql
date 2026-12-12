CREATE TABLE "web_auth" (
  "key_hash" text PRIMARY KEY NOT NULL,
  "kind" text NOT NULL,
  "origin" text NOT NULL,
  "binding_hash" text NOT NULL,
  "payload" text NOT NULL,
  "expires_at" text NOT NULL
);
-- strata:break
CREATE INDEX "web_auth_expiry" ON "web_auth" ("expires_at");
