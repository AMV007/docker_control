import { cx } from '../lib/classNames'

export function Spinner({ className }: { className?: string }) {
  return <span className={cx('du-spinner', className)} aria-hidden="true" />
}
