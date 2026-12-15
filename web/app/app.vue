<script setup lang="ts">
const { brand } = useAppConfig()
// Judul tab: "<halaman> · <brand>"; halaman mengisi `title` (AppPage otomatis dari judulnya).
useHead({
  titleTemplate: t => (t ? `${t} · ${brand.name}` : brand.name),
  link: [{ rel: 'icon', type: 'image/png', href: brand.favicon }],
})
</script>

<template>
  <UApp>
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
  </UApp>
</template>
