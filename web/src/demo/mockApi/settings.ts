/**
 * Demo API: notification channel settings (platform-admin, D-032).
 */
import { type DemoWorld } from '../world'
import { HttpError, on, requirePlatform, w } from './core'

on('GET', '/settings/channels', () => (requirePlatform(), w.channels))
on('PUT', '/settings/channels', ({ body }) => {
  requirePlatform()
  const next = body as unknown as DemoWorld['channels']
  const MASK = '********'
  // D-032: a stored secret may only be kept while the destination is unchanged.
  const smtpMoved = (['host', 'port', 'user'] as const).some((k) => (next.smtp?.[k] ?? '') !== (w.channels.smtp?.[k] ?? ''))
  const waMoved = (['api_url', 'phone_number_id'] as const).some((k) => (next.whatsapp?.[k] ?? '') !== (w.channels.whatsapp?.[k] ?? ''))
  if ((smtpMoved && next.smtp?.password === MASK && w.channels.smtp?.password) || (waMoved && next.whatsapp?.token === MASK && w.channels.whatsapp?.token)) {
    throw new HttpError(400, 'secret_required', 're-enter the secret when changing the destination')
  }
  if (next.whatsapp?.api_url && !next.whatsapp.api_url.startsWith('https://graph.facebook.com/')) {
    throw new HttpError(400, 'whatsapp_url_not_allowed', 'whatsapp api_url not allowed')
  }
  if (next.smtp?.port && !['25', '465', '587', '2525'].includes(String(next.smtp.port))) throw new HttpError(400, 'invalid_smtp_port', 'invalid smtp port')
  const keep = (v: string | undefined, old: string | undefined) => (v === MASK ? old ?? '' : v ?? '')
  w.channels = {
    smtp: { ...next.smtp, password: keep(next.smtp?.password, w.channels.smtp?.password) ? MASK : '' },
    whatsapp: { ...next.whatsapp, token: keep(next.whatsapp?.token, w.channels.whatsapp?.token) ? MASK : '' },
  }
  return w.channels
})
on('POST', '/settings/channels/test', ({ body }) => {
  requirePlatform()
  const configured = body.channel === 'email' ? !!w.channels.smtp?.host : !!w.channels.whatsapp?.token
  const e = new HttpError(502, 'delivery_failed', 'Demo mode: messages are not really sent')
  throw Object.assign(e, { reason: configured ? 'connection_failed' : 'not_configured' })
})
