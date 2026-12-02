// SPDX-FileCopyrightText: 2026 Björn Benouarets
// SPDX-License-Identifier: MIT

import * as client from "openid-client"

import { env } from "./env"
import type { AccountProfile, Flow, Session } from "./session"

// Scopes of your API are registered for the application in the console.
const SCOPE = "openid profile email offline_access manduo:api"

class OidcUnavailable extends Error {
  constructor(cause?: unknown) {
    super("OIDC service unavailable", { cause })
  }
}

const oidcFetch: client.CustomFetch = async (url, { body, ...options }) => {
  let response: Response
  try {
    response = await fetch(url, {
      ...options,
      body: body instanceof Uint8Array ? Uint8Array.from(body) : body,
    })
  } catch (cause) {
    throw new OidcUnavailable(cause)
  }
  if (response.status >= 500) {
    void response.body?.cancel().catch(() => {})
    throw new OidcUnavailable()
  }
  return response
}

export function isOidcUnavailable(error: unknown) {
  return (
    error instanceof OidcUnavailable ||
    (error instanceof client.ClientError &&
      error.cause instanceof OidcUnavailable)
  )
}

let configuration: Promise<client.Configuration> | undefined

/** Endpoints and keys of the directory, loaded once. */
export function oidc(): Promise<client.Configuration> {
  configuration ??= client
    .discovery(env.issuer, env.clientId, env.clientSecret, undefined, {
      timeout: 8,
      [client.customFetch]: oidcFetch,
      // Development against http://localhost only.
      execute: [
        ...(env.issuer.protocol === "https:"
          ? []
          : [client.allowInsecureRequests]),
        client.enableNonRepudiationChecks,
      ],
    })
    .catch((error: unknown) => {
      configuration = undefined
      throw error instanceof OidcUnavailable
        ? error
        : new OidcUnavailable(error)
    })
  return configuration
}

export const callbackUrl = () => `${env.origin}/auth/callback`

/** Starts a sign-in: the address to send the browser to, and what to remember until it is back. */
export async function startSignIn(flow: Flow) {
  const verifier = client.randomPKCECodeVerifier()
  const state = client.randomState()
  const nonce = client.randomNonce()
  const config = await oidc()
  const organization =
    flow.organization ??
    (!flow.selectOrganization &&
    config.serverMetadata().organization_none_supported === true
      ? "none"
      : undefined)
  const url = client.buildAuthorizationUrl(config, {
    redirect_uri: callbackUrl(),
    scope: SCOPE,
    code_challenge: await client.calculatePKCECodeChallenge(verifier),
    code_challenge_method: "S256",
    state,
    nonce,
    ...(organization && { organization }),
    ...(flow.register && { prompt: "create" }),
  })
  return { url, pending: { ...flow, verifier, state, nonce } }
}

/** A session from the answer of the token endpoint; `before` fills what a refresh leaves out. */
export function sessionOf(
  tokens: client.TokenEndpointResponse & client.TokenEndpointResponseHelpers,
  before?: Session
): Session {
  const claims = tokens.claims()
  const subject = claims?.sub ?? before?.subject
  if (!subject) throw new Error("no ID token")
  if (before && subject !== before.subject)
    throw new Error("unexpected ID token subject")
  const organization = claims ? claims.org_id : before?.organization
  if (
    organization !== undefined &&
    (typeof organization !== "string" ||
      !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(
        organization
      ) ||
      organization === "00000000-0000-0000-0000-000000000000")
  ) {
    throw new Error("invalid ID token organization")
  }
  if (before && organization !== before.organization) {
    throw new Error("unexpected ID token organization")
  }
  return {
    subject,
    organization,
    customer: before?.customer,
    profile: (claims && accountProfile(claims)) ?? before?.profile,
    accessToken: tokens.access_token,
    idToken: tokens.id_token ?? before?.idToken,
    refreshToken: tokens.refresh_token ?? before?.refreshToken,
    expiresAt: Math.floor(Date.now() / 1000) + (tokens.expires_in ?? 0),
  }
}

function accountProfile(
  claims: Record<string, unknown>
): AccountProfile | undefined {
  const name = typeof claims.name === "string" ? claims.name.trim() : ""
  const email =
    claims.email_verified === true && typeof claims.email === "string"
      ? claims.email.trim()
      : ""
  return name || email
    ? { name: name || undefined, email: email || undefined }
    : undefined
}

export async function readProfile(
  session: Session
): Promise<AccountProfile | undefined> {
  try {
    const claims = await client.fetchUserInfo(
      await oidc(),
      session.accessToken,
      session.subject
    )
    return accountProfile(claims) ?? {}
  } catch {
    return undefined
  }
}

/** New tokens; `null` if the sign-in has ended. Refresh tokens rotate: keep the new session. */
export async function refresh(session: Session): Promise<Session | null> {
  if (!session.refreshToken) return null
  try {
    const tokens = await client.refreshTokenGrant(
      await oidc(),
      session.refreshToken
    )
    return sessionOf(tokens, session)
  } catch (error) {
    if (error instanceof client.ResponseBodyError) return null
    if (
      error instanceof client.ClientError &&
      error.code === "OAUTH_RESPONSE_IS_NOT_CONFORM"
    ) {
      throw new OidcUnavailable(error)
    }
    throw error
  }
}

/** Address that signs out at the directory as well. */
export async function signOutUrl() {
  return client.buildEndSessionUrl(await oidc(), {
    client_id: env.clientId,
    post_logout_redirect_uri: `${env.origin}/`,
  })
}
