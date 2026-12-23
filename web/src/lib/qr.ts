/** Expiry of a time-bound code SP2:<id>:<from>:<to>:<sig> (D-072); undefined for other codes. */
export function qrExpiry(code: string): Date | undefined {
  const m = /^SP2:.+:\d+:(\d+):[^:]+$/.exec(code)
  return m ? new Date(Number(m[1]) * 1000) : undefined
}
