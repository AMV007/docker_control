import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'

import { useToast, ToastProvider } from '../app/ToastProvider'
import { Badge } from './Badge'
import { Button } from './Button'
import { Dialog } from './Dialog'
import { PasswordField } from './PasswordField'
import { TextField } from './TextField'
import { Toggle } from './Toggle'

describe('base components', () => {
  it('exposes loading and disabled state on buttons', () => {
    render(
      <Button loading type="button">
        Save
      </Button>,
    )
    const button = screen.getByRole('button', { name: 'Save' })
    expect(button).toBeDisabled()
    expect(button).toHaveAttribute('aria-busy', 'true')
  })

  it('links field hints and errors to the input', () => {
    render(
      <TextField
        label="Container name"
        defaultValue="web"
        hint="Use the Docker name."
        error="Name is invalid."
      />,
    )
    const input = screen.getByLabelText('Container name')
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(input).toHaveAccessibleDescription(/Use the Docker name\..*Name is invalid\./)
    expect(screen.getByRole('alert')).toHaveTextContent('Name is invalid.')
  })

  it('toggles password visibility without losing the value', () => {
    render(<PasswordField label="Password" defaultValue="secret-value" />)
    const input = screen.getByLabelText('Password')
    expect(input).toHaveAttribute('type', 'password')
    fireEvent.click(screen.getByRole('button', { name: 'Show password' }))
    expect(input).toHaveAttribute('type', 'text')
    expect(input).toHaveValue('secret-value')
    fireEvent.click(screen.getByRole('button', { name: 'Hide password' }))
    expect(input).toHaveAttribute('type', 'password')
  })

  it('reports toggle changes and disables with a reason', () => {
    const onChange = vi.fn()
    const { rerender } = render(
      <Toggle checked={false} onChange={onChange} label="Auto-update" description="Check daily." />,
    )
    const toggle = screen.getByRole('switch', { name: 'Auto-update' })
    expect(toggle).not.toBeChecked()
    fireEvent.click(toggle)
    expect(onChange).toHaveBeenCalledWith(true)

    rerender(
      <Toggle
        checked={false}
        onChange={onChange}
        label="Auto-update"
        disabled
        disabledReason="Unsupported container."
      />,
    )
    expect(screen.getByRole('switch', { name: 'Auto-update' })).toBeDisabled()
    expect(screen.getByText('Unsupported container.')).toBeInTheDocument()
  })

  it('renders badge tones with text', () => {
    render(<Badge tone="success">Up to date</Badge>)
    expect(screen.getByText('Up to date')).toBeInTheDocument()
  })

  it('closes a dialog with Escape and restores focus', async () => {
    function Harness() {
      const [open, setOpen] = useState(false)
      return (
        <>
          <Button type="button" onClick={() => setOpen(true)}>
            Open
          </Button>
          <Dialog open={open} title="Confirm update" onClose={() => setOpen(false)}>
            The container will restart.
          </Dialog>
        </>
      )
    }
    render(<Harness />)
    const open = screen.getByRole('button', { name: 'Open' })
    open.focus()
    fireEvent.click(open)
    expect(screen.getByRole('dialog', { name: 'Confirm update' })).toBeInTheDocument()
    const close = screen.getByRole('button', { name: 'Close dialog' })
    await waitFor(() => {
      expect(close).toHaveFocus()
    })
    close.blur()
    fireEvent.keyDown(document, { key: 'Tab' })
    expect(close).toHaveFocus()
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(open).toHaveFocus()
  })

  it('shows and dismisses a toast', async () => {
    function Harness() {
      const { toast } = useToast()
      return (
        <button
          type="button"
          onClick={() => toast({ title: 'Policy saved', tone: 'success' })}
        >
          Notify
        </button>
      )
    }
    render(
      <ToastProvider>
        <Harness />
      </ToastProvider>,
    )
    fireEvent.click(screen.getByRole('button', { name: 'Notify' }))
    expect(await screen.findByText('Policy saved')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss Policy saved' }))
    expect(screen.queryByText('Policy saved')).not.toBeInTheDocument()
  })
})
