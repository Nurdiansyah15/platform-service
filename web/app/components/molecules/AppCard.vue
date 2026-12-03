<script setup lang="ts">
import type { AppResponse } from '~/types/api'

// Kartu aplikasi (launcher): ikon, nama, deskripsi, tombol panah. `badge` menggantikan panah
// (mis. "Belum berlangganan").
withDefaults(defineProps<{ app: AppResponse; href: string; badge?: string; size?: 'md' | 'lg' }>(), { badge: undefined, size: 'md' })
</script>

<template>
  <a
    :href="href"
    class="group flex items-center gap-4 rounded-lg border border-default bg-default transition hover:border-primary/50 hover:shadow-sm"
    :class="size === 'lg' ? 'p-6' : 'p-4'"
  >
    <AppIcon :app="app" :size="size === 'lg' ? 'xl' : 'lg'" />
    <span class="min-w-0 flex-1 space-y-1">
      <span
        class="block truncate font-display font-semibold text-highlighted"
        :class="size === 'lg' ? 'text-2xl' : 'text-base'"
      >{{ app.name }}</span>
      <span class="line-clamp-2 text-sm text-muted">{{ app.description ?? app.code }}</span>
    </span>
    <UBadge v-if="badge" color="warning" variant="subtle" size="sm">{{ badge }}</UBadge>
    <span
      v-else
      class="flex size-8 shrink-0 items-center justify-center rounded-full bg-inverted/70 text-inverted transition group-hover:bg-primary"
    >
      <UIcon name="i-lucide-arrow-right" class="size-4" />
    </span>
  </a>
</template>
