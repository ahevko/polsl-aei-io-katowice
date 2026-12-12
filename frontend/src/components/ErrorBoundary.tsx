import { Component } from 'react'
import type { ErrorInfo, ReactNode } from 'react'
import { useI18n } from '../i18n/I18nProvider'

// ErrorBoundary - nieoczekiwany błąd w widoku nie kończy się pustą stroną,
// tylko komunikatem z możliwością odświeżenia.
interface State {
  error: Error | null
}

export class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { error: null }

  static getDerivedStateFromError(error: Error): State {
    return { error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Błąd widoku:', error, info.componentStack)
  }

  render() {
    if (this.state.error) return <CrashScreen />
    return this.props.children
  }
}

function CrashScreen() {
  const { t } = useI18n()
  return (
    <div className="crash" role="alert">
      <h1>{t('errors.crash.title')}</h1>
      <p>{t('errors.crash.text')}</p>
      <button type="button" className="btn btn-primary" onClick={() => window.location.reload()}>
        {t('errors.crash.reload')}
      </button>
    </div>
  )
}
