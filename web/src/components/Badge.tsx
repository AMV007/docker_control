import type { ReactNode } from 'react'

import { cx } from '../lib/classNames'
import type { BadgeTone } from '../lib/statusTone'

interface BadgeProps {
  tone?: BadgeTone
  dot?: boolean
  children: ReactNode
}

export function Badge({ tone = 'neutral', dot = false, children }: BadgeProps) {
  return (
    <span className={cx('du-badge', `du-badge--${tone}`)}>
      {dot ? <span className="du-badge__dot" aria-hidden="true" /> : null}
      {children}
    </span>
  )
}
