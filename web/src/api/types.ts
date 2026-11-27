export interface Session {
  authenticated: boolean
  setupRequired: boolean
  version: string
  demo: boolean
  timeZone: string
}

export type FieldErrors = Record<string, string>

export interface ApiErrorBody {
  error?: string
  code?: string
  fields?: FieldErrors
}
