/**
 * Identitas brand: default di app.config `brand`, ditimpa env runtime `NUXT_PUBLIC_BRAND_*`
 * (runtimeConfig.public.brand) bila diisi. Nilai `-` mengosongkan field (mis. vendor, tagline,
 * logo → ikon + nama). Semua komponen membaca brand lewat composable ini, bukan useAppConfig.
 */
export function useBrand() {
  const { brand } = useAppConfig()
  const env = useRuntimeConfig().public.brand as Partial<Record<string, string>>

  const pick = (key: string, fallback: string | null): string | null => {
    const v = env?.[key]?.trim()
    if (!v) return fallback
    return v === '-' ? null : v
  }

  return {
    name: pick('name', brand.name) ?? brand.name,
    vendor: pick('vendor', brand.vendor),
    tagline: pick('tagline', brand.tagline),
    footer: pick('footer', brand.footer),
    logo: pick('logo', brand.logo),
    logoDark: pick('logoDark', brand.logoDark),
    favicon: pick('favicon', brand.favicon) ?? brand.favicon,
    icon: pick('icon', brand.icon) ?? brand.icon,
  }
}
