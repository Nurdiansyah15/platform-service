import type { Composer } from 'vue-i18n'

// Menentukan bahasa awal console dan menghubungkan i18n ke util (`tr`, `intlLocale`).
export default defineNuxtPlugin({
  name: 'app-locale',
  async setup(nuxtApp) {
    const i18n = nuxtApp.$i18n as unknown as Composer
    bindI18n(i18n)
    const saved = useCookie<string | null>(LOCALE_COOKIE)
    const browser = import.meta.client ? navigator.languages ?? [navigator.language] : []
    const initial = pickLocale(saved.value, browser, useRuntimeConfig().public.defaultLocale)
    if (initial !== i18n.locale.value) await nuxtApp.$i18n.setLocale(initial)
  },
})
