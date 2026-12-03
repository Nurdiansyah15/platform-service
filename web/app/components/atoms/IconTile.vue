<script setup lang="ts">
// Kotak ikon bertema (latar aksen lembut, ikon brand). Isi: `icon`, `text` (inisial),
// atau slot (mis. gambar).
const props = withDefaults(defineProps<{
  icon?: string
  text?: string
  size?: 'sm' | 'md' | 'lg' | 'xl'
}>(), { icon: undefined, text: undefined, size: 'md' })

const sizes = {
  sm: { box: 'size-8 rounded-md', icon: 'size-4', text: 'text-xs' },
  md: { box: 'size-10 rounded-lg', icon: 'size-5', text: 'text-sm' },
  lg: { box: 'size-12 rounded-xl', icon: 'size-6', text: 'text-base' },
  xl: { box: 'size-16 rounded-2xl', icon: 'size-8', text: 'text-xl' },
} as const
const s = computed(() => sizes[props.size])
</script>

<template>
  <span class="flex shrink-0 items-center justify-center overflow-hidden bg-tile text-tile-foreground" :class="s.box">
    <slot>
      <UIcon v-if="icon" :name="icon" :class="s.icon" />
      <span v-else-if="text" class="font-display font-bold" :class="s.text">{{ text }}</span>
    </slot>
  </span>
</template>
