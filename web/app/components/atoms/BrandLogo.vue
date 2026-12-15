<script setup lang="ts">
// Logo produk dari brand (useBrand: app.config + env): gambar bila `logo` diisi (sudah memuat teks vendor),
// selain itu ikon + nama + baris vendor.
const props = withDefaults(defineProps<{
  size?: 'sm' | 'md' | 'lg'
  /** Tampilkan baris vendor ("By ..."). */
  vendor?: boolean
  to?: string
}>(), { size: 'md', vendor: true, to: undefined })

// Di script (bukan template) agar Nuxt mengubahnya menjadi import langsung.
const NuxtLink = resolveComponent('NuxtLink')
const brand = useBrand()
const colorMode = useColorMode()
const src = computed(() => (colorMode.value === 'dark' && brand.logoDark) || brand.logo)

const sizes = {
  sm: { img: 'h-10', mark: 'size-7 rounded-md', icon: 'size-4', name: 'text-base', vendor: 'text-[10px]' },
  md: { img: 'h-12', mark: 'size-9 rounded-lg', icon: 'size-5', name: 'text-lg', vendor: 'text-[10px]' },
  lg: { img: 'h-20 sm:h-24', mark: 'size-14 rounded-xl', icon: 'size-8', name: 'text-4xl', vendor: 'text-sm' },
} as const
const s = computed(() => sizes[props.size])
</script>

<template>
  <component :is="to ? NuxtLink : 'div'" :to="to" class="inline-flex flex-col items-center">
    <img v-if="src" :src="src" :alt="brand.name" :class="s.img" class="w-auto">
    <span v-else class="inline-flex items-center gap-2">
      <span class="flex shrink-0 items-center justify-center bg-primary text-inverted" :class="s.mark">
        <UIcon :name="brand.icon" :class="s.icon" />
      </span>
      <span class="font-display font-bold tracking-tight text-highlighted" :class="s.name">{{ brand.name }}</span>
    </span>
    <span v-if="!src && vendor && brand.vendor" class="mt-0.5 text-muted" :class="s.vendor">{{ brand.vendor }}</span>
  </component>
</template>
