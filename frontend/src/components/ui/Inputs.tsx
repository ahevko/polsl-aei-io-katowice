// Pola formularzy z dodatkowym zachowaniem: kwoty i hasła.
import { useEffect, useState } from 'react'
import { useI18n } from '../../i18n/I18nProvider'
import { formatAmount, parseAmount } from '../../lib/format'
import { Icon } from './Icon'

interface MoneyInputProps {
  id?: string
  value: number | null
  onChange: (v: number | null) => void
  currency?: string
  describedBy?: string
  invalid?: boolean
  required?: boolean
  placeholder?: string
}

/** Pole kwoty: przyjmuje "49", "49,5", "49.50", "1 234,56". */
export function MoneyInput({ id, value, onChange, currency, describedBy, invalid, required, placeholder }: MoneyInputProps) {
  const { locale } = useI18n()
  const [text, setText] = useState(() => (value === null ? '' : formatAmount(value, locale)))
  const [focused, setFocused] = useState(false)

  // wartość zmieniona z zewnątrz (np. szablon usługi) albo zmiana języka
  useEffect(() => {
    if (!focused) setText(value === null ? '' : formatAmount(value, locale))
  }, [value, locale, focused])

  return (
    <div className={`input-affix${invalid ? ' is-invalid' : ''}`}>
      <input
        id={id}
        type="text"
        inputMode="decimal"
        autoComplete="off"
        value={text}
        placeholder={placeholder ?? formatAmount(0, locale)}
        aria-describedby={describedBy}
        aria-invalid={invalid || undefined}
        required={required}
        onFocus={() => setFocused(true)}
        onChange={(e) => {
          setText(e.target.value)
          onChange(parseAmount(e.target.value))
        }}
        onBlur={() => setFocused(false)}
      />
      {currency && <span className="affix">{currency}</span>}
    </div>
  )
}

/** Ocena siły hasła 0-4 (długość, różne rodzaje znaków). */
export function passwordStrength(pw: string): number {
  if (!pw) return 0
  let score = 0
  if (pw.length >= 8) score++
  if (pw.length >= 12) score++
  if (/[a-ząćęłńóśźż]/.test(pw) && /[A-ZĄĆĘŁŃÓŚŹŻ]/.test(pw)) score++
  if (/\d/.test(pw) && /[^\p{L}\d]/u.test(pw)) score++
  if (!/\d/.test(pw) || !/\p{L}/u.test(pw)) score = Math.min(score, 1)
  return Math.min(score, 4)
}

interface PasswordInputProps {
  id?: string
  value: string
  onChange: (v: string) => void
  autoComplete: 'current-password' | 'new-password'
  describedBy?: string
  invalid?: boolean
  showStrength?: boolean
}

export function PasswordInput({ id, value, onChange, autoComplete, describedBy, invalid, showStrength }: PasswordInputProps) {
  const { t } = useI18n()
  const [visible, setVisible] = useState(false)
  const strength = passwordStrength(value)
  const labels = [t('password.strength0'), t('password.strength1'), t('password.strength2'), t('password.strength3'), t('password.strength4')]
  return (
    <>
      <div className={`input-affix${invalid ? ' is-invalid' : ''}`}>
        <input
          id={id}
          type={visible ? 'text' : 'password'}
          value={value}
          autoComplete={autoComplete}
          aria-describedby={describedBy}
          aria-invalid={invalid || undefined}
          maxLength={128}
          required
          onChange={(e) => onChange(e.target.value)}
        />
        <button
          type="button"
          className="icon-btn affix-btn"
          onClick={() => setVisible((v) => !v)}
          aria-label={visible ? t('password.hide') : t('password.show')}
          aria-pressed={visible}
        >
          <Icon name={visible ? 'eyeOff' : 'eye'} size={16} />
        </button>
      </div>
      {showStrength && value && (
        <div className={`strength strength-${strength}`} aria-live="polite">
          <span className="strength-bar" aria-hidden="true">
            <i />
            <i />
            <i />
            <i />
          </span>
          <span className="strength-label">{labels[strength]}</span>
        </div>
      )}
    </>
  )
}
