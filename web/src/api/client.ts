import type { ApiErrorBody } from './types'

const BASE = '/api/v1'

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly retryAfter: number | null

  constructor(status: number, code: string, message: string, retryAfter: number | null = null) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.retryAfter = retryAfter
  }
}

// The CSRF cookie is httpOnly-capable and its name differs between http and
// https (`ggl_csrf` vs `__Host-ggl_csrf`), so the token is kept in memory only:
// taken from the `csrfToken` field of the session responses and refreshed
// through GET /auth/me when it is missing or the server rejects it.
let csrfToken: string | null = null
let onUnauthorized: (() => void) | null = null
let csrfRefresher: (() => Promise<string | null>) | null = null

/** Remembers the CSRF token from `/auth/me`, login, setup or invite sign-up. */
export function setCsrfToken(token: string | null) {
  csrfToken = token
}

/** Called when a request other than the session probe returns 401. */
export function setUnauthorizedHandler(handler: (() => void) | null) {
  onUnauthorized = handler
}

/** Fetches a fresh token from `/auth/me`; `null` when there is no session. */
export function setCsrfRefresher(refresher: (() => Promise<string | null>) | null) {
  csrfRefresher = refresher
}

async function refreshCsrfToken(): Promise<string | null> {
  if (!csrfRefresher) return null
  try {
    const token = await csrfRefresher()
    csrfToken = token
    return token
  } catch {
    return null
  }
}

const SAFE_METHODS = new Set(['GET', 'HEAD', 'OPTIONS'])

type RequestOptions = {
  method?: string
  body?: unknown
  signal?: AbortSignal
  /** Do not trigger the global 401 handler (used by the session probe and login forms). */
  quiet401?: boolean
  /** Marks the single retry after a refreshed CSRF token. */
  retriedCsrf?: boolean
}

async function parseError(res: Response): Promise<ApiError> {
  let code = 'unknown'
  let message = res.statusText
  try {
    const data = (await res.json()) as Partial<ApiErrorBody>
    if (data.error) {
      code = data.error.code
      message = data.error.message
    }
  } catch {
    // non-JSON error body: keep the status text
  }
  const retry = res.headers.get('Retry-After')
  const retryAfter = retry && !Number.isNaN(Number(retry)) ? Number(retry) : null
  return new ApiError(res.status, code, message, retryAfter)
}

async function send(path: string, method: string, opts: RequestOptions, token: string | null): Promise<Response> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json'
  if (token) headers['X-CSRF-Token'] = token
  return fetch(BASE + path, {
    method,
    headers,
    credentials: 'same-origin',
    body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
    signal: opts.signal,
  })
}

async function parseBody<T>(res: Response): Promise<T> {
  if (res.status === 204) return undefined as T
  const text = await res.text()
  return (text ? JSON.parse(text) : undefined) as T
}

export async function api<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const method = (opts.method ?? 'GET').toUpperCase()
  const unsafe = !SAFE_METHODS.has(method)

  // An unsafe method needs the token; fetch one first when the page still has none.
  let token = unsafe ? (csrfToken ?? (await refreshCsrfToken())) : null

  let res = await send(path, method, opts, token)
  if (res.ok) return parseBody<T>(res)

  let error = await parseError(res)
  // A stale token is recoverable: refresh once from /auth/me and replay the request.
  if (unsafe && error.code === 'csrf_invalid' && !opts.retriedCsrf) {
    const fresh = await refreshCsrfToken()
    if (fresh && fresh !== token) {
      token = fresh
      res = await send(path, method, { ...opts, retriedCsrf: true }, token)
      if (res.ok) return parseBody<T>(res)
      error = await parseError(res)
    }
  }

  if (error.status === 401 && !opts.quiet401) onUnauthorized?.()
  throw error
}

export const get = <T>(path: string, signal?: AbortSignal) => api<T>(path, { signal })
export const post = <T>(path: string, body?: unknown, quiet401 = false) =>
  api<T>(path, { method: 'POST', body, quiet401 })
export const put = <T>(path: string, body?: unknown) => api<T>(path, { method: 'PUT', body })
export const patch = <T>(path: string, body?: unknown) => api<T>(path, { method: 'PATCH', body })
export const del = <T>(path: string) => api<T>(path, { method: 'DELETE' })
