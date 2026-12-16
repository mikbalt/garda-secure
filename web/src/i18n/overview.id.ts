import type { overviewEn } from './overview.en'

export const overviewId: Record<keyof typeof overviewEn, string> = {
  'nav.overview': 'Semua lokasi',
  'ov.sub': '{n} lokasi · hari ini menurut waktu tiap lokasi',
  'ov.missed': 'Patroli terlewat',
  'ov.absent': 'Satpam tidak hadir',
  'ov.shifts': 'Shift hari ini',
  'ov.guards': 'Satpam aktif',
  'ov.sealed': 'Rekap gaji disegel',
  'ov.empty': 'Belum ada lokasi aktif yang dapat Anda lihat.',
}
