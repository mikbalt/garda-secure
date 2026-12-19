import { useQuery } from '@tanstack/react-query'
import { clients } from '../../api/resources/clients'

/** List of client companies; silently empty when the caller is not a vendor admin (TAQ-25). */
export function useClients() {
  return useQuery({
    ...clients.list(),
    retry: false,
    staleTime: 60_000,
  })
}
