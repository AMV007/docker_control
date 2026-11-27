import { vi } from 'vitest'

export interface FakeResponseInit {
  status?: number
  headers?: Record<string, string>
}

export function jsonResponse(body: unknown, init: FakeResponseInit = {}): Response {
  const status = init.status ?? 200
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: new Headers(init.headers),
    text: async () => (body === undefined ? '' : JSON.stringify(body)),
  } as Response
}

export function mockFetch(
  handler: (url: string, init: RequestInit) => Response | Promise<Response>,
): ReturnType<typeof vi.fn> {
  const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) =>
    Promise.resolve(handler(String(input), init ?? {})),
  )
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

export const session = {
  authenticated: false,
  setupRequired: false,
  version: '0.1.0',
  demo: false,
  timeZone: 'Local',
}
