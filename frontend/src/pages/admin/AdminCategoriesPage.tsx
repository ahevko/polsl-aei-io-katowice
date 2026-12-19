// UC "Zarządzaj kategoriami domyślnymi" (uogólnienie: Zarządzaj słownikami
// systemowymi): dodawanie, zmiana nazwy i koloru, usuwanie kategorii.
import { useState } from 'react'
import type { FormEvent } from 'react'
import type { Category } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { Modal, useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { ErrorBox, Field, PageHeader, Spinner } from '../../components/ui/Primitives'
import { CATEGORY_PALETTE, invalidateDictionaries, themedColor } from '../../hooks/useDictionaries'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage, fieldError } from '../../lib/errors'

export function AdminCategoriesPage() {
  const i18n = useI18n()
  const { t, languages } = i18n
  const { api } = useAuth()
  const { toast, confirm } = useFeedback()
  useDocumentTitle(t('nav.admin.categories'))
  const cats = useResource(() => api.admin.categories(), [api])
  const [editing, setEditing] = useState<Category | 'new' | null>(null)
  const others = languages.filter((l) => l.code !== 'pl')

  const remove = async (c: Category) => {
    const ok = await confirm({
      title: t('admin.categories.deleteTitle', { name: c.name }),
      body: c.subscriptions ? t('admin.categories.deleteMoves', { count: c.subscriptions }) : t('admin.categories.deleteEmpty'),
      confirmLabel: t('admin.categories.delete'),
      danger: true,
    })
    if (!ok) return
    try {
      await api.admin.deleteCategory(c.id)
      invalidateDictionaries()
      await cats.reload()
      toast(t('admin.categories.deleted'))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  return (
    <>
      <PageHeader
        title={t('nav.admin.categories')}
        lead={t('admin.categories.lead')}
        actions={
          <button type="button" className="btn btn-primary" onClick={() => setEditing('new')}>
            <Icon name="plus" /> {t('admin.categories.add')}
          </button>
        }
      />
      {cats.error ? (
        <ErrorBox message={errorMessage(cats.error, i18n)} onRetry={cats.reload} />
      ) : !cats.data ? (
        <Spinner />
      ) : (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th scope="col">{t('admin.categories.name')}</th>
                {others.map((l) => (
                  <th key={l.code} scope="col">
                    {l.label}
                  </th>
                ))}
                <th scope="col">{t('admin.categories.id')}</th>
                <th scope="col" className="num">
                  {t('admin.categories.usage')}
                </th>
                <th scope="col">
                  <span className="sr-only">{t('subs.cols.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {cats.data.map((c) => (
                <tr key={c.id}>
                  <td>
                    <span className="cell-name">
                      <i className="legend-swatch" style={{ background: themedColor(c.color || '#8A8FA3') }} aria-hidden="true" />
                      {c.name}
                      {c.protected && <span className="badge badge-muted">{t('admin.categories.protected')}</span>}
                    </span>
                  </td>
                  {others.map((l) => (
                    <td key={l.code}>{c.translations[l.code] || <span className="muted">-</span>}</td>
                  ))}
                  <td>
                    <code>{c.id}</code>
                  </td>
                  <td className="num">{c.subscriptions ?? 0}</td>
                  <td className="actions-cell">
                    <button type="button" className="icon-btn" aria-label={t('admin.categories.edit')} title={t('admin.categories.edit')} onClick={() => setEditing(c)}>
                      <Icon name="edit" />
                    </button>
                    {!c.protected && (
                      <button type="button" className="icon-btn danger" aria-label={t('admin.categories.delete')} title={t('admin.categories.delete')} onClick={() => remove(c)}>
                        <Icon name="trash" />
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {editing && (
        <CategoryDialog
          category={editing === 'new' ? null : editing}
          onClose={() => setEditing(null)}
          onSaved={async () => {
            setEditing(null)
            invalidateDictionaries()
            await cats.reload()
            toast(t('admin.categories.saved'))
          }}
        />
      )}
    </>
  )
}

function CategoryDialog({ category, onClose, onSaved }: { category: Category | null; onClose: () => void; onSaved: () => void }) {
  const i18n = useI18n()
  const { t, languages } = i18n
  const { api } = useAuth()
  const [name, setName] = useState(category?.name ?? '')
  const [translations, setTranslations] = useState<Record<string, string>>(category?.translations ?? {})
  const [color, setColor] = useState(category?.color || CATEGORY_PALETTE[6].light)
  const [error, setError] = useState<unknown>(null)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    const payload = { name, translations, color, position: category?.position }
    try {
      if (category) await api.admin.updateCategory(category.id, payload)
      else await api.admin.createCategory(payload)
      onSaved()
    } catch (err) {
      setError(err)
    }
  }
  return (
    <Modal title={category ? t('admin.categories.editTitle') : t('admin.categories.add')} onClose={onClose} size="small">
      <form className="form" onSubmit={submit}>
        <Field label={t('admin.categories.namePl')} error={fieldError(error, 'name', i18n)}>
          {(id) => <input id={id} value={name} onChange={(e) => setName(e.target.value)} maxLength={40} required autoFocus />}
        </Field>
        {languages
          .filter((l) => l.code !== 'pl')
          .map((l) => (
            <Field key={l.code} label={t('admin.categories.nameIn', { language: l.label })} hint={t('admin.categories.fallback')}>
              {(id, d) => <input id={id} value={translations[l.code] ?? ''} maxLength={40} aria-describedby={d} onChange={(e) => setTranslations({ ...translations, [l.code]: e.target.value })} />}
            </Field>
          ))}
        <fieldset className="fieldset">
          <legend>{t('admin.categories.color')}</legend>
          <div className="swatches">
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
          <p className="field-hint">{t('admin.categories.colorHint')}</p>
        </fieldset>
        {error !== null && !fieldError(error, 'name', i18n) && <p className="field-error">{errorMessage(error, i18n)}</p>}
        <div className="modal-actions">
          <button type="button" className="btn" onClick={onClose}>
            {t('common.cancel')}
          </button>
          <button type="submit" className="btn btn-primary" disabled={!name.trim()}>
            {t('common.save')}
          </button>
        </div>
      </form>
    </Modal>
  )
}
