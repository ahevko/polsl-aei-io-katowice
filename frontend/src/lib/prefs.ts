// Preferencje zapisywane w przeglądarce (localStorage). To jedyne dane
// zapisywane po stronie klienta - opisane w powiadomieniu o ciasteczkach.
// Sesja logowania jest w ciasteczku HttpOnly, niedostępnym dla skryptów.

const PREFIX = 'sm.'

export const PrefKeys = {
  language: 'language',
  theme: 'theme',
  privacy: 'privacy',
  storageNotice: 'storage-notice',
  subsView: 'subs-view',
  coverOpen: 'cover-open',
} as const

export function readPref(key: string): string | null {
  try {
    return localStorage.getItem(PREFIX + key)
  } catch {
    return null // tryb prywatny / zablokowany localStorage
  }
}

export function writePref(key: string, value: string | null): void {
  try {
    if (value === null) localStorage.removeItem(PREFIX + key)
    else localStorage.setItem(PREFIX + key, value)
  } catch {
    /* brak dostępu do localStorage - ustawienie działa do odświeżenia strony */
  }
}
