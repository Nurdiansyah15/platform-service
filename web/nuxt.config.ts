export default defineNuxtConfig({
  compatibilityDate: '2025-07-15',
  ssr: false,
  devtools: { enabled: true },
  modules: ['@nuxt/ui', '@nuxt/content', '@pinia/nuxt'],
  css: ['~/assets/css/main.css'],
  // Komponen disusun atomic (atoms/molecules/organisms/templates); nama tetap nama file.
  components: [{ path: '~/components', pathPrefix: false }],
  content: {
    // node:sqlite bawaan Node; di runtime Bun otomatis memakai bun:sqlite (tanpa better-sqlite3).
    experimental: { sqliteConnector: 'native' },
  },
  runtimeConfig: {
    public: {
      apiBase: 'http://localhost:8080',
      defaultSolution: 'platform-console',
      // NUXT_PUBLIC_ALLOW_PRIVATE_HTTP_APP_URLS — samakan dengan ALLOW_PRIVATE_HTTP_APP_URLS API.
      allowPrivateHttpAppUrls: false,
      // Identitas brand (override app.config `brand`, dibaca lewat useBrand). Kosong = default;
      // `-` = kosongkan field. NUXT_PUBLIC_BRAND_NAME, _VENDOR, _TAGLINE, _FOOTER, _LOGO,
      // _LOGO_DARK, _FAVICON, _ICON.
      brand: { name: '', vendor: '', tagline: '', footer: '', logo: '', logoDark: '', favicon: '', icon: '' },
    },
  },
  app: {
    head: {
      title: 'Platform Console',
      meta: [{ name: 'viewport', content: 'width=device-width, initial-scale=1' }],
    },
  },
  devServer: { host: '0.0.0.0' },
  vite: {
    server: {
      watch: {
        usePolling: process.env.NUXT_WATCH_POLLING === 'true',
      },
    },
  },
})