// Dodawanie i edycja subskrypcji - osobny adres (/panel/subscriptions/new,
// /panel/subscriptions/:id/edit), formularz na jednym ekranie.
import type { Subscription } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { SubscriptionForm } from '../../components/subscriptions/SubscriptionForm'
import { useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { ErrorBox, PageHeader, Spinner } from '../../components/ui/Primitives'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { Link, useRouter } from '../../router/Router'

export function SubscriptionEditorPage({ id }: { id?: string }) {
  const i18n = useI18n()
  const { t } = i18n
  const { api, user } = useAuth()
  const { toast } = useFeedback()
  const { navigate, query } = useRouter()
  const copyId = id ? null : query.get('copy')
  const sourceId = id ?? copyId
  const source = useResource<Subscription | null>(() => (sourceId ? api.subscriptions.get(sourceId) : Promise.resolve(null)), [api, sourceId])
  const title = id ? t('subs.editTitle') : t('subs.addTitle')
  useDocumentTitle(title)

  if (sourceId && source.loading) return <Spinner />
  if (source.error) return <ErrorBox message={errorMessage(source.error, i18n)} />

  const back = id ? `/panel/subscriptions/${id}` : '/panel/subscriptions'
  return (
    <>
      <PageHeader
        title={title}
        lead={id ? source.data?.name : t('subs.addLead')}
        back={
          <Link to={back} className="back-link">
            <Icon name="arrowLeft" size={16} /> {id ? t('subs.backToDetails') : t('subs.backToList')}
          </Link>
        }
      />
      <div className="panel panel-form">
        <SubscriptionForm
          key={sourceId ?? 'new'}
          initial={id ? (source.data ?? undefined) : undefined}
          copyOf={copyId ? (source.data ?? undefined) : undefined}
          baseCurrency={user?.baseCurrency ?? 'PLN'}
          onCancel={() => navigate(back)}
          onSubmit={async (input) => {
            const res = id ? await api.subscriptions.update(id, input) : await api.subscriptions.create(input)
            const msg = id ? t('subs.toast.saved', { name: res.subscription.name }) : t('subs.toast.added', { name: res.subscription.name })
            const parts = [msg]
            if (res.backfilled > 0) parts.push(t('subs.toast.backfilled', { count: res.backfilled }))
            if (res.reaccept) parts.push(t('sharing.toast.reaccept', { count: res.reaccept }))
            toast(parts.join(' '))
            navigate(`/panel/subscriptions/${res.subscription.id}`)
          }}
        />
      </div>
    </>
  )
}
