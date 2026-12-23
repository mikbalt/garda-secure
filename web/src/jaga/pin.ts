import bcrypt from 'bcryptjs'

/**
 * The offline PIN check (D-196): the guard's own bcrypt hash from
 * GET /device/roster. Records made after it go without a guard token and
 * the server flags them guard_unverified, as for a tablet (D-036).
 */
export async function offlinePinOk(hash: string | null | undefined, pin: string): Promise<boolean> {
  if (!hash || !pin) return false
  return bcrypt.compare(pin, hash).catch(() => false)
}
