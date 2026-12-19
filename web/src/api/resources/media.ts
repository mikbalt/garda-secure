import { queryOptions } from '@tanstack/react-query'
import { apiGet } from '../client'
import type { Photo, RecordChainView } from '../../types'

/** Pre-signed URLs are valid for 15 minutes; refetch well before that. */
const URL_STALE_MS = 10 * 60 * 1000

export const media = {
  key: ['media-url'] as const,
  /** Pre-signed URL of a stored object (photo, selfie). */
  url: (objectKey: string) =>
    queryOptions({
      queryKey: [...media.key, objectKey] as const,
      queryFn: () => apiGet<Photo>('/media/url', { key: objectKey }),
      staleTime: URL_STALE_MS,
      gcTime: URL_STALE_MS,
    }),
}

/** One record's place in the hash chain (D-086). */
export const recordChain = {
  key: ['record-chain'] as const,
  /** path: the record's chain endpoint (`/incidents/:id/chain`, ...); a new version checks again. */
  check: (path: string, version?: string) =>
    queryOptions({ queryKey: [...recordChain.key, path, version] as const, queryFn: () => apiGet<RecordChainView>(path) }),
}
