import { useTheme, type ThemeMode } from '../app/ThemeProvider'

const LABELS: Record<ThemeMode, string> = {
  system: 'System',
  light: 'Light',
  dark: 'Dark',
}

function ThemeIcon({ mode, resolved }: { mode: ThemeMode; resolved: 'light' | 'dark' }) {
  if (mode === 'system') {
    return (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <circle cx="12" cy="12" r="8" fill="none" stroke="currentColor" strokeWidth="2" />
        <path d="M12 4a8 8 0 0 0 0 16Z" fill="currentColor" />
      </svg>
    )
  }
  if (mode === 'dark' || resolved === 'dark') {
    return (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path
          d="M20 15.5A8.5 8.5 0 0 1 8.5 4 8.5 8.5 0 1 0 20 15.5Z"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinejoin="round"
        />
      </svg>
    )
  }
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <circle cx="12" cy="12" r="4" fill="none" stroke="currentColor" strokeWidth="2" />
      <path
        d="M12 2v2m0 16v2M4.9 4.9l1.4 1.4m11.4 11.4 1.4 1.4M2 12h2m16 0h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      />
    </svg>
  )
}

export function ThemeToggle() {
  const { mode, resolved, cycle } = useTheme()
  const next = mode === 'system' ? 'light' : mode === 'light' ? 'dark' : 'system'

  return (
    <button
      type="button"
      className="du-theme-toggle"
      aria-label={`Theme: ${LABELS[mode]}. Switch to ${LABELS[next].toLowerCase()} theme.`}
      title={`Theme: ${LABELS[mode]}`}
      onClick={cycle}
    >
      <ThemeIcon mode={mode} resolved={resolved} />
      <span className="du-theme-toggle__label">{LABELS[mode]}</span>
    </button>
  )
}
