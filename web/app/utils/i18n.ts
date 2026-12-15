import type { Composer } from 'vue-i18n'

// Jembatan i18n untuk kode di luar komponen (utils, store). Di komponen pakai `useI18n().t` / `$t`;
// util memakai `tr` agar tetap reaktif terhadap pergantian bahasa (membaca locale global).

export type AppLocale = 'id' | 'en'

export const APP_LOCALES: AppLocale[] = ['id', 'en']

/** Nama bahasa dalam bahasanya sendiri (tidak diterjemahkan). */
export const LOCALE_NAMES: Record<AppLocale, string> = { id: 'Bahasa Indonesia', en: 'English' }

/** Cookie pilihan bahasa user. */
export const LOCALE_COOKIE = 'console_locale'

const INTL: Record<AppLocale, string> = { id: 'id-ID', en: 'en-US' }

let i18n: Composer | null = null

/** Dipanggil sekali oleh plugins/locale.ts. */
export function bindI18n(composer: Composer) {
  i18n = composer
}

export function isAppLocale(value: unknown): value is AppLocale {
  return typeof value === 'string' && (APP_LOCALES as string[]).includes(value)
}

/** Bahasa aktif. */
export function activeLocale(): AppLocale {
  const l = i18n?.locale.value
  return isAppLocale(l) ? l : 'id'
}

/** Tag locale untuk `Intl` (tanggal, angka, mata uang). */
export function intlLocale(): string {
  return INTL[activeLocale()]
}

/** Terjemahkan key di luar komponen. */
export function tr(key: string, params: Record<string, unknown> = {}): string {
  return i18n ? i18n.t(key, params) : key
}

/** Terjemahkan key bila ada; selain itu `fallback` (mis. kode status yang belum dikenal). */
export function trOr(key: string, fallback: string, params: Record<string, unknown> = {}): string {
  return i18n?.te(key) ? i18n.t(key, params) : fallback
}

/**
 * Bahasa awal: pilihan tersimpan → bahasa peramban → bawaan konfigurasi → `id`.
 */
export function pickLocale(saved: unknown, browser: readonly string[], fallback: unknown): AppLocale {
  if (isAppLocale(saved)) return saved
  for (const tag of browser) {
    const code = tag.toLowerCase().split('-')[0]
    if (isAppLocale(code)) return code
  }
  return isAppLocale(fallback) ? fallback : 'id'
}
