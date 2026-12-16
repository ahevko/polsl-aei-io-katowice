// Ustawienia -> "Kategorie i typy": własne kategorie użytkownika (UC
// "Zarządzaj własnymi kategoriami") i typy subskrypcji, np. Premium, Basic
// (UC "Zarządzaj typami subskrypcji"). Kategorie systemowe ustala
// administrator - tu są tylko do podglądu.
import { useState } from 'react'
import type { FormEvent } from 'react'
import type { Category, PlanType } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { CATEGORY_PALETTE, themedColor, useDictionaries } from '../../hooks/useDictionaries'
import { useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage, fieldError } from '../../lib/errors'
import { useFeedback } from '../ui/Feedback'
import { Icon } from '../ui/Icon'
import { ErrorBox, Spinner } from '../ui/Primitives'

export function PersonalDictionarySection() {
  return (
    <>
      <OwnCategories />
      <PlanTypes />
    </>
  )
}

function OwnCategories() {
  const i18n = useI18n()
  const { t } = i18n
  const { api } = useAuth()
  const { toast, confirm } = useFeedback()
  const { categories, categoryName, reload } = useDictionaries()
  const own = categories.filter((c) => c.custom)
  const system = categories.filter((c) => !c.custom)
  const [editing, setEditing] = useState<Category | 'new' | null>(null)

  const remove = async (c: Category) => {
    const ok = await confirm({
      title: t('personal.categories.deleteTitle', { name: c.name }),
      body: t('personal.categories.deleteText'),
      confirmLabel: t('personal.delete'),
      danger: true,
    })
    if (!ok) return
    try {
      await api.personal.deleteCategory(c.id)
      reload()
      toast(t('personal.categories.deleted'))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  return (
    <section className="settings-section">
      <div className="section-head">
        <div>
          <h2>{t('personal.categories.title')}</h2>
          <p className="muted">{t('personal.categories.lead')}</p>
        </div>
        <button type="button" className="btn btn-small" onClick={() => setEditing('new')} disabled={own.length >= 30}>
          <Icon name="plus" size={16} /> {t('personal.categories.add')}
        </button>
      </div>
      {own.length === 0 ? (
        <p className="muted">{t('personal.categories.empty')}</p>
      ) : (
        <ul className="dict-list">
          {own.map((c) => (
            <li key={c.id}>
              <i className="legend-swatch" style={{ background: themedColor(c.color) }} aria-hidden="true" />
              <span className="dict-name">{c.name}</span>
              <button type="button" className="icon-btn" aria-label={t('personal.editNamed', { name: c.name })} onClick={() => setEditing(c)}>
                <Icon name="edit" size={16} />
              </button>
              <button type="button" className="icon-btn danger" aria-label={t('personal.deleteNamed', { name: c.name })} onClick={() => remove(c)}>
                <Icon name="trash" size={16} />
              </button>
            </li>
          ))}
        </ul>
      )}
      <p className="field-hint">
        {t('personal.categories.system')}: {system.map((c) => categoryName(c.id)).join(', ')}
      </p>
      {editing && (
        <CategoryDialog
          category={editing === 'new' ? null : editing}
          nextColor={leastUsedColor(categories)}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null)
            reload()
            toast(t('personal.categories.saved'))
          }}
        />
      )}
    </section>
  )
}

/** Kolor z palety najrzadziej używany przez widoczne kategorie (bez szarego "Inne"). */
function leastUsedColor(categories: Category[]): string {
  const choices = CATEGORY_PALETTE.slice(0, -1).map((p) => p.light)
  const count = (hex: string) => categories.filter((c) => c.color.toLowerCase() === hex.toLowerCase()).length
  return choices.reduce((best, hex) => (count(hex) < count(best) ? hex : best), choices[0])
}

function CategoryDialog(props: { category: Category | null; nextColor: string; onClose: () => void; onSaved: () => void }) {
  const i18n = useI18n()
  const { t } = i18n
  const { api } = useAuth()
  const [name, setName] = useState(props.category?.name ?? '')
  const [color, setColor] = useState(props.category?.color || props.nextColor)
  const [error, setError] = useState<unknown>(null)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    try {
      if (props.category) await api.personal.updateCategory(props.category.id, name.trim(), color)
      else await api.personal.createCategory(name.trim(), color)
      props.onSaved()
    } catch (err) {
      setError(err)
    }
  }
  const nameErr = fieldError(error, 'name', i18n)
  return (
    <div className="inline-dialog" role="dialog" aria-label={props.category ? t('personal.categories.editTitle') : t('personal.categories.add')}>
      <form className="form inline-form" onSubmit={submit}>
        <label className="field">
          <span className="field-label">{t('personal.categories.name')}</span>
          <input value={name} onChange={(e) => setName(e.target.value)} maxLength={40} required autoFocus aria-invalid={!!nameErr || undefined} />
        </label>
        <div className="swatches" role="group" aria-label={t('personal.categories.color')}>
          {CATEGORY_PALETTE.map((p) => (
            <button
              key={p.light}
              type="button"
              className={color.toLowerCase() === p.light.toLowerCase() ? 'swatch-btn selected' : 'swatch-btn'}
              style={{ background: themedColor(p.light) }}
              aria-label={p.light}
              aria-pressed={color.toLowerCase() === p.light.toLowerCase()}
              onClick={() => setColor(p.light)}
            />
          ))}
        </div>
        {error !== null && <p className="field-error">{nameErr ?? errorMessage(error, i18n)}</p>}
        <div className="inline-actions">
          <button type="button" className="btn btn-small" onClick={props.onClose}>
            {t('common.cancel')}
          </button>
          <button type="submit" className="btn btn-small btn-primary" disabled={!name.trim()}>
            {t('common.save')}
          </button>
        </div>
      </form>
    </div>
  )
}

function PlanTypes() {
  const i18n = useI18n()
  const { t } = i18n
  const { api } = useAuth()
  const { toast, confirm } = useFeedback()
  const types = useResource(() => api.personal.types(), [api])
  const [name, setName] = useState('')
  const [editing, setEditing] = useState<{ id: string; name: string } | null>(null)
  const [error, setError] = useState<unknown>(null)

  const add = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    try {
      await api.personal.createType(name.trim())
      setName('')
      await types.reload()
    } catch (err) {
      setError(err)
    }
  }
  const rename = async () => {
    if (!editing) return
    try {
      await api.personal.renameType(editing.id, editing.name.trim())
      setEditing(null)
      await types.reload()
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }
  const remove = async (pt: PlanType) => {
    const ok = await confirm({
      title: t('personal.types.deleteTitle', { name: pt.name }),
      body: pt.subscriptions > 0 ? t('personal.types.deleteUsed', { count: pt.subscriptions }) : t('personal.types.deleteText'),
      confirmLabel: t('personal.delete'),
      danger: true,
    })
    if (!ok) return
    try {
      await api.personal.deleteType(pt.id)
      await types.reload()
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  return (
    <section className="settings-section">
      <div className="section-head">
        <div>
          <h2>{t('personal.types.title')}</h2>
          <p className="muted">{t('personal.types.lead')}</p>
        </div>
      </div>
      {types.error ? (
        <ErrorBox message={errorMessage(types.error, i18n)} onRetry={types.reload} />
      ) : !types.data ? (
        <Spinner />
      ) : (
        <>
          {types.data.length === 0 ? (
            <p className="muted">{t('personal.types.empty')}</p>
          ) : (
            <ul className="dict-list">
              {types.data.map((pt) => (
                <li key={pt.id}>
                  {editing?.id === pt.id ? (
                    <>
                      <input className="dict-input" value={editing.name} maxLength={30} autoFocus aria-label={t('personal.types.name')} onChange={(e) => setEditing({ ...editing, name: e.target.value })} onKeyDown={(e) => e.key === 'Enter' && void rename()} />
                      <button type="button" className="icon-btn" aria-label={t('common.save')} onClick={rename}>
                        <Icon name="check" size={16} />
                      </button>
                      <button type="button" className="icon-btn" aria-label={t('common.cancel')} onClick={() => setEditing(null)}>
                        <Icon name="x" size={16} />
                      </button>
                    </>
                  ) : (
                    <>
                      <Icon name="tag" size={15} />
                      <span className="dict-name">{pt.name}</span>
                      <span className="muted small">{t('personal.types.usage', { count: pt.subscriptions })}</span>
                      <button type="button" className="icon-btn" aria-label={t('personal.editNamed', { name: pt.name })} onClick={() => setEditing({ id: pt.id, name: pt.name })}>
                        <Icon name="edit" size={16} />
                      </button>
                      <button type="button" className="icon-btn danger" aria-label={t('personal.deleteNamed', { name: pt.name })} onClick={() => remove(pt)}>
                        <Icon name="trash" size={16} />
                      </button>
                    </>
                  )}
                </li>
              ))}
            </ul>
          )}
          <form className="inline-form add-type" onSubmit={add}>
            <input value={name} onChange={(e) => setName(e.target.value)} maxLength={30} placeholder={t('personal.types.placeholder')} aria-label={t('personal.types.name')} aria-invalid={!!error || undefined} />
            <button type="submit" className="btn btn-small" disabled={!name.trim()}>
              <Icon name="plus" size={16} /> {t('personal.types.add')}
            </button>
          </form>
          {error !== null && <p className="field-error">{errorMessage(error, i18n)}</p>}
        </>
      )}
    </section>
  )
}
