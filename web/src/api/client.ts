import type {
  ApiErrorBody,
  ContainerDetailResponse,
  ContainersResponse,
  FieldErrors,
  HistoryResponse,
  HistoryStatus,
  Overview,
  PolicyResponse,
  RegistryTestResponse,
  RunSnapshot,
  Session,
  Settings,
} from './types'

const API_ROOT = '/api'

let unauthorizedHandler: (() => void) | null = null

export function setUnauthorizedHandler(handler: (() => void) | null) {
  unauthorizedHandler = handler
}

export class ApiError extends Error {
  status: number
  code?: string
  fields?: FieldErrors
  retryAfter?: number

  constructor(
    message: string,
    status: number,
    code?: string,
    fields?: FieldErrors,
    retryAfter?: number,
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.fields = fields
    this.retryAfter = retryAfter
  }
}

interface RequestOptions extends Omit<RequestInit, 'body'> {
  body?: unknown
}

export interface HistoryQuery {
  container?: string
  status?: HistoryStatus | ''
  limit?: number
  offset?: number
}

function isAuthRequest(path: string): boolean {
  return path === '/login' || path === '/setup' || path === '/session'
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const method = options.method ?? 'GET'
  const headers = new Headers(options.headers)
  headers.set('Accept', 'application/json')
  if (options.body !== undefined) {
    headers.set('Content-Type', 'application/json')
  }
  if (method !== 'GET' && method !== 'HEAD') {
    headers.set('X-DockUp-Request', '1')
  }

  let response: Response
  try {
    response = await fetch(API_ROOT + path, {
      ...options,
      method,
      headers,
      credentials: 'same-origin',
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
    })
  } catch {
    throw new ApiError('Cannot reach DockUp. Check the service and try again.', 0, 'network_error')
  }

  if (response.status === 204) {
    return undefined as T
  }

  const text = await response.text()
  let data: unknown
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = undefined
    }
  }

  if (!response.ok) {
    if (response.status === 401 && !isAuthRequest(path)) {
      unauthorizedHandler?.()
    }
    const body = (data ?? {}) as ApiErrorBody
    const retryAfterHeader = response.headers.get('Retry-After')
    const retryAfter = retryAfterHeader ? Number.parseInt(retryAfterHeader, 10) : undefined
    throw new ApiError(
      body.error ?? `Request failed (${response.status})`,
      response.status,
      body.code,
      body.fields,
      Number.isFinite(retryAfter) ? retryAfter : undefined,
    )
  }

  return data as T
}

export const api = {
  session: () => request<Session>('/session'),
  setup: (password: string, token: string) =>
    request<Session>('/setup', {
      method: 'POST',
      body: { password, token },
    }),
  login: (password: string) =>
    request<{ authenticated: boolean }>('/login', {
      method: 'POST',
      body: { password },
    }),
  logout: () => request<void>('/logout', { method: 'POST' }),
  overview: (includeContainers = true) =>
    request<Overview>(`/overview${includeContainers ? '' : '?containers=false'}`),
  containers: () => request<ContainersResponse>('/containers'),
  container: (name: string) =>
    request<ContainerDetailResponse>(`/containers/${encodeURIComponent(name)}`),
  history: (query: HistoryQuery = {}) => {
    const params = new URLSearchParams()
    if (query.container) {
      params.set('container', query.container)
    }
    if (query.status) {
      params.set('status', query.status)
    }
    if (query.limit !== undefined) {
      params.set('limit', String(query.limit))
    }
    if (query.offset !== undefined) {
      params.set('offset', String(query.offset))
    }
    const encoded = params.toString()
    return request<HistoryResponse>(`/history${encoded ? `?${encoded}` : ''}`)
  },
  settings: () => request<Settings>('/settings'),
  saveSettings: (settings: Settings) =>
    request<Settings>('/settings', { method: 'PUT', body: settings }),
  testNotification: (channel: 'dsm' | 'telegram' | 'webhook') =>
    request<{ ok: boolean }>(`/settings/test/${channel}`, { method: 'POST' }),
  testRegistry: (payload: {
    image: string
    host?: string
    username?: string
    password?: string
  }) => request<RegistryTestResponse>('/registries/test', { method: 'POST', body: payload }),
  changePassword: (currentPassword: string, newPassword: string) =>
    request<{ authenticated: boolean }>('/password', {
      method: 'POST',
      body: { currentPassword, newPassword },
    }),
  patchPolicy: (name: string, autoUpdate: boolean) =>
    request<PolicyResponse>(`/containers/${encodeURIComponent(name)}`, {
      method: 'PATCH',
      body: { autoUpdate },
    }),
  checkContainer: (name: string) =>
    request<RunSnapshot>(`/containers/${encodeURIComponent(name)}/check`, { method: 'POST' }),
  updateContainer: (name: string) =>
    request<RunSnapshot>(`/containers/${encodeURIComponent(name)}/update`, { method: 'POST' }),
  checkAll: () => request<RunSnapshot>('/check', { method: 'POST' }),
  runNow: () => request<RunSnapshot>('/run-now', { method: 'POST' }),
  run: (id: string) => request<RunSnapshot>(`/runs/${encodeURIComponent(id)}`),
}
