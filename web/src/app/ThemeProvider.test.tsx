import { fireEvent, render, screen, waitFor } from '@testing-library/react'

import { ThemeToggle } from '../components/ThemeToggle'
import { ThemeProvider } from './ThemeProvider'

describe('ThemeProvider', () => {
  it('cycles system, light and dark themes and persists the choice', async () => {
    render(
      <ThemeProvider>
        <ThemeToggle />
      </ThemeProvider>,
    )

    const system = await screen.findByRole('button', { name: /Theme: System/ })
    await waitFor(() => expect(document.documentElement.dataset.theme).toBe('light'))

    fireEvent.click(system)
    expect(window.localStorage.getItem('dockup.theme')).toBe('light')
    expect(document.documentElement.dataset.theme).toBe('light')
    const light = screen.getByRole('button', { name: /Theme: Light/ })

    fireEvent.click(light)
    expect(window.localStorage.getItem('dockup.theme')).toBe('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
    const dark = screen.getByRole('button', { name: /Theme: Dark/ })

    fireEvent.click(dark)
    expect(window.localStorage.getItem('dockup.theme')).toBe('system')
    expect(document.documentElement.dataset.theme).toBe('light')
  })
})
