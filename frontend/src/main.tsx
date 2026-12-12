import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import { AuthProvider } from './auth/AuthContext'
import { ErrorBoundary } from './components/ErrorBoundary'
import { FeedbackProvider } from './components/ui/Feedback'
import { PreferencesProvider } from './components/ui/Preferences'
import { I18nProvider } from './i18n/I18nProvider'
import { RouterProvider } from './router/Router'
import './styles/tokens.css'
import './styles/base.css'
import './styles/components.css'
import './styles/layout.css'
import './styles/pages.css'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <I18nProvider>
      <ErrorBoundary>
        <PreferencesProvider>
          <RouterProvider>
            <AuthProvider>
              <FeedbackProvider>
                <App />
              </FeedbackProvider>
            </AuthProvider>
          </RouterProvider>
        </PreferencesProvider>
      </ErrorBoundary>
    </I18nProvider>
  </StrictMode>,
)
