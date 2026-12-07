// Shared plumbing for the mock routes (see index.ts for the fetch shim).
export type Body = Record<string, unknown>
export type RouteCtx = { params: string[]; query: URLSearchParams; body: Body }
export type Result = { status?: number; json?: unknown; headers?: Record<string, string> }
export type Route = [method: string, pattern: RegExp, handler: (ctx: RouteCtx) => Result | Promise<Result>]

export const err = (code: string, message: string) => ({ error: { code, message } })
export const fail = (status: number, code: string, message: string): Result => ({ status, json: err(code, message) })
export const notFound = (): Result => fail(404, 'not_found', 'The requested resource was not found.')
export const noContent = (): Result => ({ status: 204 })

export const HOUR = 3_600_000
export const DAY = 24 * HOUR

/** 32 random hex characters, like a real invite token. */
export function randomToken(): string {
  const bytes = new Uint8Array(16)
  crypto.getRandomValues(bytes)
  return [...bytes].map((b) => b.toString(16).padStart(2, '0')).join('')
}
