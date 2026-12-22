import { describe, expect, it } from 'vitest'
import type { DailyAttendanceRow } from '../../../types'
import { timesheetCsv } from './csv'

const row = (over: Partial<DailyAttendanceRow>): DailyAttendanceRow => ({
  shift_id: 's', guard_id: 'g', guard_name: 'Budi', shift_start: '2026-11-30T15:00:00Z', shift_end: '2026-12-01T00:00:00Z',
  status: 'present', late_minutes: 0, early_out_minutes: 0, hours_worked: 0, needs_review: false, flags: [], ...over,
})

describe('timesheetCsv (D-190)', () => {
  it('writes the agreed header, ; delimiter, DD/MM/YYYY, site-local HH:mm, comma hours and a BOM', () => {
    const csv = timesheetCsv(
      [
        // 22:00 WIB on 30 Nov; out at 06:30 the next morning: 8,5 hours on the day it starts.
        row({ guard_name: 'Sari', shift_start: '2026-11-30T15:00:00Z', clock_in_at: '2026-11-30T15:00:00Z', clock_out_at: '2026-11-30T23:30:00Z', hours_worked: 8.5 }),
        row({ guard_name: 'Budi; "Bud"', shift_start: '2026-11-01T00:00:00Z', status: 'late', late_minutes: 15, clock_in_at: '2026-11-01T00:15:00Z', clock_out_at: '2026-11-01T08:00:00Z', hours_worked: 7.75 }),
        row({ guard_name: 'Agus', shift_start: '2026-11-02T00:00:00Z', status: 'absent', override_reason: 'sakit\nsurat dokter' }),
        row({ guard_name: '=1+1', shift_start: '2026-11-03T00:00:00Z', clock_in_at: '2026-11-03T00:00:00Z', hours_worked: 0 }),
      ],
      'Asia/Jakarta',
    )
    expect(csv.startsWith('﻿')).toBe(true)
    expect(csv.slice(1).split('\r\n')).toEqual([
      'pegawai;tanggal;jam_masuk;jam_keluar;jam_kerja;catatan',
      "'=1+1;03/11/2026;07:00;;0;Belum absen pulang",
      'Agus;02/11/2026;;;0;"Tidak hadir, Koreksi admin: sakit\nsurat dokter"',
      '"Budi; ""Bud""";01/11/2026;07:15;15:00;7,75;Terlambat 15 menit',
      'Sari;30/11/2026;22:00;06:30;8,5;',
      '',
    ])
  })
})
