<script setup lang="ts">
import type { BreadcrumbItem } from '@nuxt/ui'
import { Comment, Fragment, Text, type Slot, type VNode } from 'vue'

// Kerangka halaman: navbar (tombol sidebar, breadcrumb, mode warna, apps, menu akun di pojok
// kanan atas), toolbar opsional, lalu konten di atas latar canvas. Heading ada di konten:
//   judul [title-trailing]                                  [actions]
//   deskripsi (atau slot `description`)
// Judul & aksi halaman tidak ditaruh di navbar.
// Breadcrumb selalu diawali Beranda; tanpa `breadcrumbs` jejaknya Beranda › judul.
const props = defineProps<{
  title: string
  description?: string
  breadcrumbs?: BreadcrumbItem[]
  /** Judul tab browser bila berbeda dari `title` (mis. sapaan di beranda). */
  headTitle?: string
  /** Lebar konten dibatasi (form / detail) agar nyaman dibaca. */
  narrow?: boolean
}>()

/** Slot berisi node nyata (template/slot terusan yang kosong dianggap tidak ada). */
function hasContent(slot?: Slot): boolean {
  const visible = (nodes: VNode[]): boolean => nodes.some((n) => {
    if (n.type === Comment) return false
    if (n.type === Text) return String(n.children ?? '').trim() !== ''
    if (n.type === Fragment) return Array.isArray(n.children) && visible(n.children as VNode[])
    return true
  })
  return !!slot && visible(slot())
}

const { t } = useI18n()
const route = useRoute()
const auth = useAuthStore()

useHead({ title: () => props.headTitle || props.title })

const crumbs = computed<BreadcrumbItem[]>(() => {
  const home: BreadcrumbItem = { label: auth.isPlatformAdmin ? t('nav.dashboard') : t('nav.home'), to: '/' }
  if (route.path === '/') return [{ ...home, to: undefined }]
  const trail = props.breadcrumbs?.length ? props.breadcrumbs : [{ label: props.title }]
  const items = [home, ...trail]
  const last = items[items.length - 1]!
  items[items.length - 1] = { ...last, to: undefined }
  return items
})
</script>

<template>
  <UDashboardPanel :ui="{ body: 'bg-canvas' }">
    <template #header>
      <UDashboardNavbar :ui="{ root: 'bg-navbar', right: 'gap-2' }">
        <template #leading>
          <UDashboardSidebarCollapse color="neutral" variant="soft" />
        </template>
        <template #title>
          <UBreadcrumb
            :items="crumbs"
            class="min-w-0"
            :ui="{
              link: 'font-normal',
              item: 'max-sm:hidden max-sm:last:flex',
              separator: 'max-sm:hidden',
              separatorIcon: 'size-4',
              linkLabel: 'truncate max-w-48',
            }"
          />
        </template>
        <template #right>
          <ColorModeButton />
          <AppsMenu />
          <UserMenu />
        </template>
      </UDashboardNavbar>
      <UDashboardToolbar v-if="$slots.toolbar" class="bg-navbar">
        <slot name="toolbar" />
      </UDashboardToolbar>
    </template>

    <template #body>
      <div :class="narrow ? 'mx-auto w-full max-w-3xl' : 'w-full'" class="space-y-6">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="min-w-0 flex-1 space-y-0.5">
            <div class="flex min-w-0 flex-wrap items-center gap-2">
              <h1 class="truncate font-display text-2xl leading-tight font-bold text-highlighted">{{ title }}</h1>
              <slot name="title-trailing" />
            </div>
            <slot name="description">
              <p v-if="description" class="text-sm text-muted">{{ description }}</p>
            </slot>
          </div>
          <div v-if="hasContent($slots.actions)" class="flex shrink-0 flex-wrap items-center justify-end gap-2">
            <slot name="actions" />
          </div>
        </div>
        <slot />
      </div>
    </template>
  </UDashboardPanel>
</template>
