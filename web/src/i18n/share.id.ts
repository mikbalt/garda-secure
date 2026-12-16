import type { shareEn } from './share.en'

export const shareId: Record<keyof typeof shareEn, string> = {
  'share.action': 'Bagikan ke WhatsApp',
  'share.title': 'Bagikan laporan ini?',
  'share.warn': 'Laporan ini memuat data pribadi Satpam, jadi bagikan hanya kepada orang yang berhak melihatnya.',
  'share.manual': 'WhatsApp tidak bisa melampirkan berkas dari browser ini. {file} akan diunduh dan WhatsApp terbuka; lampirkan sendiri berkasnya ke obrolan.',
  'share.confirm': 'Bagikan',
  'share.text': '{report}, {site}, {period}',
}
