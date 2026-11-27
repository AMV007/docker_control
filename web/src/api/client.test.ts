import { ApiError, api, setUnauthorizedHandler } from './client'
import { jsonResponse, mockFetch } from '../test/http'

describe('api client', () => {
  it('sends JSON and the CSRF header on mutations', async () => {
    const fetchMock = mockFetch((url, init) => {
      if (url === '/api/login' && init.method === 'POST') {
        return jsonResponse({ authenticated: true })
      }
      throw new Error(`unexpected request ${url}`)
    })

    await api.login('secret')

    const [, init] = fetchMock.mock.calls[0]
    const headers = new Headers(init.headers)
    expect(headers.get('X-DockUp-Request')).toBe('1')
    expect(headers.get('Content-Type')).toBe('application/json')
    expect(JSON.parse(String(init.body))).toEqual({ password: 'secret' })
  })

  it('maps error fields and retry-after', async () => {
    mockFetch(() =>
      jsonResponse(
        { error: 'invalid password', code: 'invalid_password', fields: { password: 'wrong' } },
        { status: 429, headers: { 'Retry-After': '12' } },
      ),
    )

    await expect(api.login('wrong')).rejects.toMatchObject({
      name: 'ApiError',
      status: 429,
      code: 'invalid_password',
      fields: { password: 'wrong' },
      retryAfter: 12,
    })
  })

  it('returns undefined for no-content responses', async () => {
    mockFetch(() => jsonResponse(undefined, { status: 204 }))
    await expect(api.logout()).resolves.toBeUndefined()
  })

  it('reports network failures', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('failed')))

    await expect(api.session()).rejects.toMatchObject({
      name: 'ApiError',
      status: 0,
      code: 'network_error',
    })
    await expect(api.session()).rejects.toBeInstanceOf(ApiError)
  })

  it('notifies the auth layer when a protected request returns 401', async () => {
    const onUnauthorized = vi.fn()
    setUnauthorizedHandler(onUnauthorized)
    mockFetch(() => jsonResponse({ error: 'authentication required' }, { status: 401 }))

    await expect(api.containers()).rejects.toMatchObject({ status: 401 })
    expect(onUnauthorized).toHaveBeenCalledTimes(1)
    setUnauthorizedHandler(null)
  })
})
