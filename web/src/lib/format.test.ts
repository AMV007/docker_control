import { formatRunSummary, shortDateTime, timeZoneDisplay } from './format'

describe('format helpers', () => {
  it('formats the next run in an IANA timezone', () => {
    expect(shortDateTime('2026-11-28T00:00:00Z', 'Europe/Moscow')).toBe('Sat, Nov 28, 03:00')
    expect(timeZoneDisplay('Europe/Moscow', '2026-11-28T00:00:00Z')).toBe('Europe/Moscow')
  })

  it('falls back to the timestamp offset when the server reports Local', () => {
    expect(shortDateTime('2026-11-28T03:00:00+03:00', 'Local')).toBe('Sat, Nov 28, 03:00')
    expect(timeZoneDisplay('Local', '2026-11-28T03:00:00+03:00')).toBe('UTC+03:00')
  })

  it('formats run summaries consistently', () => {
    expect(
      formatRunSummary({
        checked: 3,
        updated: 1,
        upToDate: 1,
        outdated: 1,
        rolledBack: 0,
        failed: 0,
        skipped: 0,
      }),
    ).toBe('3 checked · 1 outdated · 1 updated · 1 current')
    expect(formatRunSummary()).toBe('No results yet')
  })
})
