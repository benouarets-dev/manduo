import { createHash, randomBytes } from "node:crypto"
import { EncryptJWT, jwtDecrypt } from "jose"
import postgres from "postgres"

import { env, required } from "./env"
import { readProfile, refresh } from "./oidc"
import { localSessionStore } from "./session-sqlite"

export interface AccountProfile {
  name?: string
  email?: string
}

export interface Session {
  subject: string
  organization?: string
  accessToken: string
  idToken?: string
  refreshToken?: string
  expiresAt: number
  customer?: string
  profile?: AccountProfile
}

export interface Flow {
  origin: string
  next: string
  browser?: string
  invitation?: string
  register?: boolean
  organization?: string
  selectOrganization?: boolean
}

export interface Pending extends Flow {
  verifier: string
  state: string
  nonce: string
}

export const SESSION_SECONDS = 30 * 24 * 3600
export const FLOW_SECONDS = 30 * 60
export const HANDOFF_SECONDS = 60

export const sessionCookie = () => cookieName("manduo-session")
export const pendingCookie = () => cookieName("manduo-sign-in")
export const browserCookie = () => cookieName("manduo-portal-flow")
const secure = () => env.origin.startsWith("https://")
const cookieName = (name: string) => (secure() ? `__Host-${name}` : name)

export const cookieOptions = (maxAge: number) => ({
  httpOnly: true,
  secure: secure(),
  sameSite: "lax" as const,
  path: "/",
  maxAge,
})

export const opaqueCode = () => randomBytes(32).toString("base64url")
export const validCode = (value: string | undefined | null): value is string =>
  !!value && /^[A-Za-z0-9_-]{43}$/.test(value)

function hash(value: string) {
  return createHash("sha256").update(value).digest("hex")
}

type Kind = "entry" | "pending" | "handoff" | "session"
let database: ReturnType<typeof postgres> | undefined
function store() {
  return (database ??= postgres(required("MANDUO_WEB_DATABASE_URL"), {
    max: 5,
    connect_timeout: 5,
    idle_timeout: 30,
  }))
}

function withOrigin<T>(
  origin: string,
  work: (tx: postgres.TransactionSql) => Promise<T>
) {
  return store().begin(async (tx) => {
    await tx`select set_config('app.web_auth_origin', ${origin}, true)`
    return work(tx)
  })
}

function seal(kind: Kind, value: unknown, seconds: number) {
  return new EncryptJWT({ value })
    .setProtectedHeader({ alg: "dir", enc: "A256GCM" })
    .setAudience(kind)
    .setExpirationTime(`${seconds}s`)
    .encrypt(env.sessionKey)
}

async function open<T>(kind: Kind, payload: string): Promise<T> {
  const result = await jwtDecrypt(payload, env.sessionKey, {
    audience: kind,
    contentEncryptionAlgorithms: ["A256GCM"],
    keyManagementAlgorithms: ["dir"],
  })
  return result.payload.value as T
}

export async function save(
  kind: Kind,
  origin: string,
  value: unknown,
  seconds: number,
  binding = ""
) {
  const key = opaqueCode()
  const payload = await seal(kind, value, seconds)
  const local = localSessionStore()
  if (local) {
    await local.save({
      id: hash(key),
      kind,
      origin,
      binding: hash(binding),
      payload,
      expiresAt: new Date(Date.now() + seconds * 1000).toISOString(),
    })
    return key
  }
  await withOrigin(origin, async (tx) => {
    await tx`insert into web_auth (key_hash, kind, origin, binding_hash, payload, expires_at)
      values (${hash(key)}, ${kind}, ${origin}, ${hash(binding)}, ${payload}, now() + ${seconds} * interval '1 second')`
    if (kind === "entry" || kind === "pending") {
      await tx`delete from web_auth where key_hash in
        (select key_hash from web_auth where origin = ${origin} and expires_at <= now()
         order by expires_at limit 100)`
    }
  })
  return key
}

export async function take<T>(
  kind: Exclude<Kind, "session">,
  origin: string,
  key: string | undefined | null,
  binding = ""
) {
  if (!validCode(key)) return null
  const local = localSessionStore()
  if (local) {
    const payload = await local.take(kind, origin, hash(key), hash(binding))
    return payload ? open<T>(kind, payload) : null
  }
  const [row] = await withOrigin(
    origin,
    (tx) =>
      tx<[{ payload: string }]>`delete from web_auth
      where key_hash = ${hash(key)} and kind = ${kind} and origin = ${origin} and binding_hash = ${hash(binding)}
        and expires_at > now() returning payload`
  )
  return row ? open<T>(kind, row.payload) : null
}

async function updateStoredSession(payload: string) {
  const previous = await open<Session>("session", payload)
  const session =
    previous.expiresAt > Date.now() / 1000 + 30 ? previous : await refresh(previous)
  if (!session) return { result: null, replacement: null }
  // Bestehende Sitzungen bekommen ihr eigenes Profil beim ersten Zugriff.
  const profile = session.profile ?? (await readProfile(session))
  const updated = profile && !session.profile ? { ...session, profile } : session
  return {
    result: updated,
    replacement: updated === previous ? undefined : await seal("session", updated, SESSION_SECONDS),
  }
}

export async function getSession(origin: string, key: string | undefined) {
  if (!validCode(key)) return null
  const id = hash(key)
  const local = localSessionStore()
  if (local) return local.withSession(origin, id, updateStoredSession)
  return withOrigin(origin, async (tx) => {
    const [row] = await tx<[{ payload: string }]>`select payload from web_auth
      where key_hash = ${id} and kind = 'session' and origin = ${origin} and expires_at > now() for update`
    if (!row) return null
    const { result, replacement } = await updateStoredSession(row.payload)
    if (replacement === null) {
      await tx`delete from web_auth where key_hash = ${id}`
    } else if (replacement !== undefined) {
      await tx`update web_auth set payload = ${replacement} where key_hash = ${id}`
    }
    return result
  })
}

export async function retireSession(origin: string, key: string | undefined) {
  if (!validCode(key)) return null
  const local = localSessionStore()
  if (local) {
    const payload = await local.take("session", origin, hash(key))
    return payload ? open<Session>("session", payload) : null
  }
  const [row] = await withOrigin(
    origin,
    (tx) =>
      tx<[{ payload: string }]>`delete from web_auth
      where key_hash = ${hash(key)} and kind = 'session' and origin = ${origin} and expires_at > now() returning payload`
  )
  return row ? open<Session>("session", row.payload) : null
}

export async function selectCustomer(
  origin: string,
  key: string,
  customer: string
) {
  const local = localSessionStore()
  if (local) {
    await local.withSession(origin, hash(key), async (payload) => {
      const latest = await open<Session>("session", payload)
      return {
        result: undefined,
        replacement: await seal("session", { ...latest, customer }, SESSION_SECONDS),
      }
    })
    return
  }
  await withOrigin(origin, async (tx) => {
    const [row] = await tx<[{ payload: string }]>`select payload from web_auth
      where key_hash = ${hash(key)} and kind = 'session' and origin = ${origin} and expires_at > now() for update`
    if (!row) return
    const latest = await open<Session>("session", row.payload)
    await tx`update web_auth set payload = ${await seal("session", { ...latest, customer }, SESSION_SECONDS)}
      where key_hash = ${hash(key)}`
  })
}
