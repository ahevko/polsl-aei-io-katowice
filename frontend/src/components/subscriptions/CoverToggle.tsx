// Przełącznik właściciela subskrypcji współdzielonych: czy na wykresach
// liczyć jako własne udziały, których uczestnicy jeszcze nie przyjęli albo
// odrzucili (właściciel i tak płaci całość usłudze). Wybór zapamiętuje
// przeglądarka.
import { useState } from 'react'
import type { Money } from '../../api/types'
import { useI18n } from '../../i18n/I18nProvider'
import { PrefKeys, readPref, writePref } from '../../lib/prefs'

export function useCoverOpen(): [boolean, (v: boolean) => void] {
  const [cover, setCover] = useState(() => readPref(PrefKeys.coverOpen) === '1')
  return [
    cover,
    (v: boolean) => {
      setCover(v)
      writePref(PrefKeys.coverOpen, v ? '1' : null)
    },
  ]
}

export function CoverToggle({ cover, onChange, open }: { cover: boolean; onChange: (v: boolean) => void; open?: Money }) {
  const { t, money } = useI18n()
  if (!cover && (!open || open.amount <= 0)) return null
  return (
    <label className="check cover-toggle" title={t('sharing.cover.hint')}>
      <input type="checkbox" checked={cover} onChange={(e) => onChange(e.target.checked)} />
      <span>
        {t('sharing.cover.label')}
        {open && open.amount > 0 && <span className="muted"> (+{money(open.amount, open.currency)} / {t('cycleShort.MONTHLY')})</span>}
      </span>
    </label>
  )
}
