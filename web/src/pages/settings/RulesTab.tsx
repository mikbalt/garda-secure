import { Link } from 'react-router-dom'
import { Building2, Plus } from 'lucide-react'
import { RequireSite } from '../../components/RequireSite'
import { EmptyState } from '../../components/ui/States'
import { buttonClass } from '../../components/ui/styles'
import { useSite } from '../../context/site'
import { useI18n } from '../../i18n/context'
import { SectionHeader } from './kit'
import { RuleBoard } from './RuleBoard'

const sosHint = (ev: string) => (ev === 'sos' ? 'adm.rule.sosWarn' : undefined)

export function RulesTab() {
  const { t } = useI18n()
  const { sites, isLoading, error } = useSite()
  if (!isLoading && !error && sites.length === 0) {
    return (
      <>
        <SectionHeader title={t('adm.set.rules')} description={t('adm.rule.introNoSite')} />
        <EmptyState icon={Building2} title={t('adm.rule.noSiteTitle')} message={t('adm.rule.noSite')}>
          <Link to="/settings?tab=sites&new=1" className={buttonClass('primary', 'md')}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            {t('adm.site.new')}
          </Link>
        </EmptyState>
      </>
    )
  }
  return <RequireSite>{(site) => <RuleBoard key={site.id} endpoint="/notifications/rules" cacheKey={['rules', site.id]} site={site} emptyStateHint={sosHint} />}</RequireSite>
}
