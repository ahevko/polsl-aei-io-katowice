// UC "Przeglądaj konta użytkowników" + moderacja (blokada konta).
// Administrator nie widzi subskrypcji ani kwot użytkowników - tylko ich liczbę.
import { useState } from 'react'
import type { AdminUser } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { EmptyState, ErrorBox, PageHeader, Pagination, Segmented, Spinner } from '../../components/ui/Primitives'
import { useDebounced, useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { maskEmail } from '../../lib/format'
import { useRouter } from '../../router/Router'

export function AdminUsersPage() {
  const i18n = useI18n()
  const { t, dateTime, date } = i18n
  const { api, user: me } = useAuth()
  const { toast, confirm } = useFeedback()
  const { query, setQuery } = useRouter()
  useDocumentTitle(t('nav.admin.users'))
  const [text, setText] = useState(query.get('q') ?? '')
  const q = useDebounced(text, 300)
  const page = Math.max(1, Number(query.get('page') ?? 1) || 1)
  const role = (query.get('role') ?? '') as '' | 'USER' | 'ADMIN'
  const users = useResource(() => api.admin.users(q, page, role), [api, q, page, role])

  const toggleBlock = async (u: AdminUser) => {
    const blocking = !u.blocked
    const ok = await confirm({
      title: blocking ? t('admin.users.blockTitle') : t('admin.users.unblockTitle'),
      body: blocking ? t('admin.users.blockText', { email: maskEmail(u.email) }) : t('admin.users.unblockText', { email: maskEmail(u.email) }),
      confirmLabel: blocking ? t('admin.users.block') : t('admin.users.unblock'),
      danger: blocking,
    })
    if (!ok) return
    try {
      const updated = await api.admin.setBlocked(u.id, blocking)
      users.setData((prev) => (prev ? { ...prev, items: prev.items.map((x) => (x.id === u.id ? { ...x, blocked: updated.blocked } : x)) } : prev!))
      toast(blocking ? t('admin.users.blocked') : t('admin.users.unblocked'))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const data = users.data
  return (
    <>
      <PageHeader title={t('nav.admin.users')} lead={t('admin.users.lead')} />
      <div className="toolbar">
        <label className="search">
          <Icon name="search" size={16} />
          <span className="sr-only">{t('admin.users.search')}</span>
          <input
            type="search"
            value={text}
            placeholder={t('admin.users.search')}
            onChange={(e) => {
              setText(e.target.value)
              setQuery({ q: e.target.value, page: undefined })
            }}
          />
        </label>
        <Segmented
          value={role}
          onChange={(v) => setQuery({ role: v, page: undefined })}
          label={t('admin.users.role')}
          options={[
            { value: '', label: t('admin.users.allRoles') },
            { value: 'USER', label: t('admin.users.roles.USER') },
            { value: 'ADMIN', label: t('admin.users.roles.ADMIN') },
          ]}
        />
        {data && <span className="muted toolbar-end">{t('admin.users.total', { count: data.total })}</span>}
      </div>
      {users.error ? (
        <ErrorBox message={errorMessage(users.error, i18n)} onRetry={users.reload} />
      ) : !data ? (
        <Spinner />
      ) : data.items.length === 0 ? (
        <div className="panel">
          <EmptyState icon="users" title={t('admin.users.none')} />
        </div>
      ) : (
        <>
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">{t('auth.email')}</th>
                  <th scope="col">{t('admin.users.role')}</th>
                  <th scope="col">{t('admin.users.registered')}</th>
                  <th scope="col">{t('admin.users.lastLogin')}</th>
                  <th scope="col" className="num">
                    {t('admin.users.subscriptions')}
                  </th>
                  <th scope="col" className="num">
                    {t('admin.users.tickets')}
                  </th>
                  <th scope="col">{t('admin.users.status')}</th>
                  <th scope="col">
                    <span className="sr-only">{t('subs.cols.actions')}</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((u) => (
                  <tr key={u.id}>
                    <td>
                      {u.email}
                    </td>
                    <td>
                      <span className={`badge ${u.role === 'ADMIN' ? 'badge-accent' : 'badge-muted'}`}>{t(`admin.users.roles.${u.role}`)}</span>
                    </td>
                    <td>{date(u.createdAt.slice(0, 10))}</td>
                    <td>{u.lastLoginAt ? dateTime(u.lastLoginAt) : <span className="muted">{t('admin.users.never')}</span>}</td>
                    <td className="num">{u.subscriptions}</td>
                    <td className="num">{u.tickets}</td>
                    <td>{u.blocked ? <span className="badge badge-danger">{t('admin.users.isBlocked')}</span> : <span className="badge badge-ok">{t('admin.users.isActive')}</span>}</td>
                    <td className="actions-cell">
                      {u.role === 'USER' && u.id !== me?.id && (
                        <button type="button" className={u.blocked ? 'btn btn-small' : 'btn btn-small btn-danger-ghost'} onClick={() => toggleBlock(u)}>
                          <Icon name={u.blocked ? 'unlock' : 'lock'} /> {u.blocked ? t('admin.users.unblock') : t('admin.users.block')}
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <Pagination page={page} pages={Math.ceil(data.total / data.perPage)} onPage={(p) => setQuery({ page: String(p) })} />
        </>
      )}
      <p className="muted small">{t('admin.users.privacy')}</p>
    </>
  )
}
