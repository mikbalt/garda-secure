import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { guards } from '../api/resources/people'
import { useAuth } from './useAuth'

/**
 * Guards of a site plus an id → name lookup. Only roles that may read guards
 * (admin, supervisor, hr) fetch them; others get an empty list.
 */
export function useGuards(siteId: string) {
  const { can } = useAuth()
  const allowed = can('viewGuards')
  const query = useQuery({
    ...guards.list(siteId),
    enabled: allowed && !!siteId,
  })
  const names = useMemo(() => {
    const m = new Map<string, string>()
    for (const g of query.data ?? []) m.set(g.id, g.name)
    return m
  }, [query.data])
  return { ...query, guards: query.data ?? [], guardName: (id: string) => names.get(id) ?? '—' }
}
