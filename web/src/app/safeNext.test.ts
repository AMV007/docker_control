import { safeNext } from './safeNext'

describe('safeNext', () => {
  it('keeps known internal routes with their query', () => {
    expect(safeNext('/history?status=failed')).toBe('/history?status=failed')
    expect(safeNext('/containers')).toBe('/containers')
  })

  it('rejects external and unknown targets', () => {
    expect(safeNext(null)).toBe('/containers')
    expect(safeNext('https://example.com')).toBe('/containers')
    expect(safeNext('//example.com/path')).toBe('/containers')
    expect(safeNext('/api/session')).toBe('/containers')
  })
})
