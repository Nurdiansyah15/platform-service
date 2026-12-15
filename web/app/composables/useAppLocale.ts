/**
 * Bahasa console: bahasa aktif, pilihan, dan penggantinya. Pilihan disimpan di cookie
 * (LOCALE_COOKIE) agar berlaku sebelum login, dan di akun (`users.locale`) saat sudah login
 * agar email untuk user memakai bahasanya. Bahasa akun dipasang kembali oleh app.vue saat login.
 */
export function useAppLocale() {
  const { t, locale, setLocale: setI18nLocale } = useI18n()
  const saved = useCookie<string | null>(LOCALE_COOKIE, { maxAge: 60 * 60 * 24 * 365, sameSite: 'lax', path: '/' })
  const auth = useAuthStore()
  const api = useApi()
  const toast = useToast()

  const current = computed<AppLocale>(() => (isAppLocale(locale.value) ? locale.value : 'id'))
  const options = APP_LOCALES.map(code => ({ code, label: LOCALE_NAMES[code] }))

  /** Pasang bahasa di console saja (cookie + UI), tanpa menyimpan ke akun. */
  async function apply(code: AppLocale) {
    saved.value = code
    if (code !== locale.value) await setI18nLocale(code)
  }

  /** Pilihan user: dipasang, lalu disimpan ke akun bila sudah login. */
  async function setLocale(code: AppLocale) {
    await apply(code)
    if (!auth.isAuthenticated || auth.user?.locale === code) return
    try {
      await api.patch('/api/v1/users/me', { locale: code })
      auth.setUserLocale(code)
    } catch {
      toast.add({ title: t('locale.saveFailed'), color: 'warning' })
    }
  }

  return { locale: current, options, apply, setLocale }
}
