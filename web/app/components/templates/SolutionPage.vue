<script setup lang="ts">
import type { BreadcrumbItem } from '@nuxt/ui'

// Kerangka halaman di dalam solution (admin): tab navigasi + breadcrumb.
const props = defineProps<{ title: string; trail?: BreadcrumbItem[]; narrow?: boolean }>()

const { t } = useI18n()
const ctx = useSolutionContext()
const base = computed(() => `/admin/solutions/${ctx.solutionId.value}`)
const navItems = computed(() => [
  { label: t('nav.overview'), icon: 'i-lucide-info', to: base.value, exact: true },
  { label: t('solutionPage.tabs.permissions'), icon: 'i-lucide-key-round', to: `${base.value}/permissions` },
  { label: t('solutionPage.tabs.globalRoles'), icon: 'i-lucide-shield', to: `${base.value}/roles` },
  { label: t('solutionPage.tabs.plans'), icon: 'i-lucide-package', to: `${base.value}/plans` },
  { label: t('solutionPage.tabs.addons'), icon: 'i-lucide-package-plus', to: `${base.value}/addons` },
  { label: t('solutionPage.tabs.benefits'), icon: 'i-lucide-list-checks', to: `${base.value}/benefits` },
  { label: t('solutionPage.tabs.clients'), icon: 'i-lucide-plug', to: `${base.value}/clients` },
  { label: t('solutionPage.tabs.webhooks'), icon: 'i-lucide-webhook', to: `${base.value}/webhooks` },
  { label: t('solutionPage.tabs.imports'), icon: 'i-lucide-import', to: `${base.value}/imports` },
])
const breadcrumbs = computed<BreadcrumbItem[]>(() => [
  { label: t('nav.solutions'), icon: 'i-lucide-boxes', to: '/admin/solutions' },
  { label: ctx.solution.value?.name ?? '…', to: base.value },
  ...(props.trail ?? []),
])

watch(ctx.solutionId, () => ctx.load(), { immediate: true })
</script>

<template>
  <AppPage :title="title" :breadcrumbs="breadcrumbs" :narrow="narrow">
    <template #actions>
      <slot name="actions" />
    </template>
    <template v-if="$slots['title-trailing']" #title-trailing>
      <slot name="title-trailing" />
    </template>
    <template v-if="$slots.description" #description>
      <slot name="description" />
    </template>
    <template #toolbar>
      <UNavigationMenu :items="navItems" highlight class="-mx-1 flex-1" />
    </template>
    <UAlert v-if="ctx.error.value" color="error" variant="subtle" :title="ctx.error.value" />
    <slot v-else />
  </AppPage>
</template>
