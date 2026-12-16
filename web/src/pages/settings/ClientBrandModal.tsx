import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import apiClient from '../../api/client'
import { Button } from '../../components/ui/Button'
import { Checkbox, Field, FormError, Input } from '../../components/ui/Form'
import { Modal } from '../../components/ui/Modal'
import { useToast } from '../../components/toast/context'
import { useI18n } from '../../i18n/context'
import { errorText } from '../../i18n/errors'
import { mediaUrl } from '../../lib/media'
import type { ClientOrg } from '../../types'

const LOGO_MAX_BYTES = 1024 * 1024 // service.MaxLogoBytes

/** Name, colour and logo of a client company (PUT /clients/:id/brand, D-140). */
export function ClientBrandModal({ client, onClose }: { client: ClientOrg; onClose: () => void }) {
  const { t, lang } = useI18n()
  const qc = useQueryClient()
  const toast = useToast()
  const [name, setName] = useState(client.brand_name ?? '')
  const [color, setColor] = useState(client.brand_primary_hex ?? '')
  const [logo, setLogo] = useState<File | null>(null)
  const [removeLogo, setRemoveLogo] = useState(false)
  const [errors, setErrors] = useState<{ color?: string; logo?: string }>({})
  const currentLogo = mediaUrl(client.brand_logo_url)

  const save = useMutation({
    mutationFn: () => {
      const form = new FormData()
      form.append('brand_name', name.trim())
      form.append('brand_primary_hex', color.trim())
      if (logo) form.append('logo', logo)
      else if (removeLogo) form.append('remove_logo', 'true')
      return apiClient.put<ClientOrg>(`/clients/${client.id}/brand`, form, { headers: { 'Content-Type': 'multipart/form-data' } })
    },
    onSuccess: () => {
      toast.success(t('common.saved'))
      void qc.invalidateQueries({ queryKey: ['clients'] })
      onClose()
    },
  })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const found = {
      color: color.trim() && !/^#[0-9A-Fa-f]{6}$/.test(color.trim()) ? t('adm.clt.brandColorBad') : undefined,
      logo: logo && logo.size > LOGO_MAX_BYTES ? t('adm.clt.brandLogoBig') : undefined,
    }
    setErrors(found)
    if (!found.color && !found.logo) save.mutate()
  }

  return (
    <Modal
      open
      onClose={onClose}
      title={t('adm.clt.brandTitle', { name: client.name })}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="client-brand-form" loading={save.isPending}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <form id="client-brand-form" onSubmit={submit} className="space-y-4" noValidate>
        <p className="text-sm text-gray-600">{t('adm.clt.brandIntro')}</p>
        <FormError message={save.error ? errorText(save.error, lang) : null} />
        <Field label={t('adm.clt.brandName')} optional hint={t('adm.clt.brandNameHint', { name: client.name })}>
          <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={80} />
        </Field>
        <Field label={t('adm.clt.brandColor')} optional hint={t('adm.clt.brandColorHint')} error={errors.color}>
          <Input value={color} onChange={(e) => setColor(e.target.value)} maxLength={7} spellCheck={false} />
        </Field>
        <Field label={t('adm.clt.brandLogo')} optional hint={t('adm.clt.brandLogoHint')} error={errors.logo}>
          <Input type="file" accept="image/jpeg,image/png,image/webp" onChange={(e) => setLogo(e.target.files?.[0] ?? null)} />
        </Field>
        {currentLogo && (
          <div className="flex items-center gap-4">
            <img src={currentLogo} alt={t('adm.clt.brandLogoNow')} className="h-12 max-w-40 rounded-lg border border-gray-200 object-contain" />
            <Checkbox label={t('adm.clt.brandLogoRemove')} checked={removeLogo && !logo} disabled={!!logo} onChange={(e) => setRemoveLogo(e.target.checked)} />
          </div>
        )}
      </form>
    </Modal>
  )
}
