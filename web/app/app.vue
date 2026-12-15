<script setup lang="ts">
import { en, id } from '@nuxt/ui/locale'

const brand = useBrand()
const { locale } = useAppLocale()
// Teks bawaan komponen Nuxt UI (pagination, kalender, dsb.) mengikuti bahasa console.
const uiLocale = computed(() => (locale.value === 'en' ? en : id))
// Judul tab: "<halaman> · <brand>"; halaman mengisi `title` (AppPage otomatis dari judulnya).
useHead({
  titleTemplate: t => (t ? `${t} · ${brand.name}` : brand.name),
  htmlAttrs: { lang: locale },
  link: [{ rel: 'icon', type: 'image/png', href: brand.favicon }],
})
</script>

<template>
  <UApp :locale="uiLocale">
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
  </UApp>
</template>
