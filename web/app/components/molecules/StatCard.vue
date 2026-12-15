<script setup lang="ts">
// Kartu KPI: tile ikon, label, nilai, keterangan.
defineProps<{ label: string; value?: number | string | null; icon: string; to?: string; hint?: string }>()
// Di script (bukan template) agar Nuxt mengubahnya menjadi import langsung.
const NuxtLink = resolveComponent('NuxtLink')
</script>

<template>
  <component
    :is="to ? NuxtLink : 'div'"
    :to="to"
    class="flex items-start gap-3 rounded-lg border border-default bg-default p-4 transition"
    :class="to && 'hover:border-primary/50 hover:shadow-sm'"
  >
    <IconTile :icon="icon" />
    <div class="min-w-0 flex-1 space-y-0.5">
      <p class="truncate text-sm text-muted">{{ label }}</p>
      <USkeleton v-if="value === undefined || value === null" class="h-7 w-16" />
      <p v-else class="font-display text-2xl font-bold text-highlighted">{{ value }}</p>
      <p v-if="hint" class="truncate text-xs text-muted">{{ hint }}</p>
    </div>
  </component>
</template>
