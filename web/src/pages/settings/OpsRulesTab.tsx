import { RuleBoard } from './RuleBoard'

/**
 * Install-wide operations alerts (D-027, platform-admin only): who is told
 * when a backup fails or is stale, an SOS could not be delivered, or a
 * scheduled job keeps failing. Same recipients model as the per-site rules,
 * without a site.
 */
export function OpsRulesTab() {
  return <RuleBoard endpoint="/notifications/ops-rules" cacheKey={['ops-rules']} emptyStateHint={() => 'plat.opsNobody'} />
}
