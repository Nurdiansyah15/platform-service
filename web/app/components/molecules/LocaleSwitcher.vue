<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'

// Pemilih bahasa ringkas (halaman sebelum login). Setelah login, pilihan ada di UserMenu.
const { t } = useI18n()
const { locale, options, setLocale } = useAppLocale()

const items = computed<DropdownMenuItem[]>(() => options.map(o => ({
  label: o.label,
  type: 'checkbox' as const,
  checked: o.code === locale.value,
  onSelect: () => setLocale(o.code),
})))
</script>

<template>
  <UDropdownMenu :items="items" :content="{ align: 'end' }">
    <UButton
      icon="i-lucide-languages"
      :label="locale.toUpperCase()"
      color="neutral"
      variant="ghost"
      :aria-label="t('locale.label')"
    />
  </UDropdownMenu>
</template>
