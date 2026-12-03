<script setup lang="ts">
import type { UsageItemResponse } from '~/types/api'

// Pemakaian terhadap batas langganan.
defineProps<{ items: UsageItemResponse[] }>()

const percent = (u: UsageItemResponse) => {
  const limit = Number(u.limit)
  if (!limit) return Number(u.used) > 0 ? 100 : 0
  return Math.min(100, Math.round(Number(u.used) / limit * 100))
}
</script>

<template>
  <ul class="space-y-4">
    <li v-for="u in items" :key="u.benefit_code">
      <div class="flex flex-wrap justify-between gap-x-3 text-sm">
        <span class="text-highlighted">{{ u.name }}</span>
        <span class="text-muted">
          {{ u.used }}{{ u.unlimited ? '' : ` dari ${u.limit ?? '0'}` }} {{ u.unit ?? '' }}{{ u.unlimited ? '(tak terbatas)' : '' }}
        </span>
      </div>
      <UProgress
        v-if="!u.unlimited"
        :model-value="percent(u)"
        :color="u.limit_reached ? 'error' : 'primary'"
        size="sm"
        class="mt-1.5"
        :aria-label="`Pemakaian ${u.name}`"
      />
    </li>
  </ul>
</template>
