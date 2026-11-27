import type { ReactNode } from 'react'

import { Brand } from './Brand'
import { Spinner } from './Spinner'

interface FullPageStatusProps {
  title: string
  message: string
  tone?: 'loading' | 'error'
  action?: ReactNode
}

export function FullPageStatus({ title, message, tone = 'loading', action }: FullPageStatusProps) {
  return (
    <div className="du-status">
      <Brand />
      <section
        className="du-status__card"
        role={tone === 'error' ? 'alert' : 'status'}
        aria-live={tone === 'error' ? 'assertive' : 'polite'}
      >
        {tone === 'loading' ? (
          <Spinner className="du-status__spinner" />
        ) : (
          <span className="du-status__icon" aria-hidden="true">
            !
          </span>
        )}
        <h1 className="du-status__title">{title}</h1>
        <p className="du-status__message">{message}</p>
        {action ? <div className="du-status__action">{action}</div> : null}
      </section>
    </div>
  )
}
