import { useQuery } from '@tanstack/react-query'
import { devices as devicesApi } from '../api/resources/devices'
import { guards as guardsApi, shiftTemplates } from '../api/resources/people'
import { notifications } from '../api/resources/notifications'
import { patrolRoutes, patrolSessions } from '../api/resources/patrol'
import { useSite } from '../context/site'
import { onboardingSteps, readSaved } from '../lib/onboarding'
import { useAuth } from './useAuth'

/**
 * The wizard's progress on the selected location (admin only), for the sidebar
 * card and the dashboard strip, so neither disagrees with the wizard. Counts
 * leave out the client step: with a location selected it is always done.
 */
export function useSetupProgress() {
  const { can, user } = useAuth()
  const { site, isLoading: sitesLoading } = useSite()
  const siteId = site?.id ?? ''
  const enabled = can('viewSetup') && !!site
  const opts = { enabled, staleTime: 15_000 }

  const routes = useQuery({ ...patrolRoutes.list(siteId), ...opts })
  const guards = useQuery({ ...guardsApi.list(siteId), ...opts })
  const devices = useQuery({ ...devicesApi.list(), ...opts })
  const sessions = useQuery({ ...patrolSessions.recent(siteId, site?.timezone ?? ''), ...opts })
  const rules = useQuery({ ...notifications.rules({ siteId }), ...opts })
  const templates = useQuery({ ...shiftTemplates.list(siteId), ...opts })

  const steps = onboardingSteps({
    clients: false,
    clientDecided: true,
    site: site ?? null,
    routes: routes.data ?? [],
    guards: guards.data ?? [],
    devices: devices.data ?? [],
    sessions: sessions.data ?? [],
    printed: readSaved(user.realm).printed,
    rules: rules.data?.length ?? 0,
    templates: templates.data?.length ?? 0,
  })
  const done = steps.filter((s) => s.done).length
  const isLoading = sitesLoading || (enabled && [routes, guards, devices, sessions, rules, templates].some((q) => q.isLoading))
  return {
    enabled: can('viewSetup'),
    site,
    done,
    total: steps.length,
    complete: done === steps.length,
    next: steps.find((s) => !s.done)?.key,
    isLoading,
  }
}
