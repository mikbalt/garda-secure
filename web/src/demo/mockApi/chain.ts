/**
 * Demo API: record chain checks, proof packs and chain exports (D-074, D-086).
 */
import { pdfBlob } from '../files'
import { iso } from '../world'
import { bad, byId, now, on, w } from './core'
import { progress } from './domain'

// Chain check (D-086). Demo data: no chain exists, the states only show the UI.
const demoCheck = (kind: string, id: string, at: string) => {
  const signed = now().getTime() - Date.parse(at) > 3_600_000
  const entry_hash = Array.from({ length: 64 }, (_, i) => ((id.charCodeAt(i % id.length) * (i + 7)) % 16).toString(16)).join('')
  return {
    kind, record_id: id, state: signed ? 'signed' : 'unsigned', seq: (id.charCodeAt(id.length - 1) % 90) + 10,
    entry_hash, chained_at: at, origin: 'live', entries: 1, ...(signed && { signed_at: new Date(Date.parse(at) + 3_600_000).toISOString() }),
  }
}
const demoChain = (record: ReturnType<typeof demoCheck>, amendments: ReturnType<typeof demoCheck>[] = []) => ({
  state: [record, ...amendments].some((c) => c.state === 'unsigned') ? 'unsigned' : 'signed',
  trust: 'unverified_trust', checked_at: iso(now()), record, amendments,
})
on('GET', '/attendance/:id/chain', ({ params }) => {
  const a = byId(w.attendance, params.id)
  return demoChain(demoCheck('attendance', a.id, a.clock_in_at ?? iso(now())))
})
on('GET', '/patrol/scans/:id/chain', ({ params }) => {
  const scan = w.sessions.flatMap((s) => progress(s).checkpoints).find((c) => c.scan_id === params.id)
  return demoChain(demoCheck('scan', params.id!, scan?.scanned_at ?? iso(now())))
})
on('GET', '/incidents/:id/chain', ({ params }) => {
  const i = byId(w.incidents, params.id)
  const amendments = w.amendments.filter((a) => a.incident_id === i.id).map((a) => demoCheck('incident_amendment', a.id, a.created_at))
  return demoChain(demoCheck('incident', i.id, i.created_at), amendments)
})

on('GET', '/sites/:id/proof-pack', ({ params, query }) => {
  const site = byId(w.sites, params.id)
  if (!/^\d{4}-\d{2}$/.test(query.month ?? '')) throw bad('invalid_month', 'month must be YYYY-MM')
  if (query.lang && query.lang !== 'en' && query.lang !== 'id') throw bad('invalid_lang', 'lang must be en or id')
  if (query.stored === 'true') throw bad('proof_pack_not_kept', 'no proof pack was kept for that month')
  const lines = [`Site: ${site.name}`, `Month: ${query.month}`, 'Demo data: the real pack is made by the server (D-074).', '', 'UNSIGNED TAIL: the demo has no signer.']
  return Object.assign(pdfBlob(`Proof pack ${query.month}`, lines), { __file: `proof-pack-${query.month}.pdf`, __headers: { 'x-proofpack-status': 'unsigned_tail' } })
})
on('GET', '/sites/:id/chain/exports', ({ params }) => ({
  rows: [
    { id: 3, created_at: '2026-11-27T08:10:00Z', site_id: params.id, actor: 'Admin Demo', kind: 'proof_pack', range_from: '2026-10-31T17:00:00Z', range_to: '2026-11-30T17:00:00Z', bytes: 184320, result: 'ok', signing: 'unreachable', detail: 'status unsigned_tail' },
    { id: 2, created_at: '2026-11-26T03:00:00Z', site_id: params.id, actor: 'Supervisor Demo', kind: 'bundle', range_from: '2026-11-01T00:00:00Z', range_to: '2026-11-08T00:00:00Z', bytes: 90112, result: 'ok', signing: 'signed', detail: '' },
    { id: 1, created_at: '2026-11-20T03:00:00Z', site_id: params.id, actor: 'Admin Demo', kind: 'bundle', range_from: '2026-11-01T00:00:00Z', range_to: '2026-12-01T00:00:00Z', bytes: 0, result: 'too_large', signing: '', detail: 'verify_too_large' },
  ],
  limit: 50, offset: 0, has_more: false,
}))
on('GET', '/sites/:id/chain/export', ({ params, query }) =>
  Object.assign(new Blob([`demo bundle ${params.id} ${query.from}..${query.to}`], { type: 'application/zip' }), { __file: `garda-chain-demo-${query.from}_${query.to}.zip` }),
)
