// Przełącznik motywu oraz powiadomienie o pamięci przeglądarki.
import { useI18n } from '../../i18n/I18nProvider'
import { Icon } from '../ui/Icon'
import { usePreferences } from '../ui/Preferences'
import type { Theme } from '../ui/Preferences'

export function ThemeSwitcher() {
  const { theme, setTheme } = usePreferences()
  const { t } = useI18n()
  const options: { value: Theme; icon: 'sun' | 'moon' | 'monitor'; label: string }[] = [
    { value: 'light', icon: 'sun', label: t('theme.light') },
    { value: 'dark', icon: 'moon', label: t('theme.dark') },
    { value: 'system', icon: 'monitor', label: t('theme.system') },
  ]
  return (
    <div className="theme-switch" role="group" aria-label={t('theme.label')}>
      {options.map((o) => (
        <button key={o.value} type="button" className={theme === o.value ? 'active' : ''} aria-pressed={theme === o.value} title={o.label} aria-label={o.label} onClick={() => setTheme(o.value)}>
          <Icon name={o.icon} size={15} />
        </button>
      ))}
    </div>
  )
}

