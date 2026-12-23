/**
 * Error codes of pairing a tablet or a guard phone by QR (D-194, D-195,
 * D-196). Merged into `ERROR_CODES`; the guard phone's page (jaga.html) reads
 * them directly, without the dashboard's API client.
 */
type Pair = { en: string; id: string }

export const PAIR_ERROR_CODES: Record<string, Pair> = {
  invalid_scope: { en: 'This kind of pairing is not available.', id: 'Jenis pemasangan ini tidak tersedia.' },
  pair_code_invalid: { en: 'Unknown pairing code.', id: 'Kode pemasangan tidak dikenal.' },
  pair_code_expired: { en: 'The pairing QR has expired. Make a new one.', id: 'QR pemasangan sudah kedaluwarsa. Buat QR baru.' },
  pair_code_used: { en: 'This pairing QR was already used.', id: 'QR pemasangan ini sudah dipakai.' },
  pair_denied: { en: 'The pairing was rejected.', id: 'Pemasangan ditolak.' },
  pair_approval_expired: { en: 'No approval within 5 minutes. Make a new QR.', id: 'Tidak disetujui dalam 5 menit. Buat QR baru.' },
  pair_not_scanned: { en: 'No device has scanned the QR yet.', id: 'Belum ada perangkat yang memindai QR.' },
  pair_decided: { en: 'This pairing was already approved or rejected.', id: 'Pemasangan ini sudah disetujui atau ditolak.' },
  pair_wrong_device: { en: 'This QR is for another kind of device.', id: 'QR ini untuk jenis perangkat lain.' },
  guard_id_required: { en: 'Choose a guard.', id: 'Pilih satpam.' },
  phone_not_allowed: { en: 'Not available on a guard phone.', id: 'Tidak tersedia di HP satpam.' },
  phone_revoked: { en: 'This phone was unpaired. Ask for a new QR.', id: 'HP ini sudah dilepas. Minta QR baru.' },
}
