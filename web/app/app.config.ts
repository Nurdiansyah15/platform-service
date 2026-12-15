// Konfigurasi tampilan. Palet warna & font: assets/css/theme.css. Di sini: identitas brand
// dan alias palet → warna semantic Nuxt UI. Ganti tema = theme.css + blok `brand` di bawah.
export default defineAppConfig({
  // Default; tiap field bisa ditimpa env NUXT_PUBLIC_BRAND_* (lihat useBrand, nuxt.config).
  brand: {
    /** Nama produk (judul tab, header, hero beranda). */
    name: 'Kmotion Hub',
    /** Pembuat produk, ditampilkan kecil di bawah logo. Kosongkan untuk menyembunyikan. */
    vendor: 'By Yubi Technology',
    /** Logo penuh (path di public/); null → ikon + nama. Bila logo sudah memuat teks vendor,
     *  baris `vendor` tidak ditampilkan. */
    logo: '/brand/kmotion-hub.png' as string | null,
    /** Logo untuk mode gelap; null → `logo`. */
    logoDark: '/brand/kmotion-hub-dark.png' as string | null,
    /** Ikon tab browser (path di public/). public/favicon.ico jadi cadangan. */
    favicon: '/brand/favicon.png',
    /** Ikon fallback bila `logo` kosong. */
    icon: 'i-lucide-hexagon',
    tagline: 'Satu platform. Setiap bisnis. Kendali penuh.',
    footer: 'Yubi Technology. Seluruh hak cipta dilindungi.',
  },
  ui: {
    colors: {
      primary: 'brand',
      secondary: 'accent',
      neutral: 'ink',
    },
    button: {
      defaultVariants: { size: 'md' },
    },
    card: {
      slots: { root: 'rounded-lg' },
    },
    navigationMenu: {
      slots: {
        label: 'uppercase tracking-wide text-[11px] font-medium text-dimmed',
      },
      compoundVariants: [
        { variant: 'pill', active: true, highlight: false, class: { link: 'before:bg-nav-active' } },
      ],
    },
  },
})
