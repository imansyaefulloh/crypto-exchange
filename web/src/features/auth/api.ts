import { request } from '../../lib/api'

export const register = (body: { email: string; password: string }) =>
  request('/auth/register', { method: 'POST', body })

export const verifyEmail = (token: string) => request('/auth/email/verify', { method: 'POST', body: { token } })

export const resendVerification = (email: string) =>
  request('/auth/email/resend', { method: 'POST', body: { email } })

/** Returns a problem to show, or null when the length is fine. */
export function checkPassword(password: string): string | null {
  // [...text] counts characters the way the API does. "🔑".length is 2.
  const length = [...password].length
  if (length < 10) return 'Use a password with at least 10 characters.'
  if (length > 128) return 'Use a password with at most 128 characters.'
  return null
}

export const requestPasswordReset = (email: string) =>
  request('/auth/password/forgot', { method: 'POST', body: { email } })

export const resetPassword = (body: { token: string; password: string }) =>
  request('/auth/password/reset', { method: 'POST', body })
