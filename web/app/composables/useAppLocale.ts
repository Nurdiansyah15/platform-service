/**
 * Bahasa console: bahasa aktif, pilihan, dan penggantinya. Pilihan disimpan di cookie
 * (LOCALE_COOKIE) agar berlaku pula sebelum login.
 */
export function useAppLocale() {
  const { locale, setLocale: setI18nLocale } = useI18n()
  const saved = useCookie<string | null>(LOCALE_COOKIE, { maxAge: 60 * 60 * 24 * 365, sameSite: 'lax', path: '/' })

  const current = computed<AppLocale>(() => (isAppLocale(locale.value) ? locale.value : 'id'))
  const options = APP_LOCALES.map(code => ({ code, label: LOCALE_NAMES[code] }))

  async function setLocale(code: AppLocale) {
    saved.value = code
    if (code !== locale.value) await setI18nLocale(code)
  }

  return { locale: current, options, setLocale }
}
