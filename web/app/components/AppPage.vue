<script setup lang="ts">
import type { BreadcrumbItem } from '@nuxt/ui'

// Kerangka halaman: navbar (tombol sidebar, breadcrumb sebagai judul, aksi, apps, menu
// akun), toolbar opsional, lalu konten. Breadcrumb selalu diawali Beranda; tanpa
// `breadcrumbs` jejaknya Beranda › judul.
const props = defineProps<{
  title: string
  description?: string
  breadcrumbs?: BreadcrumbItem[]
  /** Lebar konten dibatasi (form / detail) agar nyaman dibaca. */
  narrow?: boolean
}>()

const route = useRoute()
const auth = useAuthStore()

const crumbs = computed<BreadcrumbItem[]>(() => {
  const home: BreadcrumbItem = { label: auth.isPlatformAdmin ? 'Dashboard' : 'Beranda', icon: 'i-lucide-house', to: '/' }
  if (route.path === '/') return [{ ...home, to: undefined }]
  const trail = props.breadcrumbs?.length ? props.breadcrumbs : [{ label: props.title }]
  const items = [home, ...trail]
  const last = items[items.length - 1]!
  items[items.length - 1] = { ...last, to: undefined }
  return items
})
</script>

<template>
  <UDashboardPanel>
    <template #header>
      <UDashboardNavbar :ui="{ right: 'gap-2' }">
        <template #leading>
          <UDashboardSidebarCollapse />
        </template>
        <template #title>
          <UBreadcrumb
            :items="crumbs"
            class="min-w-0"
            :ui="{
              item: 'max-sm:hidden max-sm:last:flex',
              separator: 'max-sm:hidden',
              linkLabel: 'truncate max-w-48',
            }"
          />
        </template>
        <template #right>
          <slot name="actions" />
          <AppsMenu />
          <UserMenu />
        </template>
      </UDashboardNavbar>
      <UDashboardToolbar v-if="$slots.toolbar">
        <slot name="toolbar" />
      </UDashboardToolbar>
    </template>

    <template #body>
      <div :class="narrow ? 'mx-auto w-full max-w-3xl' : 'w-full'" class="space-y-6">
        <p v-if="description" class="text-sm text-muted">{{ description }}</p>
        <slot />
      </div>
    </template>
  </UDashboardPanel>
</template>
