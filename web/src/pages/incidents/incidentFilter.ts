import type { IncidentFilter } from '../../api/resources/incidents'
import { addDays, todayIn } from '../../lib/time'

/** Last 30 days, no other filters. */
export function defaultIncidentFilter(tz: string): IncidentFilter {
  const today = todayIn(tz)
  return { from: addDays(today, -29), to: today, type: '', severity: '', status: '' }
}
