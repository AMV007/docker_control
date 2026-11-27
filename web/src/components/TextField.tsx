import { useId, type InputHTMLAttributes, type ReactNode } from 'react'

import { cx } from '../lib/classNames'

interface TextFieldProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'id'> {
  label: string
  id?: string
  hint?: string
  error?: string
  trailing?: ReactNode
}

export function TextField({ label, id, hint, error, trailing, className, ...rest }: TextFieldProps) {
  const generatedId = useId()
  const inputId = id ?? generatedId
  const hintId = hint ? `${inputId}-hint` : undefined
  const errorId = error ? `${inputId}-error` : undefined
  const describedBy = [hintId, errorId].filter(Boolean).join(' ') || undefined

  return (
    <div className={cx('du-field', error && 'du-field--error', className)}>
      <label className="du-field__label" htmlFor={inputId}>
        {label}
      </label>
      <div className={cx('du-field__control', Boolean(trailing) && 'du-field__control--trailing')}>
        <input
          {...rest}
          id={inputId}
          className="du-field__input"
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
        />
        {trailing}
      </div>
      {hint ? (
        <p id={hintId} className="du-field__hint">
          {hint}
        </p>
      ) : null}
      {error ? (
        <p id={errorId} className="du-field__error" role="alert">
          {error}
        </p>
      ) : null}
    </div>
  )
}
