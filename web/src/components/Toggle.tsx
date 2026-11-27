import { useId } from 'react'

import { cx } from '../lib/classNames'

interface ToggleProps {
  checked: boolean
  onChange: (checked: boolean) => void
  label: string
  ariaLabel?: string
  description?: string
  disabled?: boolean
  disabledReason?: string
}

export function Toggle({
  checked,
  onChange,
  label,
  ariaLabel,
  description,
  disabled = false,
  disabledReason,
}: ToggleProps) {
  const id = useId()
  const descriptionId = description || disabledReason ? `${id}-description` : undefined

  return (
    <div className={cx('du-toggle', disabled && 'du-toggle--disabled')}>
      <label className="du-toggle__label" htmlFor={id} title={disabledReason}>
        <input
          id={id}
          className="du-toggle__input"
          type="checkbox"
          role="switch"
          aria-label={ariaLabel}
          checked={checked}
          disabled={disabled}
          aria-describedby={descriptionId}
          onChange={(event) => onChange(event.target.checked)}
        />
        <span className="du-toggle__track" aria-hidden="true">
          <span className="du-toggle__thumb" />
        </span>
        <span className="du-toggle__text">{label}</span>
      </label>
      {disabledReason ? (
        <p id={descriptionId} className="du-toggle__description">
          {disabledReason}
        </p>
      ) : description ? (
        <p id={descriptionId} className="du-toggle__description">
          {description}
        </p>
      ) : null}
    </div>
  )
}
