// Strona "nie znaleziono".
import { useAuth, homeFor } from '../../auth/AuthContext'
import { Icon } from '../../components/ui/Icon'
import { useDocumentTitle } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { Link } from '../../router/Router'

export function NotFoundPage() {
  const { t } = useI18n()
  const { user } = useAuth()
  useDocumentTitle(t('notFound.title'))
  return (
    <div className="not-found">
      <span className="not-found-code">404</span>
      <h1>{t('notFound.title')}</h1>
      <p>{t('notFound.text')}</p>
      <Link to={user ? homeFor(user) : '/'} className="btn btn-primary">
        <Icon name="arrowLeft" /> {user ? t('notFound.backPanel') : t('notFound.backHome')}
      </Link>
    </div>
  )
}
