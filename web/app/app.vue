<script setup lang="ts">
const { brand } = useAppConfig()
useHead({
  title: brand.name,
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
