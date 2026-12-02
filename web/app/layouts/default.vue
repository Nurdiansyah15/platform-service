<script setup lang="ts">
import type { NavigationMenuItem } from '@nuxt/ui'

// Shell: sidebar (switcher company, menu utama, menu bawah) + panel halaman. Menu akun
// ada di navbar kanan atas tiap halaman (AppPage), bukan di footer sidebar. Sidebar yang
// diciutkan di desktop disembunyikan penuh; tombol di navbar memunculkannya lagi.
const auth = useAuthStore()
const route = useRoute()
const open = ref(false)
const collapsed = ref(false)

const close = () => { open.value = false }

/** Sedang berada di halaman kelola company (`/companies/[id]/**`). */
const companyId = computed(() => {
  const m = route.path.match(/^\/companies\/([^/]+)/)
  return m ? m[1] : null
})
const perms = useCompanyPermissions(companyId)

const topLinks = computed<NavigationMenuItem[][]>(() => {
  const groups: NavigationMenuItem[][] = [[
    { label: auth.isPlatformAdmin ? 'Dashboard' : 'Beranda', icon: 'i-lucide-layout-dashboard', to: '/', exact: true, onSelect: close },
  ]]
  const cid = companyId.value
  if (cid) {
    const base = `/companies/${cid}`
    groups.push([
      { label: 'Ringkasan', icon: 'i-lucide-gauge', to: base, exact: true, onSelect: close },
      { label: 'Anggota', icon: 'i-lucide-users', to: `${base}/members`, onSelect: close },
      { label: 'Cabang', icon: 'i-lucide-git-branch', to: `${base}/branches`, onSelect: close },
      { label: 'Role', icon: 'i-lucide-shield', to: `${base}/roles`, onSelect: close },
      { label: 'Langganan', icon: 'i-lucide-package', to: `${base}/subscriptions`, onSelect: close },
      ...(perms.can('audit.read') ? [{ label: 'Audit', icon: 'i-lucide-scroll-text', to: `${base}/audit`, onSelect: close }] : []),
      { label: 'Pengaturan', icon: 'i-lucide-settings', to: `${base}/settings`, onSelect: close },
    ])
  }
  if (auth.isPlatformAdmin) {
    groups.push([
      { label: 'Companies', icon: 'i-lucide-building-2', to: '/admin/companies', onSelect: close },
      { label: 'Solutions', icon: 'i-lucide-boxes', to: '/admin/solutions', onSelect: close },
      { label: 'Langganan', icon: 'i-lucide-package', to: '/admin/subscriptions', onSelect: close },
      { label: 'Pengajuan plan', icon: 'i-lucide-inbox', to: '/admin/plan-requests', onSelect: close },
      { label: 'Users', icon: 'i-lucide-user-cog', to: '/admin/users', onSelect: close },
      { label: 'Audit', icon: 'i-lucide-scroll-text', to: '/admin/audit', onSelect: close },
    ])
  }
  return groups
})

const docs = useDocsAccess()
const bottomLinks = computed<NavigationMenuItem[]>(() => docs.allowed.value
  ? [{ label: 'Dokumentasi', icon: 'i-lucide-book-open', to: '/docs', onSelect: close }]
  : [])
</script>

<template>
  <UDashboardGroup>
    <UDashboardSidebar
      id="main"
      v-model:open="open"
      v-model:collapsed="collapsed"
      collapsible
      resizable
      toggle-side="right"
      class="bg-elevated/25"
      :class="collapsed && 'lg:hidden'"
      :ui="{ header: 'p-3 sm:px-3 border-b border-default', body: 'p-3 sm:px-3 space-y-2' }"
    >
      <template #header>
        <CompanySwitcher />
      </template>

      <template #default>
        <UNavigationMenu
          v-for="(group, i) in topLinks"
          :key="i"
          :items="group"
          orientation="vertical"
          :class="i > 0 ? 'border-t border-default pt-2' : ''"
        />

        <div v-if="bottomLinks.length" class="mt-auto border-t border-default pt-3">
          <UNavigationMenu :items="bottomLinks" orientation="vertical" />
        </div>
      </template>
    </UDashboardSidebar>

    <slot />
  </UDashboardGroup>
</template>
