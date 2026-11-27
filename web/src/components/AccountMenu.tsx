import { useEffect, useId, useRef, useState, type KeyboardEvent as ReactKeyboardEvent } from 'react'
import { useNavigate } from 'react-router-dom'

import { useAuth } from '../app/AuthProvider'
import { useToast } from '../app/ToastProvider'
import { Spinner } from './Spinner'

export function AccountMenu() {
  const { logout } = useAuth()
  const { toast } = useToast()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const menuRef = useRef<HTMLDivElement>(null)
  const menuId = useId()

  useEffect(() => {
    if (!open) {
      return
    }
    const menuItems = () =>
      Array.from(
        menuRef.current?.querySelectorAll<HTMLElement>('[role="menuitem"]:not([disabled])') ?? [],
      )
    const onPointerDown = (event: PointerEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setOpen(false)
      }
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false)
        buttonRef.current?.focus()
      }
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown)
    menuItems()[0]?.focus()
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [open])

  const onMenuKeyDown = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    const items = Array.from(
      menuRef.current?.querySelectorAll<HTMLElement>('[role="menuitem"]:not([disabled])') ?? [],
    )
    if (items.length === 0) {
      return
    }
    const index = items.indexOf(document.activeElement as HTMLElement)
    const next = (() => {
      switch (event.key) {
        case 'ArrowDown':
          return (index + 1) % items.length
        case 'ArrowUp':
          return (index - 1 + items.length) % items.length
        case 'Home':
          return 0
        case 'End':
          return items.length - 1
        default:
          return -1
      }
    })()
    if (next < 0) {
      return
    }
    event.preventDefault()
    items[next]?.focus()
  }

  const signOut = async () => {
    setBusy(true)
    try {
      await logout()
      toast({ title: 'Signed out', tone: 'success' })
      setOpen(false)
      navigate('/login', { replace: true })
    } catch (cause) {
      toast({
        title: 'Could not sign out',
        message: cause instanceof Error ? cause.message : 'Try again.',
        tone: 'error',
      })
    } finally {
      setBusy(false)
    }
  }

  return (
    <div
      className="du-account"
      ref={rootRef}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
          setOpen(false)
        }
      }}
    >
      <button
        ref={buttonRef}
        type="button"
        className="du-account__trigger"
        aria-label="Admin account menu"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((current) => !current)}
      >
        <span className="du-account__avatar" aria-hidden="true">
          A
        </span>
        <span className="du-account__name">Admin</span>
      </button>
      {open ? (
        <div
          ref={menuRef}
          id={menuId}
          className="du-menu"
          role="menu"
          aria-label="Account"
          onKeyDown={onMenuKeyDown}
        >
          <div className="du-menu__header">
            <p className="du-menu__title">Administrator</p>
            <p className="du-menu__meta">Session secured by DockUp</p>
          </div>
          <button
            type="button"
            className="du-menu__item"
            role="menuitem"
            disabled={busy}
            onClick={() => void signOut()}
          >
            {busy ? <Spinner /> : null}
            <span>Sign out</span>
          </button>
        </div>
      ) : null}
    </div>
  )
}
