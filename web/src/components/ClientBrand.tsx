import { useState } from 'react'
import { useT } from '../i18n/context'
import { mediaUrl } from '../lib/media'
import type { ClientBrandInfo } from '../types'

/**
 * What a client user sees in place of the GARDA mark (D-140). The client's
 * colour is only ever this bar: behind text or on a control it could fail contrast.
 */
export function ClientBrand({ brand }: { brand: ClientBrandInfo }) {
  const t = useT()
  const [broken, setBroken] = useState<string>()
  const logo = mediaUrl(brand.logo_url)
  return (
    <div className="min-w-0 flex-1 px-5 pb-5 pt-6">
      <div className="flex items-center gap-3">
        {logo && logo !== broken && (
          <img src={logo} alt="" draggable={false} onError={() => setBroken(logo)} className="h-9 max-w-20 shrink-0 select-none rounded-lg bg-white object-contain p-1" />
        )}
        <div className="min-w-0">
          <p className="line-clamp-2 text-[15px] font-semibold leading-5 tracking-tight text-white" title={brand.name}>
            {brand.name}
          </p>
          <p className="truncate text-xs text-gray-300">{t('app.name')}</p>
        </div>
      </div>
      {brand.primary_hex && <div aria-hidden="true" className="mt-3 h-[3px] rounded-full" style={{ backgroundColor: brand.primary_hex }} />}
    </div>
  )
}
