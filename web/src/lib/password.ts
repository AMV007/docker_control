export interface PasswordErrors {
  password?: string
  confirmation?: string
}

export function validateNewPassword(password: string, confirmation?: string): PasswordErrors {
  const errors: PasswordErrors = {}
  if ([...password].length < 10) {
    errors.password = 'Use at least 10 characters.'
  } else if (new TextEncoder().encode(password).length > 72) {
    errors.password = 'Password must be at most 72 bytes.'
  }
  if (confirmation !== undefined && confirmation !== password) {
    errors.confirmation = 'Passwords do not match.'
  }
  return errors
}
