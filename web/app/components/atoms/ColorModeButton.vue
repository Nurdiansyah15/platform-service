<script setup lang="ts">
// Tombol ganti mode terang/gelap.
const colorMode = useColorMode()
const dark = computed(() => colorMode.value === 'dark')
</script>

<template>
  <UButton
    :icon="dark ? 'i-lucide-sun' : 'i-lucide-moon'"
    color="neutral"
    variant="soft"
    :aria-label="dark ? 'Mode terang' : 'Mode gelap'"
    @click="colorMode.preference = dark ? 'light' : 'dark'"
  />
</template>
