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

let csrfToken: string | null = null
let onUnauthorized: (() => void) | null = null

/** Remembers the CSRF token from `/auth/me`. */
export function setCsrfToken(token: string | null) {
  csrfToken = token
}

/** Called when a request other than the session probe returns 401. */
export function setUnauthorizedHandler(handler: (() => void) | null) {
  onUnauthorized = handler
}

function csrfFromCookie(): string | null {
  const match = /(?:^|;\s*)ggl_csrf=([^;]+)/.exec(document.cookie)
  return match?.[1] ? decodeURIComponent(match[1]) : null
}

const SAFE_METHODS = new Set(['GET', 'HEAD', 'OPTIONS'])

type RequestOptions = {
  method?: string
  body?: unknown
  signal?: AbortSignal
  /** Do not trigger the global 401 handler (used by the session probe and login forms). */
  quiet401?: boolean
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

export async function api<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const method = (opts.method ?? 'GET').toUpperCase()
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json'
  if (!SAFE_METHODS.has(method)) {
    const token = csrfToken ?? csrfFromCookie()
    if (token) headers['X-CSRF-Token'] = token
  }

  const res = await fetch(BASE + path, {
    method,
    headers,
    credentials: 'same-origin',
    body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
    signal: opts.signal,
  })

  if (!res.ok) {
    if (res.status === 401 && !opts.quiet401) onUnauthorized?.()
    throw await parseError(res)
  }
  if (res.status === 204) return undefined as T
  const text = await res.text()
  return (text ? JSON.parse(text) : undefined) as T
}

export const get = <T>(path: string, signal?: AbortSignal) => api<T>(path, { signal })
export const post = <T>(path: string, body?: unknown, quiet401 = false) =>
  api<T>(path, { method: 'POST', body, quiet401 })
export const put = <T>(path: string, body?: unknown) => api<T>(path, { method: 'PUT', body })
export const patch = <T>(path: string, body?: unknown) => api<T>(path, { method: 'PATCH', body })
export const del = <T>(path: string) => api<T>(path, { method: 'DELETE' })
