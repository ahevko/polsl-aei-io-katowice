import type { BillingCycle } from '../../api/types'

// Szablony popularnych usług - przyspieszają dodawanie (nazwa, kategoria,
// cykl). Ceny wpisuje użytkownik, bo zależą od planu i często się zmieniają.
export interface ServiceTemplate {
  name: string
  category: string
  cycle: BillingCycle
  url: string
}

export const SERVICE_TEMPLATES: ServiceTemplate[] = [
  { name: 'Netflix', category: 'streaming', cycle: 'MONTHLY', url: 'netflix.com' },
  { name: 'Disney+', category: 'streaming', cycle: 'MONTHLY', url: 'disneyplus.com' },
  { name: 'HBO Max', category: 'streaming', cycle: 'MONTHLY', url: 'max.com' },
  { name: 'Amazon Prime', category: 'streaming', cycle: 'YEARLY', url: 'amazon.pl' },
  { name: 'Canal+', category: 'streaming', cycle: 'MONTHLY', url: 'canalplus.com' },
  { name: 'YouTube Premium', category: 'streaming', cycle: 'MONTHLY', url: 'youtube.com/premium' },
  { name: 'Spotify', category: 'music', cycle: 'MONTHLY', url: 'spotify.com' },
  { name: 'Tidal', category: 'music', cycle: 'MONTHLY', url: 'tidal.com' },
  { name: 'Apple Music', category: 'music', cycle: 'MONTHLY', url: 'music.apple.com' },
  { name: 'Audible', category: 'education', cycle: 'MONTHLY', url: 'audible.com' },
  { name: 'Storytel', category: 'education', cycle: 'MONTHLY', url: 'storytel.com' },
  { name: 'Legimi', category: 'education', cycle: 'MONTHLY', url: 'legimi.pl' },
  { name: 'Duolingo', category: 'education', cycle: 'YEARLY', url: 'duolingo.com' },
  { name: 'Microsoft 365', category: 'software', cycle: 'YEARLY', url: 'microsoft365.com' },
  { name: 'Adobe Creative Cloud', category: 'software', cycle: 'MONTHLY', url: 'adobe.com' },
  { name: 'ChatGPT Plus', category: 'software', cycle: 'MONTHLY', url: 'chatgpt.com' },
  { name: 'Canva Pro', category: 'software', cycle: 'YEARLY', url: 'canva.com' },
  { name: 'JetBrains', category: 'software', cycle: 'YEARLY', url: 'jetbrains.com' },
  { name: 'iCloud+', category: 'cloud', cycle: 'MONTHLY', url: 'icloud.com' },
  { name: 'Google One', category: 'cloud', cycle: 'MONTHLY', url: 'one.google.com' },
  { name: 'Dropbox', category: 'cloud', cycle: 'YEARLY', url: 'dropbox.com' },
  { name: 'Xbox Game Pass', category: 'gaming', cycle: 'MONTHLY', url: 'xbox.com' },
  { name: 'PlayStation Plus', category: 'gaming', cycle: 'YEARLY', url: 'playstation.com' },
  { name: 'Nintendo Switch Online', category: 'gaming', cycle: 'YEARLY', url: 'nintendo.com' },
]
