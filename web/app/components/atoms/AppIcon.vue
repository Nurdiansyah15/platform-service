<script setup lang="ts">
import type { AppResponse } from '~/types/api'

/** Ikon solution dalam IconTile: icon_url bila ada, selain itu inisial nama. */
defineProps<{ app: AppResponse; size?: 'md' | 'lg' | 'xl' }>()
</script>

<template>
  <IconTile :text="app.icon_url ? undefined : initials(app.name)" :size="size ?? 'lg'">
    <img v-if="app.icon_url" :src="app.icon_url" :alt="app.name" class="size-full object-cover">
  </IconTile>
</template>
