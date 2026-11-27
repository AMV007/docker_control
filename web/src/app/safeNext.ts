const ALLOWED_PREFIXES = ['/containers', '/history', '/settings']

export function safeNext(value: string | null): string {
  if (!value || !value.startsWith('/') || value.startsWith('//')) {
    return '/containers'
  }
  const url = new URL(value, 'http://dockup.local')
  if (url.origin !== 'http://dockup.local') {
    return '/containers'
  }
  const allowed = ALLOWED_PREFIXES.some(
    (prefix) => url.pathname === prefix || url.pathname.startsWith(`${prefix}/`),
  )
  return allowed ? url.pathname + url.search : '/containers'
}
