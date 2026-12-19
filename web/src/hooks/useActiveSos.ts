import { useQuery } from '@tanstack/react-query'
import { sos } from '../api/resources/incidents'
import { useAuth } from './useAuth'

/** Poll interval of the SOS banner. */
export const SOS_POLL_MS = 10_000

/** Polls active SOS alerts of all visible sites (admin / supervisor). */
export function useActiveSos() {
  const { can } = useAuth()
  // Not tied to the site list: when `/sites` fails to load, alerts must still show.
  const enabled = can('viewSos')
  return useQuery({
    ...sos.active(),
    enabled,
    refetchInterval: SOS_POLL_MS,
    refetchIntervalInBackground: true,
    staleTime: 0,
  })
}
